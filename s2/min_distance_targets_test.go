// Copyright 2019 Google Inc. All rights reserved.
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
	"reflect"
	"testing"

	"github.com/golang/geo/s1"
)

func TestDistanceTargetMinCellTargetUpdateDistanceToCellWhenEqual(t *testing.T) {
	var minDist minDistance

	targetCell := CellFromCellID(cellIDFromPoint(parsePoint("0:1")))
	target := NewMinDistanceToCellTarget(targetCell)
	dist := minDist.infinity()
	cell := CellFromCellID(cellIDFromPoint(parsePoint("0:0")))

	// First call should pass.
	dist0, ok := target.updateDistanceToCell(cell, dist)
	if !ok {
		t.Errorf("target.updateDistanceToCell(%v, %v) should have succeeded", cell, dist)
	}
	// Second call should fail.
	if _, ok := target.updateDistanceToCell(cell, dist0); ok {
		t.Errorf("target.updateDistanceToCell(%v, %v) should have failed", cell, dist0)
	}
}

func TestDistanceTargetMinCellTargetUpdateDistanceToEdgeWhenEqual(t *testing.T) {
	var minDist minDistance

	targetCell := CellFromCellID(cellIDFromPoint(parsePoint("0:1")))
	target := NewMinDistanceToCellTarget(targetCell)
	dist := minDist.infinity()
	pts := parsePoints("0:-1, 0:1")
	edge := Edge{pts[0], pts[1]}

	// First call should pass.
	dist0, ok := target.updateDistanceToEdge(edge, dist)
	if !ok {
		t.Errorf("target.updateDistanceToEdge(%v, %v) should have succeeded", edge, dist)
	}
	// Second call should fail.
	if _, ok := target.updateDistanceToEdge(edge, dist0); ok {
		t.Errorf("target.updateDistanceToEdge(%v, %v) should have failed", edge, dist0)
	}
}

func TestDistanceTargetMinCellTargetVisitContainingShapes(t *testing.T) {
	// Only shapes 2 and 4 should contain a very small cell near 1:1.
	index := makeShapeIndex("1:1 # 1:1, 2:2 # 0:0, 0:3, 3:0 | 6:6, 6:9, 9:6 | -1:-1, -1:5, 5:-1")
	targetCell := CellFromCellID(cellIDFromPoint(parsePoint("1:1")))
	target := NewMinDistanceToCellTarget(targetCell)

	if got, want := containingShapesForTarget(target, index, 1), []int{2}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 1) = %+v, want %+v", target, shapeIndexDebugString(index, false), got, want)
	}
	if got, want := containingShapesForTarget(target, index, 5), []int{2, 4}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", target, shapeIndexDebugString(index, false), got, want)
	}

	// For a larger cell that properly contains one or more index cells, all
	// shapes that intersect the first such cell in CellID order are returned.
	// In the test below, this happens to again be the 1st and 3rd polygons
	// (whose shape_ids are 2 and 4).
	target2 := NewMinDistanceToCellTarget(CellFromCellID(targetCell.ID().Parent(5)))
	if got, want := containingShapesForTarget(target2, index, 5), []int{2, 4}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", target2, shapeIndexDebugString(index, false), got, want)
	}
}

func TestDistanceTargetMinCellUnionTargetUpdateDistanceToCellWhenEqual(t *testing.T) {
	t.Skip("MinDistanceToCellUnionTarget not yet implemented")
	// TODO(roberts): Uncomment when implemented.
	/*
		var minDist minDistance

		targetCellUnion := CellUnion([]CellID{cellIDFromPoint(parsePoint("0:1"))})
		target := NewMinDistanceToCellUnionTarget(targetCellUnion)
		dist := minDist.infinity()
		cell := CellFromCellID(cellIDFromPoint(parsePoint("0:0")))

		// First call should pass.
		dist0, ok := target.updateDistanceToCell(cell, dist)
		if !ok {
			t.Errorf("target.updateDistanceToCell(%v, %v) should have succeeded", cell, dist)
		}
		// Second call should fail.
		if dist1, ok := target.updateDistanceToCell(cell, dist0); ok {
			t.Errorf("target.updateDistanceToCell(%v, %v) should have failed", cell, dist0)
		}
	*/
}

func TestDistanceTargetMinCellUnionTargetUpdateDistanceToEdgeWhenEqual(t *testing.T) {
	t.Skip("MinDistanceToCellUnionTarget not yet implemented")
	// TODO(roberts): Uncomment when implemented.
	/*
		var minDist minDistance

		targetCellUnion := CellUnion([]CellID{cellIDFromPoint(parsePoint("0:1"))})
		target := NewMinDistanceToCellUnionTarget(targetCellUnion)
		dist := minDist.infinity()
		pts := parsePoints("0:-1, 0:1")
		edge := Edge{pts[0], pts[1]}

		// First call should pass.
		dist0, ok := target.updateDistanceToEdge(edge, dist)
		if !ok {
			t.Errorf("target.updateDistanceToEdge(%v, %v) should have succeeded", edge, dist)
		}
		// Second call should fail.
		if dist1, ok := target.updateDistanceToEdge(edge, dist0); ok {
			t.Errorf("target.updateDistanceToEdge(%v, %v) should have failed", edge, dist0)
		}
	*/
}

func TestDistanceTargetMinCellUnionTargetVisitContainingShapes(t *testing.T) {
	t.Skip("MinDistanceToCellUnionTarget not yet implemented")
	// TODO(roberts): Uncomment when implemented.
	/*
		index := makeShapeIndex("1:1 # 1:1, 2:2 # 0:0, 0:3, 3:0 | 6:6, 6:9, 9:6 | -1:-1, -1:5, 5:-1")

		// Shapes 2 and 4 contain the leaf cell near 1:1, while shape 3 contains the
		// leaf cell near 7:7.
		targetCellUnion := CellUnion([]CellID{
			cellIDFromPoint(parsePoint("1:1")),
			cellIDFromPoint(parsePoint("7:7")),
		})
		target := NewMinDistanceToCellUnionTarget(targetCellUnion)

		if got, want := containingShapesForTarget(target, index, 1), []int{2}; !reflect.DeepEqual(got, want) {
			t.Errorf("containingShapesForTarget(%v, %q, 1) = %+v, want %+v", targetEdge, shapeIndexDebugString(index, false), got, want)
		}
		if got, want := containingShapesForTarget(target, index, 5), []int{2, 3, 4}; !reflect.DeepEqual(got, want) {
			t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", targetEdge, shapeIndexDebugString(index, false), got, want)
		}
	*/
}

func TestDistanceTargetMinEdgeTargetUpdateDistanceToCellWhenEqual(t *testing.T) {
	var minDist minDistance

	targetEdge := parsePoints("1:0, 1:1")
	target := NewMinDistanceToEdgeTarget(Edge{targetEdge[0], targetEdge[1]})
	dist := minDist.infinity()
	cell := CellFromCellID(cellIDFromPoint(parsePoint("0:0")))

	// First call should pass.
	dist0, ok := target.updateDistanceToCell(cell, dist)
	if !ok {
		t.Errorf("target.updateDistanceToCell(%v, %v) should have succeeded", cell, dist)
	}
	// Second call should fail.
	if _, ok := target.updateDistanceToCell(cell, dist0); ok {
		t.Errorf("target.updateDistanceToCell(%v, %v) should have failed", cell, dist0)
	}
}

func TestDistanceTargetMinEdgeTargetUpdateDistanceToEdgeWhenEqual(t *testing.T) {
	var minDist minDistance

	targetEdge := parsePoints("1:0, 1:1")
	target := NewMinDistanceToEdgeTarget(Edge{targetEdge[0], targetEdge[1]})
	dist := minDist.infinity()
	pts := parsePoints("0:-1, 0:1")
	edge := Edge{pts[0], pts[1]}

	// First call should pass.
	dist0, ok := target.updateDistanceToEdge(edge, dist)
	if !ok {
		t.Errorf("target.updateDistanceToEdge(%v, %v) should have succeeded", edge, dist)
	}
	// Second call should fail.
	if _, ok := target.updateDistanceToEdge(edge, dist0); ok {
		t.Errorf("target.updateDistanceToEdge(%v, %v) should have failed", edge, dist0)
	}
}

func TestDistanceTargetMinEdgeTargetVisitContainingShapes(t *testing.T) {
	// Only shapes 2 and 4 should contain the target point.
	index := makeShapeIndex("1:1 # 1:1, 2:2 # 0:0, 0:3, 3:0 | 6:6, 6:9, 9:6 | 0:0, 0:4, 4:0")

	targetEdge := parsePoints("1:2, 2:1")
	target := NewMinDistanceToEdgeTarget(Edge{targetEdge[0], targetEdge[1]})

	if got, want := containingShapesForTarget(target, index, 1), []int{2}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 1) = %+v, want %+v", targetEdge, shapeIndexDebugString(index, false), got, want)
	}
	if got, want := containingShapesForTarget(target, index, 5), []int{2, 4}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", targetEdge, shapeIndexDebugString(index, false), got, want)
	}
}

func TestDistanceTargetMinPointTargetUpdateDistanceToCellWhenEqual(t *testing.T) {
	target := NewMinDistanceToPointTarget(parsePoint("1:0"))
	var minDist minDistance
	dist := minDist.infinity()
	cell := CellFromCellID(cellIDFromPoint(parsePoint("0:0")))

	// First call should pass.
	dist1, ok := target.updateDistanceToCell(cell, dist)
	if !ok {
		t.Errorf("target.updateDistanceToCell(%v, %v) should have succeeded", cell, dist)
	}
	// Second call should fail.
	if _, ok := target.updateDistanceToCell(cell, dist1); ok {
		t.Errorf("target.updateDistanceToCell(%v, %v) should have failed", cell, dist)
	}
}

func TestDistanceTargetMinPointTargetUpdateDistanceToEdgeWhenEqual(t *testing.T) {
	target := NewMinDistanceToPointTarget(parsePoint("1:0"))
	var minDist minDistance
	dist := minDist.infinity()
	edge := parsePoints("0:-1, 0:1")

	// First call should pass.
	dist1, ok := target.updateDistanceToEdge(Edge{edge[0], edge[1]}, dist)
	if !ok {
		t.Errorf("target.updateDistanceToEdge(%v, %v) should have succeeded", edge, dist)
	}
	// Second call should fail.
	if _, ok := target.updateDistanceToEdge(Edge{edge[0], edge[1]}, dist1); ok {
		t.Errorf("target.updateDistanceToEdge(%v, %v) should have failed", edge, dist1)
	}
}

func TestDistanceTargetMinPointTargetVisitContainingShapes(t *testing.T) {
	// Only shapes 2 and 4 should contain the target point.
	index := makeShapeIndex("1:1 # 1:1, 2:2 # 0:0, 0:3, 3:0 | 6:6, 6:9, 9:6 | 0:0, 0:4, 4:0")
	point := parsePoint("1:1")
	target := NewMinDistanceToPointTarget(point)

	if got, want := containingShapesForTarget(target, index, 1), []int{2}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 1) = %+v, want %+v", point, shapeIndexDebugString(index, false), got, want)
	}
	if got, want := containingShapesForTarget(target, index, 5), []int{2, 4}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", point, shapeIndexDebugString(index, false), got, want)
	}
}

func TestDistanceTargetMinShapeIndexTargetUpdateDistanceToCellWhenEqual(t *testing.T) {
	index := makeShapeIndex("1:0 # #")
	target := NewMinDistanceToShapeIndexTarget(index)
	var minDist minDistance
	dist := minDist.infinity()
	cell := CellFromCellID(cellIDFromPoint(parsePoint("0:0")))

	// First call should pass.
	dist1, ok := target.updateDistanceToCell(cell, dist)
	if !ok {
		t.Errorf("target.updateDistanceToCell(%v, %v) should have succeeded", cell, dist)
	}

	// Repeat call should fail.
	if _, ok := target.updateDistanceToCell(cell, dist1); ok {
		t.Errorf("target.updateDistanceToCell(%v, %v) should have failed", cell, dist1)
	}
}

func TestDistanceTargetMinShapeIndexTargetUpdateDistanceToEdgeWhenEqual(t *testing.T) {
	index := makeShapeIndex("1:0 # #")
	target := NewMinDistanceToShapeIndexTarget(index)
	var minDist minDistance
	dist := minDist.infinity()

	pts := parsePoints("0:-1, 0:1")
	edge := Edge{pts[0], pts[1]}

	// First call should pass.
	dist0, ok := target.updateDistanceToEdge(edge, dist)
	if !ok {
		t.Errorf("target.updateDistanceToEdge(%v, %v) should have succeeded", edge, dist)
	}
	// Second call should fail.
	if _, ok := target.updateDistanceToEdge(edge, dist0); ok {
		t.Errorf("target.updateDistanceToEdge(%v, %v) should have failed", edge, dist0)
	}
}

func TestDistanceTargetMinShapeIndexTargetVisitContainingShapes(t *testing.T) {
	// Create an index containing a repeated grouping of one point, one
	// polyline, and one polygon.
	index := makeShapeIndex("1:1 | 4:4 | 7:7 | 10:10 # " +
		"1:1, 1:2 | 4:4, 4:5 | 7:7, 7:8 | 10:10, 10:11 # " +
		"0:0, 0:3, 3:0 | 3:3, 3:6, 6:3 | 6:6, 6:9, 9:6 | 9:9, 9:12, 12:9")

	// Construct a target consisting of one point, one polyline, and one polygon
	// with two loops where only the second loop is contained by a polygon in
	// the index above.
	targetIndex := makeShapeIndex("1:1 # 4:5, 5:4 # 20:20, 20:21, 21:20; 10:10, 10:11, 11:10")
	target := NewMinDistanceToShapeIndexTarget(targetIndex)

	// These are the shape_ids of the 1st, 2nd, and 4th polygons of "index"
	// (noting that the 4 points are represented by one PointVector).
	if got, want := containingShapesForTarget(target, index, 5), []int{5, 6, 8}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", target, shapeIndexDebugString(index, false), got, want)
	}
}

func TestDistanceTargetMinShapeIndexTargetVisitContainingShapesEmptyAndFull(t *testing.T) {
	// Verify that VisitContainingShapes never returns empty polygons and always
	// returns full polygons (i.e., those containing the entire sphere).

	// Creating an index containing one empty and one full polygon.
	index := makeShapeIndex("# # empty | full")

	// Check only the full polygon is returned for a point target.
	pointIndex := makeShapeIndex("1:1 # #")
	pointTarget := NewMinDistanceToShapeIndexTarget(pointIndex)
	if got, want := containingShapesForTarget(pointTarget, index, 5), []int{1}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", pointTarget, shapeIndexDebugString(index, false), got, want)
	}

	// Check only the full polygon is returned for a full polygon target.
	fullPolygonIndex := makeShapeIndex("# # full")
	fullTarget := NewMinDistanceToShapeIndexTarget(fullPolygonIndex)
	if got, want := containingShapesForTarget(fullTarget, index, 5), []int{1}; !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", fullTarget, shapeIndexDebugString(index, false), got, want)
	}

	// Check that nothing is returned for an empty polygon target.  (An empty
	// polygon has no connected components and does not intersect anything, so
	// according to the API of GetContainingShapes nothing should be returned.)
	emptyPolygonIndex := makeShapeIndex("# # empty")
	emptyTarget := NewMinDistanceToShapeIndexTarget(emptyPolygonIndex)
	if got, want := containingShapesForTarget(emptyTarget, index, 5), []int(nil); !reflect.DeepEqual(got, want) {
		t.Errorf("containingShapesForTarget(%v, %q, 5) = %+v, want %+v", emptyTarget, shapeIndexDebugString(index, false), got, want)
	}
}

func TestMinDistanceSentinelsAndBound(t *testing.T) {
	var minD minDistance
	if got, want := minD.negative().chordAngle(), s1.NegativeChordAngle; got != want {
		t.Errorf("minDistance.negative().chordAngle() = %v, want %v", got, want)
	}
	if got, want := minD.zero().chordAngle(), s1.ChordAngle(0); got != want {
		t.Errorf("minDistance.zero().chordAngle() = %v, want %v", got, want)
	}
	if got, want := minD.infinity().chordAngle(), s1.InfChordAngle(); got != want {
		t.Errorf("minDistance.infinity().chordAngle() = %v, want %v", got, want)
	}
	ca := s1.ChordAngleFromAngle(0.5)
	if got, want := minDistance(ca).chordAngleBound(), ca.Expanded(ca.MaxAngleError()); got != want {
		t.Errorf("minDistance(%v).chordAngleBound() = %v, want %v", ca, got, want)
	}
}

func TestMinDistanceToPointTargetCapBoundUpdatePointAndMaxError(t *testing.T) {
	var minD minDistance
	p0 := parsePoint("0:0")
	p1 := parsePoint("0:1")
	far := parsePoint("0:90")
	maxErr := s1.ChordAngleFromAngle(0.01)

	ptTarget := NewMinDistanceToPointTarget(p1)
	ptCap := ptTarget.capBound()
	if got := ptCap.ContainsPoint(p1); !got {
		t.Errorf("MinDistanceToPointTarget(%v).capBound().ContainsPoint(%v) = %v, want true", p1, p1, got)
	}
	if got := ptCap.ContainsPoint(far); got {
		t.Errorf("MinDistanceToPointTarget(%v).capBound().ContainsPoint(%v) = %v, want false", p1, far, got)
	}
	d, ok := ptTarget.updateDistanceToPoint(p0, minD.infinity())
	if !ok {
		t.Fatalf("MinDistanceToPointTarget(%v).updateDistanceToPoint(%v, inf) = false, want true", p1, p0)
	}
	if got, want := d.chordAngle().Angle().Degrees(), 1.0; math.Abs(got-want) > 1e-12 {
		t.Errorf("MinDistanceToPointTarget(%v).updateDistanceToPoint(%v) = %v deg, want %v deg", p1, p0, got, want)
	}
	if _, ok := ptTarget.updateDistanceToPoint(p0, d); ok {
		t.Errorf("MinDistanceToPointTarget(%v).updateDistanceToPoint(%v, %v) = true, want false", p1, p0, d)
	}
	if got := ptTarget.setMaxError(maxErr); got {
		t.Errorf("MinDistanceToPointTarget.setMaxError(%v) = %v, want false", maxErr, got)
	}
}

func TestMinDistanceToEdgeTargetCapBoundUpdatePointAndMaxError(t *testing.T) {
	var minD minDistance
	p0 := parsePoint("0:0")
	p1 := parsePoint("0:1")
	p2 := parsePoint("0:2")
	far := parsePoint("0:90")
	edge := Edge{p0, p2}
	maxErr := s1.ChordAngleFromAngle(0.01)

	edgeTarget := NewMinDistanceToEdgeTarget(edge)
	edgeCap := edgeTarget.capBound()
	if !edgeCap.Center().ApproxEqual(p1) {
		t.Errorf("MinDistanceToEdgeTarget(%v).capBound().Center() = %v, want ~%v", edge, edgeCap.Center(), p1)
	}
	for _, pt := range []Point{Interpolate(0.25, edge.V0, edge.V1), p1, Interpolate(0.75, edge.V0, edge.V1)} {
		if got := edgeCap.ContainsPoint(pt); !got {
			t.Errorf("MinDistanceToEdgeTarget(%v).capBound().ContainsPoint(%v) = %v, want true", edge, pt, got)
		}
	}
	for _, pt := range []Point{edge.V0, edge.V1} {
		if got := edgeCap.Expanded(1e-15).ContainsPoint(pt); !got {
			t.Errorf("MinDistanceToEdgeTarget(%v).capBound().Expanded(1e-15).ContainsPoint(%v) = %v, want true", edge, pt, got)
		}
	}
	if got := edgeCap.ContainsPoint(far); got {
		t.Errorf("MinDistanceToEdgeTarget(%v).capBound().ContainsPoint(%v) = %v, want false", edge, far, got)
	}
	d, ok := edgeTarget.updateDistanceToPoint(p1, minD.infinity())
	if !ok {
		t.Fatalf("MinDistanceToEdgeTarget(%v).updateDistanceToPoint(%v, inf) = false, want true", edge, p1)
	}
	if got := d.chordAngle().Angle(); got > 1e-12 {
		t.Errorf("MinDistanceToEdgeTarget(%v).updateDistanceToPoint(%v) = %v, want <= 1e-12", edge, p1, got)
	}
	if got := edgeTarget.setMaxError(maxErr); got {
		t.Errorf("MinDistanceToEdgeTarget.setMaxError(%v) = %v, want false", maxErr, got)
	}
}

func TestMinDistanceToCellTargetCapBoundUpdatePointAndMaxError(t *testing.T) {
	var minD minDistance
	p0 := parsePoint("0:0")
	p1 := parsePoint("0:1")
	far := parsePoint("0:90")
	cell := CellFromPoint(p1)
	maxErr := s1.ChordAngleFromAngle(0.01)

	cellTarget := NewMinDistanceToCellTarget(cell)
	cellCap := cellTarget.capBound()
	if got := cellCap.ContainsCell(cell); !got {
		t.Errorf("MinDistanceToCellTarget(%v).capBound().ContainsCell(%v) = %v, want true", cell.ID(), cell.ID(), got)
	}
	if got := cellCap.ContainsPoint(far); got {
		t.Errorf("MinDistanceToCellTarget(%v).capBound().ContainsPoint(%v) = %v, want false", cell.ID(), far, got)
	}
	d, ok := cellTarget.updateDistanceToPoint(p1, minD.infinity())
	if !ok {
		t.Fatalf("MinDistanceToCellTarget(%v).updateDistanceToPoint(%v, inf) = false, want true", cell.ID(), p1)
	}
	if got := d.chordAngle(); got != 0 {
		t.Errorf("MinDistanceToCellTarget(%v).updateDistanceToPoint(%v) = %v, want 0", cell.ID(), p1, got)
	}
	d, ok = cellTarget.updateDistanceToPoint(p0, minD.infinity())
	if !ok {
		t.Fatalf("MinDistanceToCellTarget(%v).updateDistanceToPoint(%v, inf) = false, want true", cell.ID(), p0)
	}
	if got, want := d.chordAngle().Angle().Degrees(), 1.0; math.Abs(got-want) > 1e-6 {
		t.Errorf("MinDistanceToCellTarget(%v).updateDistanceToPoint(%v) = %v deg, want %v deg", cell.ID(), p0, got, want)
	}
	if got := cellTarget.setMaxError(maxErr); got {
		t.Errorf("MinDistanceToCellTarget.setMaxError(%v) = %v, want false", maxErr, got)
	}
}

func TestMinDistanceToShapeIndexTargetCapBoundUpdatePointAndMaxError(t *testing.T) {
	var minD minDistance
	center := parsePoint("0:0")
	// Use the frame's x-axis so far is 90 degrees from center and aligned with
	// loop.Vertex(0) (exact minimum distance 88 degrees).
	frame := getFrame(center)
	far := frame.col(0)
	maxErr := s1.ChordAngleFromAngle(0.01)

	// Build an index with >30 edges so default queries use the indexed path
	// rather than falling back to brute force.
	loop := RegularLoop(center, s1.Angle(2)*s1.Degree, 40)
	idx := NewShapeIndex()
	idx.Add(loop)
	idxTarget := NewMinDistanceToShapeIndexTarget(idx)

	idxCap := idxTarget.capBound()
	for _, pt := range []Point{center, loop.Vertex(0), loop.Vertex(20)} {
		if got := idxCap.ContainsPoint(pt); !got {
			t.Errorf("MinDistanceToShapeIndexTarget.capBound().ContainsPoint(%v) = %v, want true", pt, got)
		}
	}
	if got := idxCap.ContainsPoint(far); got {
		t.Errorf("MinDistanceToShapeIndexTarget.capBound().ContainsPoint(%v) = %v, want false", far, got)
	}

	// Run exact-distance queries before setting maxError so maxError does not
	// relax precision on the indexed vs. brute-force comparison.
	dCenter, ok := idxTarget.updateDistanceToPoint(center, minD.infinity())
	if !ok {
		t.Fatalf("MinDistanceToShapeIndexTarget.updateDistanceToPoint(%v, inf) = false, want true", center)
	}
	if got := dCenter.chordAngle().Angle(); got > 1e-12 {
		t.Errorf("MinDistanceToShapeIndexTarget.updateDistanceToPoint(%v) = %v, want <= 1e-12", center, got)
	}

	dIndexed, ok := idxTarget.updateDistanceToPoint(far, minD.infinity())
	if !ok {
		t.Fatalf("MinDistanceToShapeIndexTarget(indexed).updateDistanceToPoint(%v, inf) = false, want true", far)
	}
	idxTarget.setUseBruteForce(true)
	dBF, ok := idxTarget.updateDistanceToPoint(far, minD.infinity())
	if !ok {
		t.Fatalf("MinDistanceToShapeIndexTarget(bruteForce).updateDistanceToPoint(%v, inf) = false, want true", far)
	}
	gotIndexed := dIndexed.chordAngle().Angle().Degrees()
	gotBF := dBF.chordAngle().Angle().Degrees()
	const wantDeg = 88.0
	if math.Abs(gotIndexed-wantDeg) > 1e-12 {
		t.Errorf("MinDistanceToShapeIndexTarget(indexed).updateDistanceToPoint(%v) = %v deg, want %v deg", far, gotIndexed, wantDeg)
	}
	if math.Abs(gotBF-wantDeg) > 1e-12 {
		t.Errorf("MinDistanceToShapeIndexTarget(bruteForce).updateDistanceToPoint(%v) = %v deg, want %v deg", far, gotBF, wantDeg)
	}
	if math.Abs(gotIndexed-gotBF) > 1e-12 {
		t.Errorf("MinDistanceToShapeIndexTarget indexed (%v deg) != bruteForce (%v deg)", gotIndexed, gotBF)
	}

	if got := idxTarget.setMaxError(maxErr); !got {
		t.Errorf("MinDistanceToShapeIndexTarget.setMaxError(%v) = %v, want true", maxErr, got)
	}
}
