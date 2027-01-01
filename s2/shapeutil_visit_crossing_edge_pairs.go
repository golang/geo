// Copyright 2026 Google Inc. All rights reserved.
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

import "fmt"

type edgePairVisitor func(a, b ShapeEdge, isInterior bool) bool

// appendShapeEdges appends all edges in the given ShapeIndexCell to dst.
func appendShapeEdges(index *ShapeIndex, cell *ShapeIndexCell, dst []ShapeEdge) []ShapeEdge {
	for _, clipped := range cell.shapes {
		shapeID := clipped.shapeID
		shape := index.Shape(shapeID)
		if shape == nil {
			continue
		}
		for _, edgeID := range clipped.edges {
			dst = append(dst, ShapeEdge{
				ID:   ShapeEdgeID{ShapeID: shapeID, EdgeID: int32(edgeID)},
				Edge: shape.Edge(edgeID),
			})
		}
	}
	return dst
}

// visitCellCrossings visits all crossing edge pairs within a single ShapeIndexCell.
// It returns false if visitor returns false.
func visitCellCrossings(edges []ShapeEdge, crossingType CrossingType, visitor edgePairVisitor) bool {
	needAdjacent := crossingType == CrossingTypeAll
	numEdges := len(edges)
	for i := 0; i+1 < numEdges; i++ {
		a := edges[i]
		j := i + 1
		// Skip adjacent consecutive edges (AB, BC) when needAdjacent is false.
		if !needAdjacent && a.Edge.V1 == edges[j].Edge.V0 {
			j++
			if j >= numEdges {
				break
			}
		}
		crosser := NewEdgeCrosser(a.Edge.V0, a.Edge.V1)
		var prevC Point
		hasC := false
		for ; j < numEdges; j++ {
			b := edges[j]
			if !hasC || prevC != b.Edge.V0 {
				crosser.RestartAt(b.Edge.V0)
				hasC = true
			}
			prevC = b.Edge.V1
			sign := crosser.ChainCrossingSign(b.Edge.V1)
			if sign == DoNotCross || (crossingType == CrossingTypeInterior && sign != Cross) {
				continue
			}
			if !visitor(a, b, sign == Cross) {
				return false
			}
		}
	}
	return true
}

// visitCrossingEdgePairs visits all crossing edge pairs in index, stopping early
// and returning false if visitor returns false.
func visitCrossingEdgePairs(index *ShapeIndex, crossingType CrossingType, visitor edgePairVisitor) bool {
	var edges []ShapeEdge
	for it := index.Iterator(); !it.Done(); it.Next() {
		edges = appendShapeEdges(index, it.IndexCell(), edges[:0])
		if !visitCellCrossings(edges, crossingType, visitor) {
			return false
		}
	}
	return true
}

// findCrossingError returns a non-nil error if the crossing edge pair (a, b)
// violates Loop or Polygon validity rules.
func findCrossingError(shape Shape, a, b ShapeEdge, isInterior bool) error {
	isPolygon := shape.NumChains() > 1
	ap := shape.ChainPosition(int(a.ID.EdgeID))
	bp := shape.ChainPosition(int(b.ID.EdgeID))
	if isInterior {
		if ap.ChainID != bp.ChainID {
			return fmt.Errorf("loop %d edge %d crosses loop %d edge %d", ap.ChainID, ap.Offset, bp.ChainID, bp.Offset)
		}
		if isPolygon {
			return fmt.Errorf("loop %d: edge %d crosses edge %d", ap.ChainID, ap.Offset, bp.Offset)
		}
		return fmt.Errorf("edge %d crosses edge %d", ap.Offset, bp.Offset)
	}

	// Only check each shared vertex once (when both edges end at the shared vertex).
	if a.Edge.V1 != b.Edge.V1 {
		return nil
	}
	if ap.ChainID == bp.ChainID {
		if isPolygon {
			return fmt.Errorf("loop %d: edge %d has duplicate vertex with edge %d", ap.ChainID, ap.Offset, bp.Offset)
		}
		return fmt.Errorf("edge %d has duplicate vertex with edge %d", ap.Offset, bp.Offset)
	}

	aLen := shape.Chain(ap.ChainID).Length
	bLen := shape.Chain(bp.ChainID).Length
	aNext := (ap.Offset + 1) % aLen
	bNext := (bp.Offset + 1) % bLen
	a2 := shape.ChainEdge(ap.ChainID, aNext).V1
	b2 := shape.ChainEdge(bp.ChainID, bNext).V1
	if a.Edge.V0 == b.Edge.V0 || a.Edge.V0 == b2 {
		return fmt.Errorf("loop %d edge %d has duplicate near loop %d edge %d", ap.ChainID, ap.Offset, bp.ChainID, bp.Offset)
	}
	// Loops in a ShapeIndex have interior on the left; check both orientations
	// to detect vertex crossings even when one wedge contains the other's complement.
	overlaps := WedgeRelation(a.Edge.V0, a.Edge.V1, a2, b.Edge.V0, b2) == WedgeProperlyOverlaps
	overlapsRev := WedgeRelation(a.Edge.V0, a.Edge.V1, a2, b2, b.Edge.V0) == WedgeProperlyOverlaps
	if overlaps && overlapsRev {
		return fmt.Errorf("loop %d edge %d crosses loop %d edge %d", ap.ChainID, ap.Offset, bp.ChainID, bp.Offset)
	}
	return nil
}

// findSelfIntersection reports whether the single shape in index has any
// self-intersections, duplicate vertices within a loop, shared edges between
// loops, or loops that cross at a shared vertex.
func findSelfIntersection(index *ShapeIndex) error {
	if index == nil || index.Len() == 0 {
		return nil
	}
	var err error
	visitCrossingEdgePairs(index, CrossingTypeNonAdjacent, func(a, b ShapeEdge, isInterior bool) bool {
		shape := index.Shape(a.ID.ShapeID)
		if shape == nil {
			return true
		}
		err = findCrossingError(shape, a, b, isInterior)
		return err == nil
	})
	return err
}
