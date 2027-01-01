// Copyright 2023 Google Inc. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package s2

// ShapeIndexRegion wraps a ShapeIndex and implements the Region interface.
// This allows RegionCoverer to work with ShapeIndexes as well as being
// able to be used by some of the Query types.
//
// Once the underlying ShapeIndex is built, ShapeIndexRegion is safe for
// concurrent use by multiple goroutines.
type ShapeIndexRegion struct {
	index *ShapeIndex
}

// Enforce Region interface satisfaction similar to other types that implement Region.
var _ Region = (*ShapeIndexRegion)(nil)

// CapBound returns a bounding spherical cap for this collection of geometry.
// This is not guaranteed to be exact.
func (s *ShapeIndexRegion) CapBound() Cap {
	cu := CellUnion(s.CellUnionBound())
	return cu.CapBound()
}

// RectBound returns a bounding rectangle for this collection of geometry.
// The bounds are not guaranteed to be tight.
func (s *ShapeIndexRegion) RectBound() Rect {
	cu := CellUnion(s.CellUnionBound())
	return cu.RectBound()
}

// CellUnionBound returns the bounding CellUnion for this collection of geometry.
// This method currently returns at most 4 cells, unless the index spans
// multiple faces in which case it may return up to 6 cells.
func (s *ShapeIndexRegion) CellUnionBound() []CellID {
	// We find the range of Cells spanned by the index and choose a level such
	// that the entire index can be covered with just a few cells.  There are
	// two cases:
	//
	//  - If the index intersects two or more faces, then for each intersected
	//    face we add one cell to the covering.  Rather than adding the entire
	//    face, instead we add the smallest Cell that covers the ShapeIndex
	//    cells within that face.
	//
	//  - If the index intersects only one face, then we first find the smallest
	//    cell S that contains the index cells (just like the case above).
	//    However rather than using the cell S itself, instead we repeat this
	//    process for each of its child cells.  In other words, for each
	//    child cell C we add the smallest Cell C' that covers the index cells
	//    within C.  This extra step is relatively cheap and produces much
	//    tighter coverings when the ShapeIndex consists of a small region
	//    near the center of a large Cell.
	var cellIDs []CellID
	s.index.maybeApplyUpdates()
	iter := ShapeIndexIterator{index: s.index}

	// Find the last CellID in the index.
	iter.End()
	if !iter.Prev() {
		return cellIDs // Empty index.
	}
	lastIndexID := iter.CellID()
	iter.Begin()
	if iter.CellID() != lastIndexID {
		// The index has at least two cells. Choose a CellID level such that
		// the entire index can be spanned with at most 6 cells (if the index
		// spans multiple faces) or 4 cells (if the index spans a single face).
		level, ok := iter.CellID().CommonAncestorLevel(lastIndexID)
		if !ok {
			// C++ returns -1 for no common level, ours returns 0. Set
			// to -1 so the next ++ puts us at the same place as C++ does.
			level = -1
		}
		level++

		// For each cell C at the chosen level, we compute the smallest Cell
		// that covers the ShapeIndex cells within C.
		lastID := lastIndexID.Parent(level)
		for id := iter.CellID().Parent(level); id != lastID; id = id.Next() {
			// If the cell C does not contain any index cells, then skip it.
			if id.RangeMax() < iter.CellID() {
				continue
			}

			// Find the range of index cells contained by C and then shrink C so
			// that it just covers those cells.
			first := iter.CellID()
			iter.seek(id.RangeMax().Next())
			iter.Prev()
			cellIDs = s.coverRange(first, iter.CellID(), cellIDs)
			iter.Next()
		}
	}

	return s.coverRange(iter.CellID(), lastIndexID, cellIDs)
}

// coverRange computes the smallest CellID that covers the Cell range (first, last)
// and returns the updated slice.
//
// This requires first and last have a common ancestor.
func (s *ShapeIndexRegion) coverRange(first, last CellID, cellIDs []CellID) []CellID {
	// The range consists of a single index cell.
	if first == last {
		return append(cellIDs, first)
	}

	// Add the lowest common ancestor of the given range.
	level, ok := first.CommonAncestorLevel(last)
	if !ok {
		return append(cellIDs, CellID(0))
	}
	return append(cellIDs, first.Parent(level))
}

// ContainsCell reports whether the collection of shapes in the index contains the
// given cell. This returns true if any single shape contains target; it does not
// check whether a union of multiple shapes covers target.
//
// Because this method uses the ShapeIndex conservative UV error bound
// (faceClipErrorUVCoord + intersectsRectErrorUVDist, approximately
// 10.61 * machineEpsilon64 in UV coordinates), it may return false when a
// cell is barely contained.
func (s *ShapeIndexRegion) ContainsCell(target Cell) bool {
	s.index.maybeApplyUpdates()
	iter := ShapeIndexIterator{index: s.index}
	// If the relation is Disjoint, then target is not contained. Similarly if
	// the relation is Subdivided then target is not contained, since index
	// cells are subdivided only if they (nearly) intersect too many edges.
	if iter.LocateCellID(target.id) != Indexed {
		return false
	}

	// Otherwise, the iterator points to an index cell containing target.
	// If any shape contains the target cell, return true.
	cell := iter.IndexCell()
	for _, clipped := range cell.shapes {
		// The shape contains the target cell iff the shape contains the cell
		// center and none of its edges intersects the (padded) cell interior.
		if iter.CellID() == target.id {
			if clipped.numEdges() == 0 && clipped.containsCenter {
				return true
			}
			continue
		}
		if s.index.Shape(clipped.shapeID).Dimension() != 2 {
			continue
		}
		// It is faster to call anyEdgeIntersects before contains.
		if !s.anyEdgeIntersects(clipped, target) && s.contains(iter.Center(), clipped, target.Center()) {
			return true
		}
	}
	return false
}

// IntersectsCell reports whether the collection of shapes in the index may
// intersect the given cell.
//
// Because this method uses the ShapeIndex conservative UV error bound
// (faceClipErrorUVCoord + intersectsRectErrorUVDist, approximately
// 10.61 * machineEpsilon64 in UV coordinates), it may return true when a
// cell is barely disjoint.
func (s *ShapeIndexRegion) IntersectsCell(target Cell) bool {
	s.index.maybeApplyUpdates()
	iter := ShapeIndexIterator{index: s.index}
	switch iter.LocateCellID(target.id) {
	case Disjoint:
		return false
	case Subdivided:
		// If target is subdivided into one or more index cells, then there is an
		// intersection to within the ShapeIndex error bound.
		return true
	case Indexed:
		// Handled below: iterator points to an index cell containing target.
	}

	// Otherwise, the iterator points to an index cell containing target.
	// If target is an index cell itself, there is an intersection because index
	// cells are created only if they have at least one edge or they are
	// entirely contained by a shape.
	if iter.CellID() == target.id {
		return true
	}

	// Test whether any shape intersects the target cell or contains its center.
	cell := iter.IndexCell()
	for _, clipped := range cell.shapes {
		if s.anyEdgeIntersects(clipped, target) {
			return true
		}
		if s.contains(iter.Center(), clipped, target.Center()) {
			return true
		}
	}
	return false
}

// ContainsPoint reports whether any 2-dimensional shape in the index contains
// the given point under the VertexModelSemiOpen model (0D points and 1D
// polylines are ignored).
func (s *ShapeIndexRegion) ContainsPoint(p Point) bool {
	s.index.maybeApplyUpdates()
	iter := ShapeIndexIterator{index: s.index}
	if !iter.LocatePoint(p) {
		return false
	}
	cell := iter.IndexCell()
	for _, clipped := range cell.shapes {
		if s.contains(iter.Center(), clipped, p) {
			return true
		}
	}
	return false
}

// contains reports whether the indexed shape clipped in the cell centered at center
// contains the point p under VertexModelSemiOpen.
func (s *ShapeIndexRegion) contains(center Point, clipped *clippedShape, p Point) bool {
	inside := clipped.containsCenter
	if clipped.numEdges() == 0 {
		return inside
	}
	shape := s.index.Shape(clipped.shapeID)
	if shape.Dimension() != 2 {
		// Points and polylines do not contain points under VertexModelSemiOpen.
		return false
	}
	// Test containment by drawing a line segment from the cell center to p
	// and counting edge crossings.
	crosser := NewEdgeCrosser(center, p)
	for _, edgeID := range clipped.edges {
		edge := shape.Edge(edgeID)
		inside = inside != crosser.EdgeOrVertexCrossing(edge.V0, edge.V1)
	}
	return inside
}

// anyEdgeIntersects reports whether any edge of the indexed shape clipped
// intersects the cell target (within the ShapeIndex UV error bound).
func (s *ShapeIndexRegion) anyEdgeIntersects(clipped *clippedShape, target Cell) bool {
	const maxError = faceClipErrorUVCoord + intersectsRectErrorUVDist
	bound := target.uv.ExpandedByMargin(maxError)
	face := int(target.face)
	shape := s.index.Shape(clipped.shapeID)
	for _, edgeID := range clipped.edges {
		edge := shape.Edge(edgeID)
		if p0, p1, ok := ClipToPaddedFace(edge.V0, edge.V1, face, maxError); ok && edgeIntersectsRect(p0, p1, bound) {
			return true
		}
	}
	return false
}
