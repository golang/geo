// Copyright 2016 Google Inc. All rights reserved.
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

import (
	"math"
	"math/rand"
	"slices"
	"testing"

	"github.com/golang/geo/r3"
	"github.com/golang/geo/s1"
)

func TestShapeIndexBasics(t *testing.T) {
	index := NewShapeIndex()
	s := &edgeVectorShape{}

	if index.Len() != 0 {
		t.Errorf("initial index should be empty after creation")
	}
	index.Add(s)

	if index.Len() == 0 {
		t.Errorf("index should not be empty after adding shape")
	}

	index.Reset()
	if index.Len() != 0 {
		t.Errorf("index should be empty after reset, got %v %+v", index.Len(), index)
	}
}

func TestShapeIndexAddAfterReset(t *testing.T) {
	index := NewShapeIndex()
	index.Add(makePolyline("0:0, 0:1"))
	index.Build()
	index.Reset()

	// Reset reuses shape ID 0, which is below the pendingAdditionsPos from before the Reset.
	index.Add(makePolyline("1:0, 1:1"))
	index.Build()
	quadraticValidate(t, index)
}

func TestShapeIndexResetDiscardsPendingRemovals(t *testing.T) {
	a := makePolyline("0:0, 0:1")
	index := NewShapeIndex()
	index.Add(a)
	index.Build()
	// Queue a removal, then Reset before it is applied.
	index.Remove(a)
	index.Reset()

	// The next update must not apply the removal of a.
	// a had shape ID 0, which Reset reuses for b, so applying the removal would put edges in the index under b's ID that are not edges of b.
	b := makePolyline("40:40, 40:41")
	index.Add(b)
	index.Build()
	quadraticValidate(t, index)
	for it := index.Iterator(); !it.Done(); it.Next() {
		for _, clipped := range it.IndexCell().shapes {
			shape := index.Shape(clipped.shapeID)
			for _, e := range clipped.edges {
				if shape == nil || e < 0 || e >= shape.NumEdges() {
					t.Errorf("cell %v has edge %d of shape %d, which is not in the index", it.CellID(), e, clipped.shapeID)
				}
			}
		}
	}
}

func TestShapeEdgeComparisons(t *testing.T) {
	tests := []struct {
		a, b Edge
		want int
	}{
		{
			// a.V0 < b.V0
			a:    Edge{PointFromCoords(-1, 0, 0), PointFromCoords(0, 0, 0)},
			b:    Edge{PointFromCoords(0, 0, 0), PointFromCoords(0, 0, 0)},
			want: -1,
		},
		{
			// a.V0 = b.V0
			a:    Edge{PointFromCoords(0, 2, 0), PointFromCoords(0, 0, 5)},
			b:    Edge{PointFromCoords(0, 2, 0), PointFromCoords(0, 0, 5)},
			want: 0,
		},
		{
			// a.V0 > b.V0
			a:    Edge{PointFromCoords(1, 0, 0), PointFromCoords(-6, 7, 8)},
			b:    Edge{PointFromCoords(0, 0, 0), PointFromCoords(1, 3, 5)},
			want: 1,
		},
		{
			// a.V0 = b.V0 && a.V1 < b.V1
			a:    Edge{PointFromCoords(5, -2, -0.4), PointFromCoords(-1, 0, 0)},
			b:    Edge{PointFromCoords(5, -2, -0.4), PointFromCoords(0, -1, -1)},
			want: -1,
		},
		{
			// a.V0 = b.V0 && a.V1 = b.V1
			a:    Edge{PointFromCoords(9, 8, 7), PointFromCoords(12, 3, -4)},
			b:    Edge{PointFromCoords(9, 8, 7), PointFromCoords(12, 3, -4)},
			want: 0,
		},
		{
			// a.V0 = b.V0 && a.V1 > b.V1
			a:    Edge{PointFromCoords(-11, 7.2, -4.6), PointFromCoords(0, 1, 0)},
			b:    Edge{PointFromCoords(-11, 7.2, -4.6), PointFromCoords(0, 0, 0.9)},
			want: 1,
		},
	}

	for _, test := range tests {
		if got := test.a.Cmp(test.b); got != test.want {
			t.Errorf("%v.Cmp(%v) = %v, want %v", test.a, test.b, got, test.want)
		}
	}
}

func TestShapeIndexCellBasics(t *testing.T) {
	s := &ShapeIndexCell{}

	if len(s.shapes) != 0 {
		t.Errorf("len(s.shapes) = %v, want %d", len(s.shapes), 0)
	}

	// create some clipped shapes to add.
	c1 := &clippedShape{}
	s.add(c1)

	c2 := newClippedShape(7, 1)
	s.add(c2)

	c3 := &clippedShape{}
	s.add(c3)

	// look up the element at a given index
	if got := s.shapes[1]; got != c2 {
		t.Errorf("%v.shapes[%d] = %v, want %v", s, 1, got, c2)
	}

	// look for the clipped shape that is part of the given shape.
	if got := s.findByShapeID(7); got != c2 {
		t.Errorf("%v.findByShapeID(%v) = %v, want %v", s, 7, got, c2)
	}
}

// validateEdge determines whether or not the edge defined by points A and B should be
// present in that CellID and verify that this matches hasEdge.
func validateEdge(t *testing.T, a, b Point, ci CellID, hasEdge bool) {
	// Expand or shrink the padding slightly to account for errors in the
	// function we use to test for intersection (IntersectsRect).
	padding := cellPadding
	sign := 1.0
	if !hasEdge {
		sign = -1
	}
	padding += sign * intersectsRectErrorUVDist
	bound := ci.boundUV().ExpandedByMargin(padding)
	aUV, bUV, ok := ClipToPaddedFace(a, b, ci.Face(), padding)

	if got := ok && edgeIntersectsRect(aUV, bUV, bound); got != hasEdge {
		t.Errorf("edgeIntersectsRect(%v, %v, %v) = %v && clip = %v, want %v", aUV, bUV, bound, edgeIntersectsRect(aUV, bUV, bound), ok, hasEdge)
	}
}

// validateInterior tests if the given Shape contains the center of the given CellID,
// and that this matches the expected value of indexContainsCenter.
func validateInterior(t *testing.T, shape Shape, ci CellID, indexContainsCenter bool) {
	if shape == nil {
		if indexContainsCenter {
			t.Errorf("%v was nil or does not have an interior, but should have", shape)
		}
		return
	}
	if got := containsBruteForce(shape, ci.Point()); got != indexContainsCenter {
		t.Errorf("validating interior of shape containsCenter = %v, want %v", got, indexContainsCenter)
	}
}

// quadraticValidate verifies that that every cell of the index contains the correct
// edges, and that no cells are missing from the index.  The running time of this
// function is quadratic in the number of edges.
func quadraticValidate(t *testing.T, index *ShapeIndex) {
	// Iterate through a sequence of nonoverlapping cell ids that cover the
	// sphere and include as a subset all the cell ids used in the index.  For
	// each cell id, verify that the expected set of edges is present.
	// "minCellID" is the first CellID that has not been validated yet.
	minCellID := CellIDFromFace(0).ChildBeginAtLevel(MaxLevel)
	for it := index.Iterator(); ; it.Next() {
		// Generate a list of CellIDs ("skipped cells") that cover the gap
		// between the last cell we validated and the next cell in the index.
		var skipped CellUnion
		if !it.Done() {
			cellID := it.CellID()
			if cellID < minCellID {
				t.Errorf("cell ID below min, got %v, want %v", cellID, minCellID)
			}
			skipped = CellUnionFromRange(minCellID, cellID.RangeMin())
			minCellID = cellID.RangeMax().Next()
		} else {
			// Validate the empty cells beyond the last cell in the index.
			skipped = CellUnionFromRange(minCellID,
				CellIDFromFace(5).ChildEndAtLevel(MaxLevel))
		}

		// Iterate through all the shapes, simultaneously validating the current
		// index cell and all the skipped cells.
		shortEdges := 0 // number of edges counted toward subdivision
		// Loop over all shape IDs rather than index.shapes, which doesn't contain removed shapes.
		// This checks that removed shapes are not in the index.
		for id := range index.nextID {
			shape := index.Shape(id)
			for j := 0; j < len(skipped); j++ {
				validateInterior(t, shape, skipped[j], false)
			}

			// First check that containsCenter() is set correctly.
			var clipped *clippedShape
			if !it.Done() {
				clipped = it.IndexCell().findByShapeID(id)
				containsCenter := clipped != nil && clipped.containsCenter
				validateInterior(t, shape, it.CellID(), containsCenter)
			}
			// If this shape has been removed, it should not be present at all.
			if shape == nil {
				if clipped != nil {
					t.Errorf("clipped should be nil when shape is nil")
				}
				continue
			}

			// Otherwise check that the appropriate edges are present.
			for e := 0; e < shape.NumEdges(); e++ {
				edge := shape.Edge(e)
				for j := 0; j < len(skipped); j++ {
					validateEdge(t, edge.V0, edge.V1, skipped[j], false)
				}
				if !it.Done() {
					hasEdge := clipped != nil && clipped.containsEdge(e)
					validateEdge(t, edge.V0, edge.V1, it.CellID(), hasEdge)
					if hasEdge && it.CellID().Level() < maxLevelForEdge(edge) {
						shortEdges++
					}
				}
			}
		}

		if shortEdges > index.maxEdgesPerCell {
			t.Errorf("too many edges")
		}

		if it.Done() {
			break
		}
	}
}

// copyIterator copies the internal state of the given iterator to a new iterator.
func copyIterator(i *ShapeIndexIterator) *ShapeIndexIterator {
	s := &ShapeIndexIterator{
		index:    i.index,
		position: i.position,
		id:       i.id,
		cell:     i.cell,
	}
	return s
}

func testIteratorMethods(t *testing.T, index *ShapeIndex) {
	it := index.Iterator()
	if it.Prev() {
		t.Fatalf("new iterator should not be able to go backwards")
	}

	it.End()
	if !it.Done() {
		t.Errorf("iterator positioned at end should report as done")
	}

	var ids []CellID
	// minCellID is the first CellID in a complete traversal.
	minCellID := CellIDFromFace(0).ChildBeginAtLevel(MaxLevel)

	for it.Begin(); !it.Done(); it.Next() {
		// Get the next cell in the iterator.
		ci := it.CellID()
		skipped := CellUnionFromRange(minCellID, ci.RangeMin())

		it2 := NewShapeIndexIterator(index, IteratorEnd)
		for i := range skipped {
			if it2.LocatePoint(skipped[i].Point()) {
				t.Errorf("iterator should not have been able to find the cell %v which was not in the index", skipped[i].Point())
			}

			if got := it2.LocateCellID(skipped[i]); got != Disjoint {
				t.Errorf("CellID location should be Disjoint for non-existent entry, got %v", got)
			}
			it2.Begin()
			it2.seek(skipped[i])
			if ci != it2.CellID() {
				t.Errorf("seeking the current cell in the skipped list should match the current cellid. got %v, want %v", it2.CellID(), ci)
			}
		}

		if len(ids) != 0 {
			prevCell := ids[len(ids)-1]
			// C++ overloads operator= to clone the iterator. We can't
			// just assign directly since it2 will than change it when
			// it should not.
			it2 = copyIterator(it)
			if !it2.Prev() {
				t.Errorf("should have been able to go back because there are cells")
			}
			if prevCell != it2.CellID() {
				t.Errorf("ShapeIndexIterator should be positioned at the beginning and not equal to last entry")
			}

			it2.Next()
			if ci != it2.CellID() {
				t.Errorf("advancing back one spot should give us the current cell")
			}

			it2.seek(prevCell)
			if prevCell != it2.CellID() {
				t.Errorf("seek from beginning for the first previous cell %v should not give us the current cell %v", prevCell, it.CellID())
			}
		}

		it2.Begin()
		if ci.Point() != it.Center() {
			t.Errorf("point at center of current position should equal center of the crrent CellID. got %v, want %v", it.Center(), ci.Point())
		}

		if !it2.LocatePoint(it.Center()) {
			t.Errorf("it.LocatePoint(it.Center()) should have been able to locate the point it is currently at")
		}

		if ci != it2.CellID() {
			t.Errorf("CellID of the Point we just located should be equal. got %v, want %v", it2.CellID(), ci)
		}

		it2.Begin()
		if got := it2.LocateCellID(ci); got != Indexed {
			t.Errorf("it.LocateCellID(%v) = %v, want %v", ci, got, Indexed)
		}

		if ci != it2.CellID() {
			t.Errorf("CellID of the CellID we just located should match. got %v, want %v", it2.CellID(), ci)
		}

		if !ci.isFace() {
			it2.Begin()
			if got := it2.LocateCellID(ci.immediateParent()); Subdivided != got {
				t.Errorf("it2.LocateCellID(%v) = %v, want %v", ci.immediateParent(), got, Subdivided)
			}

			if it2.CellID() > ci {
				t.Errorf("CellID of the immediate parent should be above the current cell, got %v, want %v", it2.CellID(), ci)
			}

			if it2.CellID() < ci.immediateParent().RangeMin() {
				t.Errorf("CellID of the current position should fall below the RangeMin of the parent. got %v, want %v", it2.CellID(), ci.immediateParent().RangeMin())
			}
		}

		if !ci.IsLeaf() {
			for i := range 4 {
				it2.Begin()
				if got, want := it2.LocateCellID(ci.Children()[i]), Indexed; got != want {
					t.Errorf("it2.LocateCellID(%v.Children[%d]) = %v, want %v", ci, i, got, want)
				}

				if ci != it2.CellID() {
					t.Errorf("it2.CellID() = %v, want %v", it2.CellID(), ci)
				}
			}
		}
		// Add this cellID to the set of cells to examine.
		ids = append(ids, ci)
		// Move the minimal CellID to the next CellID past our current position.
		minCellID = ci.RangeMax().Next()
	}
}

func TestShapeIndexNoEdges(t *testing.T) {
	index := NewShapeIndex()
	iter := index.Iterator()

	if !iter.Done() {
		t.Errorf("iterator for empty index should start at Done but did not")
	}
	testIteratorMethods(t, index)
}

func TestShapeIndexOneEdge(t *testing.T) {
	index := NewShapeIndex()
	e := edgeVectorShapeFromPoints(PointFromCoords(1, 0, 0), PointFromCoords(0, 1, 0))
	if got := index.Add(e); got != 0 {
		t.Errorf("the first element added to the index should have id 0, got %v", got)
	}
	quadraticValidate(t, index)
	testIteratorMethods(t, index)
}

func TestShapeIndexManyIdenticalEdges(t *testing.T) {
	const numEdges = 100
	a := PointFromCoords(0.99, 0.99, 1)
	b := PointFromCoords(-0.99, -0.99, 1)

	index := NewShapeIndex()
	for i := range int32(numEdges) {
		if got := index.Add(edgeVectorShapeFromPoints(a, b)); got != i {
			t.Errorf("element %d id = %v, want %v", i, got, i)
		}
	}
	quadraticValidate(t, index)
	testIteratorMethods(t, index)

	// Since all edges span the diagonal of a face, no subdivision should
	// have occurred (with the default index options).
	for it := index.Iterator(); !it.Done(); it.Next() {
		if it.CellID().Level() != 0 {
			t.Errorf("it.CellID.Level() = %v, want nonzero", it.CellID().Level())
		}
	}
}

func TestShapeIndexDegenerateEdge(t *testing.T) {
	// This test verifies that degenerate edges are supported.  The following
	// point is a cube face vertex, and so it should be indexed in 3 cells.
	a := PointFromCoords(1, 1, 1)
	shape := edgeVectorShapeFromPoints(a, a)
	index := NewShapeIndex()
	index.Add(shape)
	quadraticValidate(t, index)
	// Check that exactly 3 index cells contain the degenerate edge.
	count := 0
	for it := index.Iterator(); !it.Done(); it.Next() {
		if !it.CellID().IsLeaf() {
			t.Errorf("the cell for this shape should be a leaf cell.")
		}
		if got := len(it.IndexCell().shapes); got != 1 {
			t.Errorf("there should only be one shape stored in the index cell, got %d", got)
		}
		if got := len(it.IndexCell().shapes[0].edges); got != 1 {
			t.Errorf("point should only have one edge, got %d", got)
		}
		count++
	}
	if count != 3 {
		t.Errorf("expected 3 index cells, got %d", count)
	}

}

func TestShapeIndexManyTinyEdges(t *testing.T) {
	// This test adds many edges to a single leaf cell, to check that
	// subdivision stops when no further subdivision is possible.

	// Construct two points in the same leaf cell.
	a := cellIDFromPoint(PointFromCoords(1, 0, 0)).Point()
	b := Point{a.Add(r3.Vector{X: 0, Y: 1e-12, Z: 0}).Normalize()}
	shape := &edgeVectorShape{}
	for range 100 {
		shape.Add(a, b)
	}

	index := NewShapeIndex()
	index.Add(shape)
	quadraticValidate(t, index)

	// Check that there is exactly one index cell and that it is a leaf cell.
	it := index.Iterator()
	if it.Done() {
		t.Errorf("ShapeIndexIterator should not be positioned at the end for %v", index)
		return
	}
	if !(it.CellID().IsLeaf()) {
		t.Errorf("there should be only one leaf cell in the index but it.CellID().IsLeaf() returned false")
	}
	it.Next()
	if !(it.Done()) {
		t.Errorf("ShapeIndexIterator should be positioned at the end now since there should have been only one element")
	}
}

func TestShapeIndexShrinkToFitOptimization(t *testing.T) {
	// This used to trigger a bug in the ShrinkToFit optimization. The loop
	// below contains almost all of face 0 except for a small region in the
	// 0/00000 subcell. That subcell is the only one that contains any edges.
	// This caused the index to be built only in that subcell. However, all the
	// other cells on that face should also have index entries, in order to
	// indicate that they are contained by the loop.
	loop := RegularLoop(PointFromCoords(1, 0.5, 0.5), s1.Degree*89, 100)
	index := NewShapeIndex()
	index.Add(loop)
	quadraticValidate(t, index)
}

func TestShapeIndexMixedGeometry(t *testing.T) {
	// This test used to trigger a bug where the presence of a shape with an
	// interior could cause shapes that don't have an interior to suddenly
	// acquire one. This would cause extra ShapeIndex cells to be created
	// that are outside the bounds of the given geometry.
	index := NewShapeIndex()
	index.Add(makePolyline("0:0, 2:1, 0:2, 2:3, 0:4, 2:5, 0:6"))
	index.Add(makePolyline("1:0, 3:1, 1:2, 3:3, 1:4, 3:5, 1:6"))
	index.Add(makePolyline("2:0, 4:1, 2:2, 4:3, 2:4, 4:5, 2:6"))

	loop := LoopFromCell(CellFromCellID(CellIDFromFace(0).ChildBeginAtLevel(MaxLevel)))
	index.Add(loop)
	it := index.Iterator()
	// No geometry intersects face 1, so there should be no index cells there.
	c := CellIDFromFace(1)
	if got, want := it.LocateCellID(c), Disjoint; got != want {
		t.Errorf("%v.LocateCellID(%v) = %v, want %v\n%v", it, c, got, want, index)
	}
}

func TestShapeIndexLoopSpanningThreeFaces(t *testing.T) {
	const numEdges = 100
	// Construct two loops consisting of numEdges vertices each, centered
	// around the cube vertex at the start of the Hilbert curve.
	polygon := concentricLoopsPolygon(PointFromCoords(1, -1, -1), 2, numEdges)
	index := NewShapeIndex()

	for _, l := range polygon.loops {
		index.Add(l)
	}

	quadraticValidate(t, index)
	testIteratorMethods(t, index)
}

func TestShapeIndexNumEdgesUpTo(t *testing.T) {
	index := makeShapeIndex("0:0 | 0:1 | 0:2 | 0:3 | 0:4 # 1:0, 1:1 | 1:2, 1:3 | 1:4, 1:5, 1:6 #")

	if got, want := len(index.shapes), 4; got != want {
		t.Errorf("len(index.shapes) = %v, want %v", got, want)
	}

	numEdgesTests := []struct {
		shapeID int32
		want    int
	}{
		{shapeID: 0, want: 5},
		{shapeID: 1, want: 1},
		{shapeID: 2, want: 1},
		{shapeID: 3, want: 2},
	}

	for _, test := range numEdgesTests {
		if got := index.Shape(test.shapeID).NumEdges(); got != test.want {
			t.Errorf("index.Shape(%d).NumEdges() = %d, want %d", test.shapeID, got, test.want)
		}
	}

	if got, want := index.NumEdges(), 9; got != want {
		t.Errorf("index.NumEdges() = %d, want %d", got, want)
	}

	countTests := []struct {
		limit int
		want  int
	}{
		{limit: 1, want: 5},
		{limit: 5, want: 5},
		{limit: 6, want: 6},
		{limit: 8, want: 9},
	}
	for _, test := range countTests {
		if got := index.NumEdgesUpTo(test.limit); got != test.want {
			t.Errorf("index.NumEdgesUpTo(%d) = %d, want %d", test.limit, got, test.want)
		}
	}
}

// TODO(roberts): Differences from C++:
// TestShapeIndexHasCrossing(t *testing.T) {}

func BenchmarkShapeIndexIteratorLocatePoint(b *testing.B) {
	index := NewShapeIndex()
	for range 100 {
		var points []Point
		for range 100 {
			points = append(points, randomPoint())
		}
		polyline := Polyline(points)
		index.Add(&polyline)
	}
	index.Build()

	const numQueryPoints = 1024
	pts := make([]Point, numQueryPoints)
	for i := range pts {
		pts[i] = randomPoint()
	}

	it := index.Iterator()
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		it.LocatePoint(pts[i&(numQueryPoints-1)])
		i++
	}
}

func TestShapeIndexRemoveBeforeBuild(t *testing.T) {
	// Removing a shape that hasn't been indexed yet deletes it from index.shapes, so len(index.shapes) is smaller than the next shape ID.
	a := makePolyline("0:0, 0:1")
	b := makePolyline("1:0, 1:1")

	index := NewShapeIndex()
	index.Add(a)
	index.Add(b)
	index.Remove(a)
	index.Build()
	quadraticValidate(t, index)
}

func TestShapeIndexUpdateAfterBuild(t *testing.T) {
	// TODO(jmr): Updating an index that already has cells deadlocks (https://github.com/golang/geo/issues/67).
	t.Skip("deadlocks; see https://github.com/golang/geo/issues/67")

	// Enough edges in a small area that the index subdivides below the face cells, so that later updates have to combine new edges with existing index cells.
	a := makePolyline("0:0, 0:1, 1:1, 1:0, 0:0, 0.5:0.5, 0.2:0.8, 0.8:0.2, 0.3:0.3, 0.7:0.7, 0.1:0.9, 0.9:0.1, 0.4:0.6, 0.6:0.4, 0.25:0.75")
	b := makeLoop("0.05:0.05, 0.05:0.95, 0.95:0.95, 0.95:0.05")
	c := makePolyline("0.1:0.1, 0.9:0.9")

	index := NewShapeIndex()
	index.Add(a)
	index.Build()
	quadraticValidate(t, index)

	// Add shapes to an index that already has cells.
	index.Add(b)
	index.Build()
	quadraticValidate(t, index)

	// Remove a shape and add another in the same update.
	index.Remove(a)
	index.Add(c)
	index.Build()
	quadraticValidate(t, index)
	testIteratorMethods(t, index)
}

func TestShapeIndexSimpleUpdates(t *testing.T) {
	// TODO(jmr): Updating an index that already has cells deadlocks (https://github.com/golang/geo/issues/67).
	t.Skip("deadlocks; see https://github.com/golang/geo/issues/67")

	// Add 5 loops one at a time, then remove them one at a time, validating the index at each step.
	polygon := concentricLoopsPolygon(PointFromCoords(1, 0, 0), 5, 20)
	index := NewShapeIndex()
	for _, loop := range polygon.Loops() {
		index.Add(loop)
		quadraticValidate(t, index)
	}
	for _, loop := range polygon.Loops() {
		index.Remove(loop)
		quadraticValidate(t, index)
	}
}

func TestShapeIndexAddRemoveShapeContainingTrackerOrigin(t *testing.T) {
	// TODO(jmr): Updating an index that already has cells deadlocks (https://github.com/golang/geo/issues/67).
	t.Skip("deadlocks; see https://github.com/golang/geo/issues/67")

	// Add a shape that contains the tracker origin.
	index := NewShapeIndex()
	loop := RegularLoop(trackerOrigin(), s1.Angle(1)*s1.Degree, 10)
	index.Add(loop)
	index.Build()

	index.Remove(loop)
	index.Build()

	if it := index.Iterator(); !it.Done() {
		t.Errorf("after removing the only shape, iterator is at %v, want done", it.CellID())
	}
}

func TestShapeIndexRandomUpdates(t *testing.T) {
	// TODO(jmr): Updating an index that already has cells deadlocks (https://github.com/golang/geo/issues/67).
	t.Skip("deadlocks; see https://github.com/golang/geo/issues/67")

	// Ported from C++ MutableS2ShapeIndexTest.RandomUpdates, except:
	//  - C++ sets the temporary memory budget so that at least one shape is split into multiple update batches.
	//    Go doesn't split updates into batches.
	//  - C++ also tests encoding and decoding the index, which Go doesn't support.
	r := rand.New(rand.NewSource(1))
	index := NewShapeIndex()
	var added, removed []Shape
	add := func(shape Shape) {
		index.Add(shape)
		added = append(added, shape)
	}

	// A few polylines.
	add(makePolyline("0:0, 2:1, 0:2, 2:3, 0:4, 2:5, 0:6"))
	add(makePolyline("1:0, 3:1, 1:2, 3:3, 1:4, 3:5, 1:6"))
	add(makePolyline("2:0, 4:1, 2:2, 4:3, 2:4, 4:5, 2:6"))

	// A loop that used to trigger an indexing bug.
	add(RegularLoop(PointFromCoords(1, 0.5, 0.5), 89*s1.Degree, 20))

	// Five concentric loops.
	for _, loop := range concentricLoopsPolygon(PointFromCoords(1, -1, -1), 5, 20).Loops() {
		add(loop)
	}

	// Two clockwise loops around Cell cube vertices.
	add(RegularLoop(PointFromCoords(-1, 1, 1), s1.Angle(math.Pi-0.001), 10))
	add(RegularLoop(PointFromCoords(-1, -1, -1), s1.Angle(math.Pi-0.001), 10))

	// A shape with no edges and no interior.
	add(EmptyLoop())

	// A shape with no edges that covers the entire sphere.
	add(FullLoop())

	quadraticValidate(t, index)
	for iter := range 100 {
		// Choose some shapes to add and remove.
		for range 1 + skewedInt(5, r) {
			if oneIn(2, r) && len(added) > 0 {
				i := randomUniformInt(len(added), r)
				index.Remove(added[i])
				removed = append(removed, added[i])
				added = slices.Delete(added, i, i+1)
			} else if len(removed) > 0 {
				i := randomUniformInt(len(removed), r)
				index.Add(removed[i])
				added = append(added, removed[i])
				removed = slices.Delete(removed, i, i+1)
			}
		}
		quadraticValidate(t, index)
		if t.Failed() {
			t.Fatalf("index is invalid after iteration %d", iter)
		}
	}
}

func TestTrackerLowerBound(t *testing.T) {
	if got := newTracker().lowerBound(0); got != 0 {
		t.Errorf("empty tracker.lowerBound(0) = %d, want 0", got)
	}

	tr := newTracker()
	for _, id := range []int32{1, 3, 5, 7} {
		tr.toggleShape(id)
	}
	tests := []struct {
		shapeID int32
		want    int
	}{
		{shapeID: 0, want: 0},
		{shapeID: 1, want: 0},
		{shapeID: 2, want: 1},
		{shapeID: 3, want: 1},
		{shapeID: 7, want: 3},
		{shapeID: 8, want: 4},
	}
	for _, test := range tests {
		if got := tr.lowerBound(test.shapeID); got != test.want {
			t.Errorf("lowerBound(%d) = %d, want %d", test.shapeID, got, test.want)
		}
	}
}

func TestTrackerSaveAndRestoreStateBefore(t *testing.T) {
	t.Run("active_to_inactive_to_active", func(t *testing.T) {
		tr := newTracker()
		for _, id := range []int32{1, 3, 5, 7} {
			tr.toggleShape(id)
		}
		tr.isActive = true

		tr.saveAndClearStateBefore(5)
		if want := []int32{5, 7}; !slices.Equal(tr.shapeIDs, want) {
			t.Errorf("after saveAndClearStateBefore(5), shapeIDs = %v, want %v", tr.shapeIDs, want)
		}

		// Change the state on both sides of the limit.
		// restoreStateBefore should restore the saved state below the limit and keep the changes above it.
		tr.toggleShape(2)
		tr.toggleShape(7)
		tr.isActive = false
		tr.restoreStateBefore(5)
		if want := []int32{1, 3, 5}; !slices.Equal(tr.shapeIDs, want) {
			t.Errorf("after restoreStateBefore(5), shapeIDs = %v, want %v", tr.shapeIDs, want)
		}
		if !tr.isActive {
			t.Errorf("after restoreStateBefore(5), isActive = false, want true")
		}
	})

	t.Run("inactive_to_active_to_inactive", func(t *testing.T) {
		// Motivating case in absorbIndexCell: tracker starts inactive and empty,
		// addShape activates it for an existing 2D shape below the limit, and
		// restoreStateBefore deactivates it again.
		tr := newTracker()
		tr.saveAndClearStateBefore(5)
		if len(tr.shapeIDs) != 0 {
			t.Errorf("after saveAndClearStateBefore(5), shapeIDs = %v, want empty", tr.shapeIDs)
		}

		tr.addShape(2, true)
		tr.addShape(6, true)
		tr.restoreStateBefore(5)
		if want := []int32{6}; !slices.Equal(tr.shapeIDs, want) {
			t.Errorf("after restoreStateBefore(5), shapeIDs = %v, want %v", tr.shapeIDs, want)
		}
		if tr.isActive {
			t.Errorf("after restoreStateBefore(5), isActive = true, want false")
		}
	})
}

func TestShapeIndexParallelSlicesSorted(t *testing.T) {
	center := PointFromCoords(1, 0.25, 0.25)
	index := NewShapeIndex()
	index.Add(RegularLoop(center, 10*s1.Degree, 128))
	index.Build()

	if len(index.cells) == 0 {
		t.Fatal("len(index.cells) = 0, want > 0")
	}
	if len(index.cells) != len(index.cellValues) {
		t.Fatalf("len(index.cells) = %d, want len(index.cellValues) = %d", len(index.cells), len(index.cellValues))
	}
	for i := range index.cells {
		if i > 0 && index.cells[i] <= index.cells[i-1] {
			t.Fatalf("index.cells[%d] = %v <= index.cells[%d] = %v, want strictly increasing",
				i, index.cells[i], i-1, index.cells[i-1])
		}
		if index.cellValues[i] == nil {
			t.Fatalf("index.cellValues[%d] = nil, want non-nil", i)
		}
	}

	// Verify Begin/Next forward traversal visits every cell in order.
	it := index.Begin()
	for i, wantID := range index.cells {
		if it.Done() {
			t.Fatalf("Begin() iterator Done() = true at %d, want false", i)
		}
		if it.CellID() != wantID || it.IndexCell() != index.cellValues[i] {
			t.Fatalf("Begin() at %d = (%v, %p), want (%v, %p)",
				i, it.CellID(), it.IndexCell(), wantID, index.cellValues[i])
		}
		it.Next()
	}
	if !it.Done() || it.IndexCell() != nil {
		t.Errorf("Begin() after last Next() = (Done=%t, %p), want (Done=true, nil)", it.Done(), it.IndexCell())
	}

	// Verify End/Prev reverse traversal matches cells in reverse.
	end := index.End()
	if !end.Done() || end.IndexCell() != nil {
		t.Errorf("index.End() = (Done=%t, %p), want (Done=true, nil)", end.Done(), end.IndexCell())
	}
	for i := len(index.cells) - 1; i >= 0; i-- {
		if !end.Prev() {
			t.Fatalf("end.Prev() at %d = false, want true", i)
		}
		if end.CellID() != index.cells[i] || end.IndexCell() != index.cellValues[i] {
			t.Fatalf("end.Prev() at %d = (%v, %p), want (%v, %p)",
				i, end.CellID(), end.IndexCell(), index.cells[i], index.cellValues[i])
		}
	}
	if end.Prev() {
		t.Errorf("end.Prev() at beginning = true, want false")
	}
}

func TestShapeIndexIteratorLocate(t *testing.T) {
	center := PointFromCoords(1, 0.25, 0.25)
	index := NewShapeIndex()
	index.Add(RegularLoop(center, 10*s1.Degree, 128))
	index.Build()

	it := index.Iterator()
	nonLeafChecked := 0
	subdividedChecked := 0
	for i, id := range index.cells {
		wantCell := index.cellValues[i]
		if !it.LocatePoint(id.Point()) {
			t.Errorf("it.LocatePoint(%v) = false, want true", id)
			continue
		}
		if it.CellID() != id || it.IndexCell() != wantCell {
			t.Errorf("it.LocatePoint(%v) = (%v, %p), want (%v, %p)",
				id, it.CellID(), it.IndexCell(), id, wantCell)
		}

		if got := it.LocateCellID(id); got != Indexed || it.CellID() != id || it.IndexCell() != wantCell {
			t.Errorf("it.LocateCellID(%v) = (%v, %v, %p), want (Indexed, %v, %p)",
				id, got, it.CellID(), it.IndexCell(), id, wantCell)
		}

		if !id.IsLeaf() {
			nonLeafChecked++
			firstChild := id.ChildBegin()
			if got := it.LocateCellID(firstChild); got != Indexed || it.CellID() != id || it.IndexCell() != wantCell {
				t.Errorf("it.LocateCellID(%v.ChildBegin()) = (%v, %v, %p), want (Indexed, %v, %p)",
					id, got, it.CellID(), it.IndexCell(), id, wantCell)
			}

			// ChildEnd().Prev() is greater than id and falls into the pos-1 predecessor branch.
			lastChild := id.ChildEnd().Prev()
			if got := it.LocateCellID(lastChild); got != Indexed || it.CellID() != id || it.IndexCell() != wantCell {
				t.Errorf("it.LocateCellID(%v.ChildEnd().Prev()) = (%v, %v, %p), want (Indexed, %v, %p)",
					id, got, it.CellID(), it.IndexCell(), id, wantCell)
			}
			if got := it.LocatePoint(lastChild.Point()); !got || it.CellID() != id || it.IndexCell() != wantCell {
				t.Errorf("it.LocatePoint(%v.ChildEnd().Prev().Point()) = (%t, %v, %p), want (true, %v, %p)",
					id, got, it.CellID(), it.IndexCell(), id, wantCell)
			}
		}

		if !id.isFace() {
			subdividedChecked++
			parent := id.immediateParent()
			got := it.LocateCellID(parent)
			if got != Subdivided || !parent.Contains(it.CellID()) || it.IndexCell() != index.cellValues[it.position] {
				t.Errorf("it.LocateCellID(%v.immediateParent()=%v) = (%v, %v, %p), want Subdivided cell inside %v",
					id, parent, got, it.CellID(), it.IndexCell(), parent)
			}
			if it.position > 0 && parent.Contains(index.cells[it.position-1]) {
				t.Errorf("it.LocateCellID(%v) positioned at %d (%v), but predecessor %v is also inside %v",
					parent, it.position, it.CellID(), index.cells[it.position-1], parent)
			}
		}
	}
	if nonLeafChecked == 0 {
		t.Errorf("nonLeafChecked = 0, want > 0")
	}
	if subdividedChecked == 0 {
		t.Errorf("subdividedChecked = 0, want > 0")
	}

	antipode := Point{center.Mul(-1)}
	if got := it.LocatePoint(antipode); got {
		t.Errorf("it.LocatePoint(%v) = %t, want false", antipode, got)
	}
	antipodeCell := cellIDFromPoint(antipode)
	if got := it.LocateCellID(antipodeCell); got != Disjoint {
		t.Errorf("it.LocateCellID(%v) = %v, want %v", antipodeCell, got, Disjoint)
	}
}

func TestShapeIndexMakeAndAbsorbCellSync(t *testing.T) {
	// Incremental Add/Remove updates on a built index currently deadlock
	// (golang/geo#67), so exercise makeIndexCell and absorbIndexCell directly
	// to verify out-of-order insertion, replacement, and deletion keep cells and
	// cellValues strictly sorted and synchronized.
	index := NewShapeIndex()
	tr := newTracker()
	tr.addShape(0, true)
	children := CellIDFromFace(0).Children()
	cell0, cell1, cell2 := children[0], children[1], children[2]

	// Insert last, then first, then middle to exercise append, front insert, and middle insert.
	index.makeIndexCell(PaddedCellFromCellID(cell2, cellPadding), nil, tr)
	orig2 := index.cellValues[0]
	index.makeIndexCell(PaddedCellFromCellID(cell0, cellPadding), nil, tr)
	orig0 := index.cellValues[0]
	index.makeIndexCell(PaddedCellFromCellID(cell1, cellPadding), nil, tr)
	orig1 := index.cellValues[1]

	wantIDs := []CellID{cell0, cell1, cell2}
	wantVals := []*ShapeIndexCell{orig0, orig1, orig2}
	if !slices.Equal(index.cells, wantIDs) {
		t.Fatalf("after out-of-order inserts: index.cells = %v, want %v", index.cells, wantIDs)
	}
	if !slices.Equal(index.cellValues, wantVals) {
		t.Fatalf("after out-of-order inserts: index.cellValues = %v, want %v", index.cellValues, wantVals)
	}

	// Replace an existing cell in-place without duplicating its CellID.
	index.makeIndexCell(PaddedCellFromCellID(cell2, cellPadding), nil, tr)
	replaced2 := index.cellValues[2]
	if !slices.Equal(index.cells, wantIDs) {
		t.Fatalf("after replace(%v): index.cells = %v, want %v", cell2, index.cells, wantIDs)
	}
	if replaced2 == nil || replaced2 == orig2 || index.cellValues[0] != orig0 || index.cellValues[1] != orig1 {
		t.Fatalf("after replace(%v): index.cellValues = %v, want [%p, %p, new!=%p]",
			cell2, index.cellValues, orig0, orig1, orig2)
	}

	// Delete the first element via absorbIndexCell.
	absIter := index.Iterator()
	if got := absIter.LocateCellID(cell0); got != Indexed {
		t.Fatalf("absIter.LocateCellID(%v) = %v, want %v", cell0, got, Indexed)
	}
	index.absorbIndexCell(PaddedCellFromCellID(cell0, cellPadding), absIter, nil, newTracker())
	if want := []CellID{cell1, cell2}; !slices.Equal(index.cells, want) {
		t.Fatalf("after absorbIndexCell(%v): index.cells = %v, want %v", cell0, index.cells, want)
	}
	if want := []*ShapeIndexCell{orig1, replaced2}; !slices.Equal(index.cellValues, want) {
		t.Fatalf("after absorbIndexCell(%v): index.cellValues = %v, want %v", cell0, index.cellValues, want)
	}

	// Delete the last element via absorbIndexCell.
	absIter = index.Iterator()
	if got := absIter.LocateCellID(cell2); got != Indexed {
		t.Fatalf("absIter.LocateCellID(%v) = %v, want %v", cell2, got, Indexed)
	}
	index.absorbIndexCell(PaddedCellFromCellID(cell2, cellPadding), absIter, nil, newTracker())
	if want := []CellID{cell1}; !slices.Equal(index.cells, want) {
		t.Errorf("after absorbIndexCell(%v): index.cells = %v, want %v", cell2, index.cells, want)
	}
	if want := []*ShapeIndexCell{orig1}; !slices.Equal(index.cellValues, want) {
		t.Errorf("after absorbIndexCell(%v): index.cellValues = %v, want %v", cell2, index.cellValues, want)
	}

	// Reset clears both parallel slices from a non-empty state.
	index.Reset()
	if len(index.cells) != 0 || len(index.cellValues) != 0 {
		t.Errorf("index.Reset() left (%d cells, %d values), want (0, 0)", len(index.cells), len(index.cellValues))
	}
}

func BenchmarkShapeIndexIteratorNewAndLocatePoint(b *testing.B) {
	center := PointFromCoords(1, 0.25, 0.25)
	loop := RegularLoop(center, 10*s1.Degree, 64)
	loop.index.Build()
	queryPt := PointFromCoords(1, 0.26, 0.25)

	b.ReportAllocs()
	for b.Loop() {
		it := loop.index.Iterator()
		if !it.LocatePoint(queryPt) {
			b.Fatalf("it.LocatePoint(%v) = false, want true", queryPt)
		}
	}
}
