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

import (
	"sync"
	"testing"
)

// set padding to at least twice the maximum error for reliable results.
const shapeIndexCellPadding = 2 * (faceClipErrorUVCoord + intersectsRectErrorUVDist)

func padCell(id CellID, paddingUV float64) Shape {
	face, i, j, _ := id.faceIJOrientation()

	uv := ijLevelToBoundUV(i, j, id.Level()).ExpandedByMargin(paddingUV)

	vertices := make([]Point, 4)
	for i, v := range uv.Vertices() {
		vertices[i] = Point{faceUVToXYZ(face, v.X, v.Y).Normalize()}
	}

	return LaxLoopFromPoints(vertices)
}

func TestShapeIndexRegionCapBound(t *testing.T) {
	id := CellIDFromString("3/0123012301230123012301230123")

	// Add a polygon that is slightly smaller than the cell being tested.
	index := NewShapeIndex()
	index.Add(padCell(id, -shapeIndexCellPadding))

	cellBound := CellFromCellID(id).CapBound()
	indexBound := index.Region().CapBound()
	if !indexBound.Contains(cellBound) {
		t.Errorf("%v.Contains(%v) = false, want true", indexBound, cellBound)
	}

	// Note that CellUnion.CapBound returns a slightly larger bound than
	// Cell.CapBound even when the cell union consists of a single CellID.
	if got, want := indexBound.Radius(), 1.00001*cellBound.Radius(); got > want {
		t.Errorf("%v.CapBound.Radius() = %v, want %v", index, got, want)
	}
}

func TestShapeIndexRegionRectBound(t *testing.T) {
	id := CellIDFromString("3/0123012301230123012301230123")

	// Add a polygon that is slightly smaller than the cell being tested.
	index := NewShapeIndex()
	index.Add(padCell(id, -shapeIndexCellPadding))
	cellBound := CellFromCellID(id).RectBound()
	indexBound := index.Region().RectBound()

	if indexBound != cellBound {
		t.Errorf("%v.RectBound() = %v, want %v", index, indexBound, cellBound)
	}
}

func TestShapeIndexRegionCellUnionBoundMultipleFaces(t *testing.T) {
	have := []CellID{
		CellIDFromString("3/00123"),
		CellIDFromString("2/11200013"),
	}

	index := NewShapeIndex()
	for _, id := range have {
		index.Add(padCell(id, -shapeIndexCellPadding))
	}

	got := index.Region().CellUnionBound()

	sortCellIDs(have)

	if !CellUnion(have).Equal(CellUnion(got)) {
		t.Errorf("%v.CellUnionBound() = %v, want %v", index, got, have)
	}
}

func TestShapeIndexRegionCellUnionBoundOneFace(t *testing.T) {
	// This tests consists of 3 pairs of CellIDs.  Each pair is located within
	// one of the children of face 5, namely the cells 5/0, 5/1, and 5/3.
	// We expect CellUnionBound to compute the smallest cell that bounds the
	// pair on each face.
	have := []CellID{
		CellIDFromString("5/010"),
		CellIDFromString("5/0211030"),
		CellIDFromString("5/110230123"),
		CellIDFromString("5/11023021133"),
		CellIDFromString("5/311020003003030303"),
		CellIDFromString("5/311020023"),
	}

	want := []CellID{
		CellIDFromString("5/0"),
		CellIDFromString("5/110230"),
		CellIDFromString("5/3110200"),
	}

	index := NewShapeIndex()
	for _, id := range have {
		// Add each shape 3 times to ensure that the ShapeIndex subdivides.
		index.Add(padCell(id, -shapeIndexCellPadding))
		index.Add(padCell(id, -shapeIndexCellPadding))
		index.Add(padCell(id, -shapeIndexCellPadding))
	}

	sortCellIDs(have)

	got := index.Region().CellUnionBound()
	if !CellUnion(want).Equal(CellUnion(got)) {
		t.Errorf("%v.CellUnionBound() = %v, want %v", index, got, want)
	}
}

func TestShapeIndexRegionEmpty(t *testing.T) {
	r := NewShapeIndex().Region()
	if got := r.CapBound(); !got.IsEmpty() {
		t.Errorf("empty.CapBound() = %v, want empty", got)
	}
	if got := r.RectBound(); !got.IsEmpty() {
		t.Errorf("empty.RectBound() = %v, want empty", got)
	}
	if got := r.CellUnionBound(); len(got) != 0 {
		t.Errorf("empty.CellUnionBound() = %v, want empty", got)
	}
	p := PointFromCoords(1, 0, 0)
	if got := r.ContainsPoint(p); got {
		t.Errorf("empty.ContainsPoint(%v) = %v, want false", p, got)
	}
	face0 := CellFromCellID(CellIDFromFace(0))
	if got := r.ContainsCell(face0); got {
		t.Errorf("empty.ContainsCell(%v) = %v, want false", face0.ID(), got)
	}
	if got := r.IntersectsCell(face0); got {
		t.Errorf("empty.IntersectsCell(%v) = %v, want false", face0.ID(), got)
	}
}

func TestShapeIndexRegionContainsCellMultipleShapes(t *testing.T) {
	id := CellIDFromString("3/0123012301230123012301230123")

	// Add a polygon that is slightly smaller than the cell being tested.
	index := NewShapeIndex()
	index.Add(padCell(id, -shapeIndexCellPadding))
	if got := index.Region().ContainsCell(CellFromCellID(id)); got {
		t.Errorf("ContainsCell(%v) = %v, want false", id, got)
	}

	// Add a second polygon that is slightly larger than the cell being tested.
	// ContainsCell should return true if *any* shape contains the cell.
	index2 := NewShapeIndex()
	index2.Add(padCell(id, -shapeIndexCellPadding))
	index2.Add(padCell(id, shapeIndexCellPadding))
	r := index2.Region()
	if got := r.ContainsCell(CellFromCellID(id)); !got {
		t.Errorf("ContainsCell(%v) = %v, want true", id, got)
	}

	// Verify that all children of the cell are also contained.
	for child := id.ChildBegin(); child != id.ChildEnd(); child = child.Next() {
		if got := r.ContainsCell(CellFromCellID(child)); !got {
			t.Errorf("ContainsCell(%v) = %v, want true", child, got)
		}
	}

	// Subdivided ancestor cell: ContainsCell returns false, IntersectsCell returns true.
	parent := CellFromCellID(id.Parent(id.Level() - 1))
	if got := r.ContainsCell(parent); got {
		t.Errorf("ContainsCell(%v) = %v, want false", parent.ID(), got)
	}
	if got := r.IntersectsCell(parent); !got {
		t.Errorf("IntersectsCell(%v) = %v, want true", parent.ID(), got)
	}
}

func TestShapeIndexRegionContainsCellUnionNotCovered(t *testing.T) {
	id := CellIDFromString("3/0123012301230123012301230123")

	// Union of 4 child shapes covers parent cell, but no single shape contains it:
	// ContainsCell must return false (it checks single-shape containment only).
	index := NewShapeIndex()
	for child := id.ChildBegin(); child != id.ChildEnd(); child = child.Next() {
		index.Add(padCell(child, shapeIndexCellPadding))
	}
	if got := index.Region().ContainsCell(CellFromCellID(id)); got {
		t.Errorf("ContainsCell(%v) = %v, want false", id, got)
	}
}

func TestShapeIndexRegionDescendantCells(t *testing.T) {
	index := NewShapeIndex()
	index.Add(makeLoop("0:0, 0:10, 10:10, 10:0"))
	r := index.Region()

	// Child cell straddling a polygon boundary inside an ancestor index cell exercises
	// the iter.CellID() != target.id path where anyEdgeIntersects returns true.
	edgeCell := CellFromPoint(Interpolate(0.5, parsePoint("0:0"), parsePoint("0:10")))
	if got := r.ContainsCell(edgeCell); got {
		t.Errorf("ContainsCell(%v) = %v, want false", edgeCell.ID(), got)
	}
	if got := r.IntersectsCell(edgeCell); !got {
		t.Errorf("IntersectsCell(%v) = %v, want true", edgeCell.ID(), got)
	}

	// Indexed descendant cell strictly outside the polygon inside an ancestor
	// index cell that contains polygon edges: both ContainsCell and IntersectsCell
	// must return false.
	outsideCell := CellFromPoint(parsePoint("-0.1:5"))
	iter := index.Iterator()
	if got := iter.LocateCellID(outsideCell.ID()); got != Indexed || iter.CellID() == outsideCell.ID() {
		t.Fatalf("LocateCellID(%v) = (%v, %v), want (Indexed, strict ancestor)", outsideCell.ID(), got, iter.CellID())
	}
	if got := r.ContainsCell(outsideCell); got {
		t.Errorf("ContainsCell(%v) = %v, want false", outsideCell.ID(), got)
	}
	if got := r.IntersectsCell(outsideCell); got {
		t.Errorf("IntersectsCell(%v) = %v, want false", outsideCell.ID(), got)
	}
}

func TestShapeIndexRegionIntersectsShrunkenCell(t *testing.T) {
	target := CellIDFromString("3/0123012301230123012301230123")

	// Add a polygon that is slightly smaller than the cell being tested.
	index := NewShapeIndex()
	index.Add(padCell(target, -shapeIndexCellPadding))
	region := index.Region()

	// Check that the index intersects the cell itself, but not any of its neighbors.
	if got := region.IntersectsCell(CellFromCellID(target)); !got {
		t.Errorf("IntersectsCell(%v) = %v, want true", target, got)
	}
	for _, id := range target.AllNeighbors(target.Level()) {
		if got := region.IntersectsCell(CellFromCellID(id)); got {
			t.Errorf("IntersectsCell(%v) = %v, want false", id, got)
		}
	}
}

func TestShapeIndexRegionIntersectsExactCell(t *testing.T) {
	target := CellIDFromString("3/0123012301230123012301230123")

	// Add a polygon that exactly follows a cell boundary.
	index := NewShapeIndex()
	index.Add(padCell(target, 0.0))
	region := index.Region()

	// Check that the index intersects the cell and all of its neighbors.
	ids := append([]CellID{target}, target.AllNeighbors(target.Level())...)
	for _, id := range ids {
		if got := region.IntersectsCell(CellFromCellID(id)); !got {
			t.Errorf("IntersectsCell(%v) = %v, want true", id, got)
		}
	}
}

func TestShapeIndexRegionFullLoop(t *testing.T) {
	index := NewShapeIndex()
	index.Add(FullLoop())
	r := index.Region()

	p := parsePoint("12:34")
	if got := r.ContainsPoint(p); !got {
		t.Errorf("FullLoop.ContainsPoint(%v) = %v, want true", p, got)
	}
	face0 := CellFromCellID(CellIDFromFace(0))
	if got := r.ContainsCell(face0); !got {
		t.Errorf("FullLoop.ContainsCell(%v) = %v, want true", face0.ID(), got)
	}
	if got := r.IntersectsCell(face0); !got {
		t.Errorf("FullLoop.IntersectsCell(%v) = %v, want true", face0.ID(), got)
	}
}

func TestShapeIndexRegionLowerDimensionShapes(t *testing.T) {
	pt := parsePoint("30:30")
	pts := PointVector{pt}
	line := makePolyline("20:20, 20:30")

	index := NewShapeIndex()
	index.Add(&pts)
	index.Add(line)
	r := index.Region()

	// 0D PointVector does not contain points or cells under SemiOpen, but intersects its cell.
	if got := r.ContainsPoint(pt); got {
		t.Errorf("ContainsPoint(%v) = %v, want false", pt, got)
	}
	ptCell := CellFromPoint(pt)
	if got := r.ContainsCell(ptCell); got {
		t.Errorf("ContainsCell(%v) = %v, want false", ptCell.ID(), got)
	}
	if got := r.IntersectsCell(ptCell); !got {
		t.Errorf("IntersectsCell(%v) = %v, want true", ptCell.ID(), got)
	}

	// 1D Polyline does not contain points or cells under SemiOpen, but intersects its cell.
	lineMid := Interpolate(0.5, parsePoint("20:20"), parsePoint("20:30"))
	if got := r.ContainsPoint(lineMid); got {
		t.Errorf("ContainsPoint(%v) = %v, want false", lineMid, got)
	}
	lineCell := CellFromPoint(lineMid)
	if got := r.ContainsCell(lineCell); got {
		t.Errorf("ContainsCell(%v) = %v, want false", lineCell.ID(), got)
	}
	if got := r.IntersectsCell(lineCell); !got {
		t.Errorf("IntersectsCell(%v) = %v, want true", lineCell.ID(), got)
	}
}

func TestShapeIndexRegionContainsPoint(t *testing.T) {
	loop := makeLoop("0:0, 0:10, 10:10, 10:0")
	index := NewShapeIndex()
	index.Add(loop)
	r := index.Region()

	in := parsePoint("5:5")
	if got := r.ContainsPoint(in); !got {
		t.Errorf("ContainsPoint(%v) = %v, want true", in, got)
	}
	out := parsePoint("50:50")
	if got := r.ContainsPoint(out); got {
		t.Errorf("ContainsPoint(%v) = %v, want false", out, got)
	}

	// Query every index cell center directly (p == iter.Center()) on a subdivided
	// loop, covering both pure-interior cells and boundary cells with clipped edges.
	subdividedLoop := RegularLoop(parsePoint("5:5"), kmToAngle(1000), 64)
	subdividedIndex := NewShapeIndex()
	subdividedIndex.Add(subdividedLoop)
	subdividedRegion := subdividedIndex.Region()

	sawEdgeCell := false
	sawInteriorCell := false
	for it := subdividedIndex.Iterator(); !it.Done(); it.Next() {
		if it.IndexCell().shapes[0].numEdges() > 0 {
			sawEdgeCell = true
		} else {
			sawInteriorCell = true
		}
		center := it.Center()
		want := subdividedLoop.ContainsPoint(center)
		if got := subdividedRegion.ContainsPoint(center); got != want {
			t.Errorf("ContainsPoint(%v) = %v, want %v", center, got, want)
		}
	}
	if !sawEdgeCell {
		t.Fatalf("ShapeIndex for %v has 0 cells with clipped edges, want >= 1", subdividedLoop)
	}
	if !sawInteriorCell {
		t.Fatalf("ShapeIndex for %v has 0 pure-interior cells, want >= 1", subdividedLoop)
	}

	// Under VertexModelSemiOpen, exactly one of four quadrants tiling a shared
	// vertex contains that vertex.
	shared := parsePoint("0:0")
	quadrants := []*Loop{
		makeLoop("0:0, 0:5, 5:5, 5:0"),
		makeLoop("0:0, 5:0, 5:-5, 0:-5"),
		makeLoop("0:0, 0:-5, -5:-5, -5:0"),
		makeLoop("0:0, -5:0, -5:5, 0:5"),
	}
	contained := 0
	for i, q := range quadrants {
		qi := NewShapeIndex()
		qi.Add(q)
		got := qi.Region().ContainsPoint(shared)
		if want := q.ContainsPoint(shared); got != want {
			t.Errorf("quadrant[%d].ContainsPoint(%v) = %v, want %v", i, shared, got, want)
		}
		if got {
			contained++
		}
	}
	if contained != 1 {
		t.Errorf("quadrants containing shared vertex %v = %d, want 1", shared, contained)
	}
}

func TestShapeIndexRegionCovering(t *testing.T) {
	loop := makeLoop("0:0, 0:10, 10:10, 10:0")
	line := makePolyline("20:20, 20:30")
	pt := parsePoint("30:30")
	pts := PointVector{pt}

	index := NewShapeIndex()
	index.Add(loop)
	index.Add(line)
	index.Add(&pts)
	r := index.Region()

	rc := &RegionCoverer{MinLevel: 0, MaxLevel: 12, MaxCells: 8}
	covering := rc.Covering(r)
	if len(covering) == 0 {
		t.Fatalf("RegionCoverer.Covering(r) = empty, want non-empty")
	}
	lineMid := Interpolate(0.5, parsePoint("20:20"), parsePoint("20:30"))
	for _, p := range []Point{parsePoint("5:5"), lineMid, pt} {
		if got := covering.ContainsPoint(p); !got {
			t.Errorf("covering.ContainsPoint(%v) = %v, want true", p, got)
		}
	}
}

func TestShapeIndexRegionConcurrentReads(t *testing.T) {
	index := NewShapeIndex()
	index.Add(makeLoop("0:0, 0:10, 10:10, 10:0"))
	index.Add(makeLoop("-20:-20, -20:-10, -10:-10, -10:-20"))
	index.Build()
	region := index.Region()

	pts := []Point{parsePoint("5:5"), parsePoint("-15:-15"), parsePoint("50:50")}
	cells := []Cell{CellFromPoint(pts[0]), CellFromPoint(pts[1]), CellFromPoint(pts[2])}
	want := []bool{true, true, false}

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 200 {
				idx := (id + i) % len(pts)
				p := pts[idx]
				c := cells[idx]
				if got := region.CapBound(); got.IsEmpty() {
					t.Errorf("CapBound() = %v, want non-empty", got)
				}
				if got := region.RectBound(); got.IsEmpty() {
					t.Errorf("RectBound() = %v, want non-empty", got)
				}
				if got := region.CellUnionBound(); len(got) == 0 {
					t.Errorf("CellUnionBound() = %v, want non-empty", got)
				}
				if got := region.ContainsPoint(p); got != want[idx] {
					t.Errorf("ContainsPoint(%v) = %v, want %v", p, got, want[idx])
				}
				if got := region.ContainsCell(c); got != want[idx] {
					t.Errorf("ContainsCell(%v) = %v, want %v", c.ID(), got, want[idx])
				}
				if got := region.IntersectsCell(c); got != want[idx] {
					t.Errorf("IntersectsCell(%v) = %v, want %v", c.ID(), got, want[idx])
				}
			}
		}(g)
	}
	wg.Wait()
}

// TODO(roberts): remaining tests
// Add VisitIntersectingShapes tests
// Benchmarks
