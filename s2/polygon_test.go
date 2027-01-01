// Copyright 2015 Google Inc. All rights reserved.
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
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"reflect"
	"runtime"
	"testing"

	"github.com/golang/geo/s1"
)

const (
	// A set of nested loops around the LatLng point 0:0.
	// Every vertex of nearLoop0 is also a vertex of nearLoop1.
	nearPoint    = "0:0"
	nearLoop0    = "-1:0, 0:1, 1:0, 0:-1;"
	nearLoop1    = "-1:-1, -1:0, -1:1, 0:1, 1:1, 1:0, 1:-1, 0:-1;"
	nearLoop2    = "-1:-2, -2:5, 5:-2;"
	nearLoop3    = "-2:-2, -3:6, 6:-3;"
	nearLoopHemi = "0:-90, -90:0, 0:90, 90:0;"

	// A set of nested loops around the LatLng point 0:180. Every vertex of
	// farLoop0 and farLoop2 belongs to farLoop1, and all the loops except
	// farLoop2 are non-convex.
	farPoint    = "0:180"
	farLoop0    = "0:179, 1:180, 0:-179, 2:-180;"
	farLoop1    = "0:179, -1:179, 1:180, -1:-179, 0:-179, 3:-178, 2:-180, 3:178;"
	farLoop2    = "3:-178, 3:178, -1:179, -1:-179;"
	farLoop3    = "-3:-178, 4:-177, 4:177, -3:178, -2:179;"
	farLoopHemi = "0:-90, 60:90, -60:90;"

	// A set of nested loops around the LatLng point -90:0.
	southLoopPoint = "-89.9999:0.001"
	southLoop0a    = "-90:0, -89.99:0.01, -89.99:0;"
	southLoop0b    = "-90:0, -89.99:0.03, -89.99:0.02;"
	southLoop0c    = "-90:0, -89.99:0.05, -89.99:0.04;"
	southLoop1     = "-90:0, -89.9:0.1, -89.9:-0.1;"
	southLoop2     = "-90:0, -89.8:0.2, -89.8:-0.2;"
	southLoopHemi  = "0:-180, 0:60, 0:-60;"

	// Two different loops that surround all the near and far loops except
	// for the hemispheres.
	nearFarLoop1 = "-1:-9, -9:-9, -9:9, 9:9, 9:-9, 1:-9, " +
		"1:-175, 9:-175, 9:175, -9:175, -9:-175, -1:-175;"
	nearFarLoop2 = "-2:15, -2:170, -8:-175, 8:-175, " +
		"2:170, 2:15, 8:-4, -8:-4;"

	// Loop that results from intersection of other loops.
	farHemiSouthHemiLoop = "0:-180, 0:90, -60:90, 0:-90;"

	// Rectangles that form a cross, with only shared vertices, no crossing
	// edges. Optional holes outside the intersecting region.
	loopCross1          = "-2:1, -1:1, 1:1, 2:1, 2:-1, 1:-1, -1:-1, -2:-1;"
	loopCross1SideHole  = "-1.5:0.5, -1.2:0.5, -1.2:-0.5, -1.5:-0.5;"
	loopCrossCenterHole = "-0.5:0.5, 0.5:0.5, 0.5:-0.5, -0.5:-0.5;"
	loopCross2SideHole  = "0.5:-1.5, 0.5:-1.2, -0.5:-1.2, -0.5:-1.5;"
	loopCross2          = "1:-2, 1:-1, 1:1, 1:2, -1:2, -1:1, -1:-1, -1:-2;"

	// Two rectangles that intersect, but no edges cross and there's always
	// local containment (rather than crossing) at each shared vertex.
	// In this ugly ASCII art, 1 is A+B, 2 is B+C:
	//   +---+---+---+
	//   | A | B | C |
	//   +---+---+---+
	loopOverlap1          = "0:1, 1:1, 2:1, 2:0, 1:0, 0:0;"
	loopOverlap1SideHole  = "0.2:0.8, 0.8:0.8, 0.8:0.2, 0.2:0.2;"
	loopOverlapCenterHole = "1.2:0.8, 1.8:0.8, 1.8:0.2, 1.2:0.2;"
	loopOverlap2SideHole  = "2.2:0.8, 2.8:0.8, 2.8:0.2, 2.2:0.2;"
	loopOverlap2          = "1:1, 2:1, 3:1, 3:0, 2:0, 1:0;"

	// By symmetry, the intersection of the two polygons has almost half the area
	// of either polygon.
	//   +---+
	//   | 3 |
	//   +---+---+
	//   |3+4| 4 |
	//   +---+---+
	loopOverlap3 = "-10:10, 0:10, 0:-10, -10:-10, -10:0"
	loopOverlap4 = "-10:0, 10:0, 10:-10, -10:-10"
)

var (
	// Some standard polygons to use in the tests.
	emptyPolygon = &Polygon{}
	fullPolygon  = FullPolygon()

	near0Polygon     = makePolygon(nearLoop0, true)
	near01Polygon    = makePolygon(nearLoop0+nearLoop1, true)
	near30Polygon    = makePolygon(nearLoop3+nearLoop0, true)
	near23Polygon    = makePolygon(nearLoop2+nearLoop3, true)
	near0231Polygon  = makePolygon(nearLoop0+nearLoop2+nearLoop3+nearLoop1, true)
	near023H1Polygon = makePolygon(nearLoop0+nearLoop2+nearLoop3+nearLoopHemi+nearLoop1, true)

	far01Polygon    = makePolygon(farLoop0+farLoop1, true)
	far21Polygon    = makePolygon(farLoop2+farLoop1, true)
	far231Polygon   = makePolygon(farLoop2+farLoop3+farLoop1, true)
	far2H0Polygon   = makePolygon(farLoop2+farLoopHemi+farLoop0, true)
	far2H013Polygon = makePolygon(farLoop2+farLoopHemi+farLoop0+farLoop1+farLoop3, true)

	south0abPolygon     = makePolygon(southLoop0a+southLoop0b, true)
	south2Polygon       = makePolygon(southLoop2, true)
	south20b1Polygon    = makePolygon(southLoop2+southLoop0b+southLoop1, true)
	south2H1Polygon     = makePolygon(southLoop2+southLoopHemi+southLoop1, true)
	south20bH0acPolygon = makePolygon(southLoop2+southLoop0b+southLoopHemi+
		southLoop0a+southLoop0c, true)

	nf1N10F2S10abcPolygon = makePolygon(southLoop0c+farLoop2+nearLoop1+
		nearFarLoop1+nearLoop0+southLoop1+southLoop0b+southLoop0a, true)

	nf2N2F210S210abPolygon = makePolygon(farLoop2+southLoop0a+farLoop1+
		southLoop1+farLoop0+southLoop0b+nearFarLoop2+southLoop2+nearLoop2, true)

	f32n0Polygon  = makePolygon(farLoop2+nearLoop0+farLoop3, true)
	n32s0bPolygon = makePolygon(nearLoop3+southLoop0b+nearLoop2, true)

	cross1Polygon           = makePolygon(loopCross1, true)
	cross1SideHolePolygon   = makePolygon(loopCross1+loopCross1SideHole, true)
	cross1CenterHolePolygon = makePolygon(loopCross1+loopCrossCenterHole, true)
	cross2Polygon           = makePolygon(loopCross2, true)
	cross2SideHolePolygon   = makePolygon(loopCross2+loopCross2SideHole, true)
	cross2CenterHolePolygon = makePolygon(loopCross2+loopCrossCenterHole, true)

	overlap1Polygon           = makePolygon(loopOverlap1, true)
	overlap1SideHolePolygon   = makePolygon(loopOverlap1+loopOverlap1SideHole, true)
	overlap1CenterHolePolygon = makePolygon(loopOverlap1+loopOverlapCenterHole, true)
	overlap2Polygon           = makePolygon(loopOverlap2, true)
	overlap2SideHolePolygon   = makePolygon(loopOverlap2+loopOverlap2SideHole, true)
	overlap2CenterHolePolygon = makePolygon(loopOverlap2+loopOverlapCenterHole, true)

	overlap3Polygon = makePolygon(loopOverlap3, true)
	overlap4Polygon = makePolygon(loopOverlap4, true)

	farHemiPolygon      = makePolygon(farLoopHemi, true)
	southHemiPolygon    = makePolygon(southLoopHemi, true)
	farSouthHemiPolygon = makePolygon(farHemiSouthHemiLoop, true)
)

func TestPolygonInitSingleLoop(t *testing.T) {
	if !PolygonFromLoops([]*Loop{EmptyLoop()}).IsEmpty() {
		t.Errorf("polygon from Empty Loop should make an EmptyPolygon")
	}
	if !PolygonFromLoops([]*Loop{FullLoop()}).IsFull() {
		t.Errorf("polygon from Full Loop should make a FullPolygon")
	}
	p := PolygonFromLoops([]*Loop{makeLoop("0:0, 0:10, 10:0")})
	if got, want := p.numVertices, 3; got != want {
		t.Errorf("%v.numVertices = %v, want %v", p, got, want)
	}
}

func TestPolygonEmpty(t *testing.T) {
	shape := emptyPolygon

	if got, want := shape.NumEdges(), 0; got != want {
		t.Errorf("shape.NumEdges() = %v, want %v", got, want)
	}
	if got, want := shape.NumChains(), 0; got != want {
		t.Errorf("shape.NumChains() = %v, want %v", got, want)
	}
	if got, want := shape.Dimension(), 2; got != want {
		t.Errorf("shape.Dimension() = %v, want %v", got, want)
	}
	if !shape.IsEmpty() {
		t.Errorf("shape.IsEmpty() = false, want true")
	}
	if shape.IsFull() {
		t.Errorf("shape.IsFull() = true, want false")
	}
	if shape.ReferencePoint().Contained {
		t.Errorf("shape.ReferencePoint().Contained = true, want false")
	}
}

func TestPolygonFull(t *testing.T) {
	shape := fullPolygon

	if got, want := shape.NumEdges(), 0; got != want {
		t.Errorf("shape.NumEdges() = %v, want %v", got, want)
	}
	if got, want := shape.NumChains(), 1; got != want {
		t.Errorf("shape.NumChains() = %v, want %v", got, want)
	}
	if got, want := shape.Chain(0).Start, 0; got != want {
		t.Errorf("fullPolygon.Chain(0).Start = %d, want %d", got, want)
	}
	if got, want := shape.Chain(0).Length, 0; got != want {
		t.Errorf("fullPolygon.Chain(0).Length = %d, want %d", got, want)
	}
	if got, want := shape.Dimension(), 2; got != want {
		t.Errorf("shape.Dimension() = %v, want %v", got, want)
	}
	if shape.IsEmpty() {
		t.Errorf("shape.IsEmpty() = true, want false")
	}
	if !shape.IsFull() {
		t.Errorf("shape.IsFull() = false, want true")
	}
	if !shape.ReferencePoint().Contained {
		t.Errorf("shape.ReferencePoint().Contained = false, want true")
	}
}

func TestPolygonFullRegion(t *testing.T) {
	inverted := PolygonFromLoops(nil)
	inverted.Invert()

	full := FullPolygon()
	var compressed, lossless bytes.Buffer
	if err := full.Encode(&compressed); err != nil {
		t.Fatalf("FullPolygon().Encode() = %v, want nil", err)
	}
	el := &encoder{w: &lossless}
	full.encodeLossless(el)
	if el.err != nil {
		t.Fatalf("FullPolygon().encodeLossless() = %v, want nil", el.err)
	}
	var fromCompressed, fromLossless Polygon
	if err := fromCompressed.Decode(&compressed); err != nil {
		t.Fatalf("Polygon.Decode() of compressed full polygon = %v, want nil", err)
	}
	if err := fromLossless.Decode(&lossless); err != nil {
		t.Fatalf("Polygon.Decode() of lossless full polygon = %v, want nil", err)
	}

	tests := []struct {
		name string
		p    *Polygon
	}{
		{"FullPolygon", full},
		{"PolygonFromLoops", PolygonFromLoops([]*Loop{FullLoop()})},
		{"Invert", inverted},
		{"DecodeCompressed", &fromCompressed},
		{"DecodeLossless", &fromLossless},
	}
	var allFaces CellUnion
	for face := range 6 {
		allFaces = append(allFaces, CellIDFromFace(face))
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got, want := test.p.NumEdges(), 0; got != want {
				t.Errorf("NumEdges() = %d, want %d", got, want)
			}
			for _, id := range allFaces {
				for _, cell := range []Cell{CellFromCellID(id), CellFromCellID(id.ChildBeginAtLevel(MaxLevel))} {
					if !test.p.ContainsPoint(cell.Center()) {
						t.Errorf("ContainsPoint(center of %v) = false, want true", cell.ID())
					}
					if !test.p.ContainsCell(cell) {
						t.Errorf("ContainsCell(%v) = false, want true", cell.ID())
					}
					if !test.p.IntersectsCell(cell) {
						t.Errorf("IntersectsCell(%v) = false, want true", cell.ID())
					}
				}
			}
			if err := test.p.Validate(); err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
			if got := NewRegionCoverer().Covering(test.p); !got.Equal(allFaces) {
				t.Errorf("NewRegionCoverer().Covering() = %v, want %v", got, allFaces)
			}
			if got := NewRegionCoverer().InteriorCovering(test.p); !got.Equal(allFaces) {
				t.Errorf("NewRegionCoverer().InteriorCovering() = %v, want %v", got, allFaces)
			}
		})
	}
}

func TestPolygonInitLoopPropertiesGetsRightBounds(t *testing.T) {
	// Before the change to initLoopProperties to start the bounds as an
	// EmptyRect instead of it default to the zero rect, the bounds
	// computations failed. Lo was set to min (0, 12.55) and Hi was set to
	// max (0, -70.02).  So this poly would have a bounds of
	//   Lo: [0, -70.05],     Hi: [12.58, 0]]      instead of:
	//   Lo: [12.55, -70.05], Hi: [12.58, -70.02]]

	p := PolygonFromLoops([]*Loop{
		makeLoop("12.55:-70.05, 12.55:-70.02, 12.58:-70.02, 12.58:-70.05"),
		makeLoop("12.56:-70.04, 12.56:-70.03, 12.58:-70.03, 12.58:-70.04"),
	})
	want := rectFromDegrees(12.55, -70.05, 12.58, -70.02)
	if got := p.RectBound(); !rectsApproxEqual(got, want, 1e-6, 1e-6) {
		t.Errorf("%v.RectBound() = %v, want %v", p, got, want)
	}
}

func TestPolygonShape(t *testing.T) {
	const numLoops = 100
	const numVerticesPerLoop = 6
	concentric := concentricLoopsPolygon(PointFromCoords(1, 0, 0), numLoops, numVerticesPerLoop)

	tests := []struct {
		p *Polygon
	}{
		{near0Polygon},    // one loop polygon
		{near0231Polygon}, // several loops polygon
		{concentric},      // many loops polygon
	}

	for _, test := range tests {
		shape := Shape(test.p)

		if got, want := shape.NumEdges(), test.p.numVertices; got != want {
			t.Errorf("the number of vertices in a polygon should equal the number of edges. got %v, want %v", got, want)
		}
		if got, want := shape.NumChains(), test.p.NumLoops(); got != want {
			t.Errorf("the number of loops in a polygon should equal the number of chains. got %v, want %v", got, want)
		}

		edgeID := 0
		for i, l := range test.p.loops {
			if edgeID != shape.Chain(i).Start {
				t.Errorf("the edge id of the start of loop(%d) should equal the sum of vertices so far in the polygon. got %d, want %d", i, shape.Chain(i).Start, edgeID)
			}
			if len(l.vertices) != shape.Chain(i).Length {
				t.Errorf("the length of Chain(%d) should equal the length of loop(%d), got %v, want %v", i, i, shape.Chain(i).Length, len(l.vertices))
			}
			for j := 0; j < len(l.Vertices()); j++ {
				edge := shape.Edge(edgeID)
				if l.OrientedVertex(j) != edge.V0 {
					t.Errorf("l.Vertex(%d) = %v, want %v", j, l.Vertex(j), edge.V0)
				}
				if l.OrientedVertex(j+1) != edge.V1 {
					t.Errorf("l.Vertex(%d) = %v, want %v", j+1, l.Vertex(j+1), edge.V1)
				}
				edgeID++
			}
		}
		if got, want := shape.Dimension(), 2; got != want {
			t.Errorf("shape.Dimension() = %v, want %v", got, want)
		}
		if shape.IsEmpty() {
			t.Errorf("shape.IsEmpty() = true, want false")
		}
		if shape.IsFull() {
			t.Errorf("shape.IsFull() = true, want false")
		}

		if got, want := test.p.ContainsPoint(OriginPoint()), shape.ReferencePoint().Contained; got != want {
			t.Errorf("p.ContainsPoint(OriginPoint()) != shape.ReferencePoint().Contained")
		}
	}
}

// reverseLoopVertices reverses the order of all vertices in the given loop.
func reverseLoopVertices(l *Loop) {
	for i := 0; i < len(l.vertices)/2; i++ {
		l.vertices[i], l.vertices[len(l.vertices)-i-1] = l.vertices[len(l.vertices)-i-1], l.vertices[i]
	}
}

// shuffleLoops randomizes the slice of loops using Fisher-Yates shuffling.
func shuffleLoops(loops []*Loop) {
	n := len(loops)
	for i := range n {
		// choose index uniformly in [i, n-1]
		r := i + rand.Intn(n-i)
		loops[r], loops[i] = loops[i], loops[r]
	}
}

// modifyPolygonFunc declares a function that can tweak a Polygon for testing.
type modifyPolygonFunc func(p *Polygon)

// polygonSetInvalidLoopNesting flips a random loops orientation within the polygon.
func polygonSetInvalidLoopNesting(p *Polygon) {
	if len(p.loops) > 0 {
		i := randomUniformInt(len(p.loops))
		p.loops[i].Invert()
	}
}

// polygonSetInvalidLoopDepth randomly changes a loops depth value in the given polygon
func polygonSetInvalidLoopDepth(p *Polygon) {
	i := randomUniformInt(len(p.loops))
	if i == 0 || oneIn(3) {
		p.loops[i].depth = -1
	} else {
		p.loops[i].depth = p.loops[i-1].depth + 2
	}
}

// generatePolygonConcentricTestLoops creates the given number of nested regular
// loops around a common center point. All loops will have the same number of
// vertices (at least minVertices). Furthermore, the vertices at the same index
// position are collinear with the common center point of all the loops. The
// loop radii decrease exponentially in order to prevent accidental loop crossings
// when one of the loops is modified.
func generatePolygonConcentricTestLoops(numLoops, minVertices int) []*Loop {
	var loops []*Loop
	center := randomPoint()
	numVertices := minVertices + randomUniformInt(10)
	for i := range numLoops {
		radius := s1.Angle(80*math.Pow(0.1, float64(i))) * s1.Degree
		loops = append(loops, RegularLoop(center, radius, numVertices))
	}
	return loops
}

func checkPolygonInvalid(t *testing.T, label string, loops []*Loop, initOriented bool, f modifyPolygonFunc) {
	shuffleLoops(loops)
	var polygon *Polygon
	if initOriented {
		polygon = PolygonFromOrientedLoops(loops)
	} else {
		polygon = PolygonFromLoops(loops)
	}

	if f != nil {
		f(polygon)
	}

	if err := polygon.Validate(); err == nil {
		t.Errorf("%s: %v.Validate() = %v, want non-nil", label, polygon, err)
	}
}

func TestPolygonUninitializedIsValid(t *testing.T) {
	p := &Polygon{}
	if err := p.Validate(); err != nil {
		t.Errorf("an uninitialized polygon failed validation: %v", err)
	}
}

func TestPolygonIsValidLoopNestingInvalid(t *testing.T) {
	const iters = 1000

	for range iters {
		loops := generatePolygonConcentricTestLoops(2+randomUniformInt(4), 3)
		// Randomly invert all the loops in order to generate cases where the
		// outer loop encompasses almost the entire sphere. This tests different
		// code paths because bounding box checks are not as useful.
		if oneIn(2) {
			for _, loop := range loops {
				reverseLoopVertices(loop)
			}
		}
		checkPolygonInvalid(t, "invalid nesting", loops, false, polygonSetInvalidLoopNesting)
	}
}

// TODO(roberts): Implement remaining validity tests.
// IsValidTests
//   TestUnitLength
//   TestVertexCount
//   TestDuplicateVertex
//   TestSelfIntersection
//   TestEmptyLoop
//   TestFullLoop
//   TestLoopsCrossing
//   TestDuplicateEdge
//   TestInconsistentOrientations
//   TestLoopDepthNegative
//   TestLoopNestingInvalid
//   TestFuzzTest

func TestPolygonParent(t *testing.T) {
	p1 := PolygonFromLoops([]*Loop{{}})
	// Nested hierarchy:
	//   0: outer1 (depth 0)
	//   1:   hole1 (depth 1)
	//   2:     island (depth 2)
	//   3:   hole2 (depth 1)
	//   4: outer2 (depth 0)
	//   5:   hole3 (depth 1)
	nested := makePolygon(
		"0:0, 0:20, 20:20, 20:0; "+
			"2:2, 2:8, 8:8, 8:2; "+
			"4:4, 4:6, 6:6, 6:4; "+
			"12:2, 12:8, 18:8, 18:2; "+
			"0:30, 0:40, 10:40, 10:30; "+
			"2:32, 2:38, 8:38, 8:32;",
		true,
	)
	if err := nested.Validate(); err != nil {
		t.Fatalf("nested polygon is invalid: %v", err)
	}
	if got, want := nested.NumLoops(), 6; got != want {
		t.Fatalf("nested.NumLoops() = %d, want %d", got, want)
	}
	tests := []struct {
		p    *Polygon
		have int
		want int
		ok   bool
	}{
		{fullPolygon, 0, -1, false},
		{p1, 0, -1, false},
		{nested, 0, -1, false},
		{nested, 1, 0, true},
		{nested, 2, 1, true},
		{nested, 3, 0, true},
		{nested, 4, -1, false},
		{nested, 5, 4, true},
	}

	for _, test := range tests {
		if got, ok := test.p.Parent(test.have); ok != test.ok || got != test.want {
			t.Errorf("%v.Parent(%d) = %d,%v, want %d,%v", test.p, test.have, got, ok, test.want, test.ok)
		}
	}
}

func TestPolygonLastDescendant(t *testing.T) {
	p1 := PolygonFromLoops([]*Loop{{}})

	tests := []struct {
		p    *Polygon
		have int
		want int
	}{
		{fullPolygon, 0, 0},
		{fullPolygon, -1, 0},

		{p1, 0, 0},
		{p1, -1, 0},

		// TODO: When multiple loops are supported, add more test cases.
	}

	for _, test := range tests {
		if got := test.p.LastDescendant(test.have); got != test.want {
			t.Errorf("%v.LastDescendant(%d) = %d, want %d", test.p, test.have, got, test.want)
		}
	}
}

func TestPolygonContainsPoint(t *testing.T) {
	tests := []struct {
		polygon string
		point   string
	}{
		{nearLoop0, nearPoint},
		{nearLoop1, nearPoint},
		{nearLoop2, nearPoint},
		{nearLoop3, nearPoint},
		{nearLoopHemi, nearPoint},
		{southLoop0a, southLoopPoint},
		{southLoop1, southLoopPoint},
		{southLoop2, southLoopPoint},
		{southLoopHemi, southLoopPoint},
	}

	for _, test := range tests {
		poly := makePolygon(test.polygon, true)
		pt := parsePoint(test.point)
		if !poly.ContainsPoint(pt) {
			t.Errorf("%v.ContainsPoint(%v) = false, want true", test.polygon, test.point)
		}
	}
}

// Given a pair of polygons where A contains B, check that various identities
// involving union, intersection, and difference operations hold true.
func testPolygonOneNestedPair(t *testing.T, a, b *Polygon) {
	if !a.Contains(b) {
		t.Errorf("%v.Contains(%v) = false, want true", a, b)
	}
	if got, want := a.Intersects(b), !b.IsEmpty(); got != want {
		t.Errorf("%v.Intersects(%v) = %v, want %v", a, b, got, want)
	}
	if got, want := b.Intersects(a), !b.IsEmpty(); got != want {
		t.Errorf("%v.Intersects(%v) = %v, want %v", b, a, got, want)
	}

	// TODO(roberts): Add the remaining checks related to construction
	// via union, intersection, and difference.
}

// Given a pair of disjoint polygons A and B, check that various identities
// involving union, intersection, and difference operations hold true.
func testPolygonOneDisjointPair(t *testing.T, a, b *Polygon) {
	if a.Intersects(b) {
		t.Errorf("%v.Intersects(%v) = true, want false", a, b)
	}
	if b.Intersects(a) {
		t.Errorf("%v.Intersects(%v) = true, want false", b, a)
	}
	if got, want := a.Contains(b), b.IsEmpty(); got != want {
		t.Errorf("%v.Contains(%v) = %v, want %v", b, a, got, want)
	}

	if got, want := b.Contains(a), a.IsEmpty(); got != want {
		t.Errorf("%v.Contains(%v) = %v, want %v", b, a, got, want)
	}

	// TODO(roberts): Add the remaining checks related to construction
	// via builder, union, intersection, and difference.
}

// Given polygons A and B whose union covers the sphere, check that various
// identities involving union, intersection, and difference hold true.
func testPolygonOneCoveringPair(t *testing.T, a, b *Polygon) {
	if got, want := a.Contains(b), a.IsFull(); got != want {
		t.Errorf("%v.Contains(%v) = %v, want %v", a, b, got, want)
	}
	if got, want := b.Contains(a), b.IsFull(); got != want {
		t.Errorf("%v.Contains(%v) = %v, want %v", a, b, got, want)
	}
	// TODO(roberts): Add the remaining checks related to construction via union

}

// Given polygons A and B such that both A and its complement intersect both B
// and its complement, check that various identities involving union,
// intersection, and difference hold true.
func testPolygonOneOverlappingPair(t *testing.T, a, b *Polygon) {
	if a.Contains(b) {
		t.Errorf("%v.Contains(%v) = true, want false", a, b)
	}
	if b.Contains(a) {
		t.Errorf("%v.Contains(%v) = true, want false", b, a)
	}
	if !a.Intersects(b) {
		t.Errorf("%v.Intersects(%v) = false, want true", a, b)
	}

	// TODO(roberts): Add the remaining checks related to construction
	// via builder, union, intersection, and difference.
}

// Given a pair of polygons where A contains B, test various identities
// involving A, B, and their complements.
func testPolygonNestedPair(t *testing.T, a, b *Polygon) {
	// TODO(roberts): Uncomment once complement is completed
	// a1 := InitToComplement(a)
	// b1 := InitToComplement(b)

	testPolygonOneNestedPair(t, a, b)
	// testPolygonOneNestedPair(t, b1, a1)
	// testPolygonOneDisjointPair(t, a1, b)
	// testPolygonOneCoveringPair(t, a, b1)
}

// Given a pair of disjoint polygons A and B, test various identities
// involving A, B, and their complements.
func testPolygonDisjointPair(t *testing.T, a, b *Polygon) {
	// TODO(roberts): Uncomment once complement is completed
	// a1 := InitToComplement(a)
	// b1 := InitToComplement(b)

	testPolygonOneDisjointPair(t, a, b)
	// testPolygonOneCoveringPair(t, a1, b1)
	// testPolygonOneNestedPair(t, a1, b)
	// testPolygonOneNestedPair(t, b1, a)
}

// Given polygons A and B such that both A and its complement intersect both B
// and its complement, test various identities involving these four polygons.
func testPolygonOverlappingPair(t *testing.T, a, b *Polygon) {
	// TODO(roberts): Uncomment once complement is completed
	// a1 := InitToComplement(a);
	// b1 := InitToComplement(b);

	testPolygonOneOverlappingPair(t, a, b)
	// testPolygonOneOverlappingPair(t, a1, b1);
	// testPolygonOneOverlappingPair(t, a1, b);
	// testPolygonOneOverlappingPair(t, a, b1);
}

// Test identities that should hold for any pair of polygons A, B and their
// complements.
func testPolygonComplements(t *testing.T, a, b *Polygon) {
	// TODO(roberts): Uncomment once complement is completed
	// a1 := InitToComplement(a);
	// b1 := InitToComplement(b);

	// testOneComplementPair(t, a, a1, b, b1)
	// testOneComplementPair(t, a1, a, b, b1)
	// testOneComplementPair(t, a, a1, b1, b)
	// testOneComplementPair(t, a1, a, b1, b)

	// TODO(roberts): Add the checks related to construction via union, etc.
}

func testPolygonDestructiveUnion(t *testing.T, a, b *Polygon) {
	// TODO(roberts): Add the checks related to construction via union, etc.
}

func TestPolygonRelations(t *testing.T) {
	tests := []struct {
		a, b       *Polygon
		contains   bool // A contains B
		contained  bool // B contains A
		intersects bool // A and B intersect
	}{
		{
			a:          near01Polygon,
			b:          emptyPolygon,
			contains:   true,
			contained:  false,
			intersects: false,
		},
		{
			a:          near01Polygon,
			b:          near01Polygon,
			contains:   true,
			contained:  true,
			intersects: true,
		},
		{
			a:          fullPolygon,
			b:          near01Polygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          near01Polygon,
			b:          near30Polygon,
			contains:   false,
			contained:  true,
			intersects: true,
		},
		{
			a:          near01Polygon,
			b:          near23Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          near01Polygon,
			b:          near0231Polygon,
			contains:   false,
			contained:  true,
			intersects: true,
		},
		{
			a:          near01Polygon,
			b:          near023H1Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          near30Polygon,
			b:          near23Polygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          near30Polygon,
			b:          near0231Polygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          near30Polygon,
			b:          near023H1Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          near23Polygon,
			b:          near0231Polygon,
			contains:   false,
			contained:  true,
			intersects: true,
		},
		{
			a:          near23Polygon,
			b:          near023H1Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          near0231Polygon,
			b:          near023H1Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},

		{
			a:          far01Polygon,
			b:          far21Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          far01Polygon,
			b:          far231Polygon,
			contains:   false,
			contained:  true,
			intersects: true,
		},
		{
			a:          far01Polygon,
			b:          far2H0Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          far01Polygon,
			b:          far2H013Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          far21Polygon,
			b:          far231Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          far21Polygon,
			b:          far2H0Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          far21Polygon,
			b:          far2H013Polygon,
			contains:   false,
			contained:  true,
			intersects: true,
		},
		{
			a:          far231Polygon,
			b:          far2H0Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          far231Polygon,
			b:          far2H013Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          far2H0Polygon,
			b:          far2H013Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},

		{
			a:          south0abPolygon,
			b:          south2Polygon,
			contains:   false,
			contained:  true,
			intersects: true,
		},
		{
			a:          south0abPolygon,
			b:          south20b1Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          south0abPolygon,
			b:          south2H1Polygon,
			contains:   false,
			contained:  true,
			intersects: true,
		},
		{
			a:          south0abPolygon,
			b:          south20bH0acPolygon,
			contains:   false,
			contained:  true,
			intersects: true,
		},
		{
			a:          south2Polygon,
			b:          south20b1Polygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          south2Polygon,
			b:          south2H1Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          south2Polygon,
			b:          south20bH0acPolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          south20b1Polygon,
			b:          south2H1Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          south20b1Polygon,
			b:          south20bH0acPolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          south2H1Polygon,
			b:          south20bH0acPolygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},

		{
			a:          nf1N10F2S10abcPolygon,
			b:          nf2N2F210S210abPolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          nf1N10F2S10abcPolygon,
			b:          near23Polygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          nf1N10F2S10abcPolygon,
			b:          far21Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          nf1N10F2S10abcPolygon,
			b:          south0abPolygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          nf1N10F2S10abcPolygon,
			b:          f32n0Polygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},

		{
			a:          nf2N2F210S210abPolygon,
			b:          near01Polygon,
			contains:   false,
			contained:  false,
			intersects: false,
		},
		{
			a:          nf2N2F210S210abPolygon,
			b:          far01Polygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          nf2N2F210S210abPolygon,
			b:          south20b1Polygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          nf2N2F210S210abPolygon,
			b:          south0abPolygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          nf2N2F210S210abPolygon,
			b:          n32s0bPolygon,
			contains:   true,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1Polygon,
			b:          cross2Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1SideHolePolygon,
			b:          cross2Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1CenterHolePolygon,
			b:          cross2Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1Polygon,
			b:          cross2SideHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1Polygon,
			b:          cross2CenterHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1SideHolePolygon,
			b:          cross2SideHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1CenterHolePolygon,
			b:          cross2SideHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1SideHolePolygon,
			b:          cross2CenterHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          cross1CenterHolePolygon,
			b:          cross2CenterHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		// These cases, when either polygon has a hole, test a different code path
		// from the other cases.
		{
			a:          overlap1Polygon,
			b:          overlap2Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          overlap1SideHolePolygon,
			b:          overlap2Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          overlap1CenterHolePolygon,
			b:          overlap2Polygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          overlap1Polygon,
			b:          overlap2SideHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          overlap1Polygon,
			b:          overlap2CenterHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          overlap1SideHolePolygon,
			b:          overlap2SideHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          overlap1CenterHolePolygon,
			b:          overlap2SideHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          overlap1SideHolePolygon,
			b:          overlap2CenterHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
		{
			a:          overlap1CenterHolePolygon,
			b:          overlap2CenterHolePolygon,
			contains:   false,
			contained:  false,
			intersects: true,
		},
	}

	for i, test := range tests {
		if got := test.a.Contains(test.b); got != test.contains {
			t.Errorf("%d. %v.Contains(%v) = %v, want %v", i, test.a, test.b, got, test.contains)
		}

		if got := test.b.Contains(test.a); got != test.contained {
			t.Errorf("%d. %v.Contains(%v) = %v, want %v", i, test.b, test.a, got, test.contained)
		}

		if got := test.a.Intersects(test.b); got != test.intersects {
			t.Errorf("%v.Intersects(%v) = %v, want %v", test.a, test.b, got, test.intersects)
		}

		if test.contains {
			testPolygonNestedPair(t, test.a, test.b)
		}
		if test.contained {
			testPolygonNestedPair(t, test.b, test.a)
		}
		if !test.intersects {
			testPolygonDisjointPair(t, test.a, test.b)
		}
		if test.intersects && (!test.contains && !test.contained) {
			testPolygonOverlappingPair(t, test.a, test.b)
		}
		testPolygonDestructiveUnion(t, test.a, test.b)
		testPolygonComplements(t, test.a, test.b)
	}

	testPolygonNestedPair(t, emptyPolygon, emptyPolygon)
	testPolygonNestedPair(t, fullPolygon, emptyPolygon)
	testPolygonNestedPair(t, fullPolygon, fullPolygon)
}

func TestPolygonArea(t *testing.T) {
	tests := []struct {
		have *Polygon
		want float64
	}{
		{have: emptyPolygon, want: 0},
		{have: fullPolygon, want: 4 * math.Pi},
		{have: southHemiPolygon, want: 2 * math.Pi},
		{have: farSouthHemiPolygon, want: math.Pi},
		{
			// compare the polygon of two shells to the sum of its loops.
			have: makePolygon(loopCross1SideHole+loopCrossCenterHole, true),
			// the strings for the loops contain ';' so copy and paste without it
			want: makeLoop("-1.5:0.5, -1.2:0.5, -1.2:-0.5, -1.5:-0.5").Area() +
				makeLoop("-0.5:0.5, 0.5:0.5, 0.5:-0.5, -0.5:-0.5").Area(),
		},
		{
			// test that polygon with a shell and a hole matches its loop parts.
			have: makePolygon(loopCross1+loopCrossCenterHole, true),
			// the strings for the loops contain ';' so copy and paste without it
			want: makeLoop("-2:1, -1:1, 1:1, 2:1, 2:-1, 1:-1, -1:-1, -2:-1").Area() -
				makeLoop("-0.5:0.5, 0.5:0.5, 0.5:-0.5, -0.5:-0.5").Area(),
		},
	}

	for _, test := range tests {
		if got := test.have.Area(); !float64Eq(got, test.want) {
			t.Errorf("%v.Area() = %v, want %v", test.have, got, test.want)
		}
	}
}

func TestPolygonCentroid(t *testing.T) {
	tests := []struct {
		have *Polygon
		want Point
	}{
		{have: emptyPolygon, want: Point{}},
		{have: fullPolygon, want: Point{}},
		{
			// compare the polygon of two shells to the sum of its loops.
			have: makePolygon(loopCross1SideHole+loopCrossCenterHole, true),
			// the strings for the loops contain ';' so copy and paste without it
			want: Point{
				makeLoop("-1.5:0.5, -1.2:0.5, -1.2:-0.5, -1.5:-0.5").Centroid().Add(
					makeLoop("-0.5:0.5, 0.5:0.5, 0.5:-0.5, -0.5:-0.5").Centroid().Vector)},
		},
		{
			// test that polygon with a shell and a hole matches its loop parts.
			have: makePolygon(loopCross1+loopCrossCenterHole, true),
			// the strings for the loops contain ';' so copy and paste without it
			want: Point{
				makeLoop("-2:1, -1:1, 1:1, 2:1, 2:-1, 1:-1, -1:-1, -2:-1").Centroid().Sub(
					makeLoop("-0.5:0.5, 0.5:0.5, 0.5:-0.5, -0.5:-0.5").Centroid().Vector)},
		},
	}

	for _, test := range tests {
		if got := test.have.Centroid(); got.Cmp(test.want.Vector) != 0 {
			t.Errorf("%v.Centroid() = %v, want %v", test.have, got, test.want)
		}
	}
}

func TestPolygonInvert(t *testing.T) {
	origin := PointFromLatLng(LatLngFromDegrees(0, 0))
	pt := PointFromLatLng(LatLngFromDegrees(30, 30))
	p := PolygonFromLoops([]*Loop{
		RegularLoop(origin, 1000/earthRadiusKm, 100),
	})

	if p.ContainsPoint(pt) {
		t.Errorf("polygon contains point outside itself")
	}

	p.Invert()
	if !p.ContainsPoint(pt) {
		t.Errorf("inverted polygon does not contain point that is inside itself")
	}
}

// TODO(roberts): Remaining Tests
// TestInit
// TestMultipleInit
// TestInitSingleLoop
// TestCellConstructorAndContains
// TestOverlapFractions
// TestOriginNearPole
// TestTestApproxContainsAndDisjoint
// TestOneLoopPolygonShape
// TestSeveralLoopPolygonShape
// TestManyLoopPolygonShape
// TestPointInBigLoop
// TestOperations
// TestIntersectionSnapFunction
// TestIntersectionPreservesLoopOrder
// TestLoopPointers
// TestBug1 - Bug14
// TestPolylineIntersection
// TestSplitting
// TestInitToCellUnionBorder
// TestUnionWithAmbgiuousCrossings
// TestInitToSloppySupportsEmptyPolygons
// TestInitToSnappedDoesNotRotateVertices
// TestInitToSnappedWithSnapLevel
// TestInitToSnappedIsValid_A
// TestInitToSnappedIsValid_B
// TestInitToSnappedIsValid_C
// TestInitToSnappedIsValid_D
// TestProject
// TestDistance
//
// PolygonSimplifier
//   TestNoSimplification
//   TestSimplifiedLoopSelfIntersects
//   TestNoSimplificationManyLoops
//   TestTinyLoopDisappears
//   TestStraightLinesAreSimplified
//   TestEdgeSplitInManyPieces
//   TestEdgesOverlap
//   TestLargeRegularPolygon
//
// InitToSimplifiedInCell
//   TestPointsOnCellBoundaryKept
//   TestPointsInsideCellSimplified
//   TestCellCornerKept
//   TestNarrowStripRemoved
//   TestNarrowGapRemoved
//   TestCloselySpacedEdgeVerticesKept
//   TestPolylineAssemblyBug

func TestPolygonDecodeEmptyReturnsEOF(t *testing.T) {
	var p Polygon
	if err := p.Decode(bytes.NewReader(nil)); !errors.Is(err, io.EOF) {
		t.Errorf("Polygon.Decode(empty) = %v, want io.EOF", err)
	}
}

func TestPolygonDecodeDoesNotOverflowForLargeNLoops(t *testing.T) {
	var buf bytes.Buffer
	e := encoder{w: &buf}

	e.writeUint8(uint8(encodingPolygonCompressedVersion))
	e.writeUint8(0) // snap level 0
	// nloops: large value that overflows to negative when cast to int.
	e.writeUvarint(1 << 63)

	if e.err != nil {
		t.Fatal(e.err)
	}

	var p Polygon
	if err := p.Decode(bytes.NewReader(buf.Bytes())); err == nil {
		t.Fatalf("Decode(overflow nloops) got nil error, want non-nil")
	}
}

func TestPolygonDecodeTruncated(t *testing.T) {
	encodeBytes := func(t *testing.T, write func(e *encoder)) []byte {
		t.Helper()
		var buf bytes.Buffer
		e := &encoder{w: &buf}
		write(e)
		if e.err != nil {
			t.Fatalf("encoding test fixture failed: %v", e.err)
		}
		return buf.Bytes()
	}

	tests := []struct {
		name    string
		payload []byte
	}{
		{
			name: "lossless_max_loops",
			payload: encodeBytes(t, func(e *encoder) {
				e.writeInt8(encodingVersion)
				e.writeUint8(0) // owns_loops_
				e.writeBool(false)
				e.writeUint32(maxEncodedLoops)
			}),
		},
		{
			name: "compressed_max_loops",
			payload: encodeBytes(t, func(e *encoder) {
				e.writeInt8(encodingPolygonCompressedVersion)
				e.writeUint8(MaxLevel)
				e.writeUvarint(maxEncodedLoops)
			}),
		},
		{
			name: "compressed_truncated_after_version",
			payload: encodeBytes(t, func(e *encoder) {
				e.writeInt8(encodingPolygonCompressedVersion)
			}),
		},
		{
			name: "compressed_truncated_after_snap_level",
			payload: encodeBytes(t, func(e *encoder) {
				e.writeInt8(encodingPolygonCompressedVersion)
				e.writeUint8(0)
			}),
		},
	}

	const maxAllowedAlloc = 1 << 20 // 1 MiB (upfront allocation for maxEncodedLoops would take ~1.2 GiB)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			var p Polygon
			err := p.Decode(bytes.NewReader(tc.payload))
			runtime.ReadMemStats(&after)
			if !errors.Is(err, io.EOF) {
				t.Fatalf("Polygon.Decode(%x) = %v, want io.EOF", tc.payload, err)
			}
			if p.index != nil {
				t.Errorf("Polygon.Decode(%x) initialized index on error", tc.payload)
			}
			if p.bound != (Rect{}) {
				t.Errorf("Polygon.Decode(%x) set bound = %v on error, want zero Rect", tc.payload, p.bound)
			}
			if alloc := after.TotalAlloc - before.TotalAlloc; alloc > maxAllowedAlloc {
				t.Errorf("Polygon.Decode(%x) allocated %d bytes, want <= %d", tc.payload, alloc, maxAllowedAlloc)
			}
		})
	}
}

func TestPolygonDecodePreservesReceiverOnError(t *testing.T) {
	var losslessBuf bytes.Buffer
	if err := near01Polygon.Encode(&losslessBuf); err != nil {
		t.Fatalf("Polygon.Encode() = %v, want nil", err)
	}
	lossless := losslessBuf.Bytes()

	var compressedBuf bytes.Buffer
	e := &encoder{w: &compressedBuf}
	vs := make([]xyzFaceSiTi, 0, near01Polygon.numVertices)
	for _, l := range near01Polygon.loops {
		vs = append(vs, l.xyzFaceSiTiVertices()...)
	}
	near01Polygon.encodeCompressed(e, MaxLevel, vs)
	if e.err != nil {
		t.Fatalf("Polygon.encodeCompressed() = %v, want nil", e.err)
	}
	compressed := compressedBuf.Bytes()

	tests := []struct {
		name    string
		payload []byte
	}{
		{name: "lossless_truncated_in_header", payload: lossless[:3]},
		{name: "lossless_truncated_in_bound", payload: lossless[:len(lossless)-4]},
		{name: "compressed_truncated_in_header", payload: compressed[:2]},
		{name: "compressed_truncated_in_loop", payload: compressed[:len(compressed)-1]},
	}

	want := PolygonFromLoops([]*Loop{LoopFromPoints(parsePoints("20:20, 20:30, 30:20"))})
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := *want
			if err := got.Decode(bytes.NewReader(tc.payload)); !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("Polygon.Decode() = %v, want io.EOF or io.ErrUnexpectedEOF", err)
			}
			if got.index != want.index || !reflect.DeepEqual(got, *want) {
				t.Errorf("Polygon.Decode() modified receiver on error: got %+v, want %+v", got, *want)
			}
		})
	}
}

func TestPolygonDecodeCompressedFullReplacesIndex(t *testing.T) {
	full := FullPolygon()
	var buf bytes.Buffer
	e := &encoder{w: &buf}
	full.encodeCompressed(e, MaxLevel, full.loops[0].xyzFaceSiTiVertices())
	if e.err != nil {
		t.Fatalf("Polygon.encodeCompressed() = %v, want nil", e.err)
	}

	got := PolygonFromLoops([]*Loop{LoopFromPoints(parsePoints("20:20, 20:30, 30:20"))})
	// Query before Decode so that the index of the old polygon is built.
	outside := CellFromCellID(CellIDFromFace(3))
	if got.IntersectsCell(outside) {
		t.Fatalf("precondition: non-full polygon should not intersect %v", outside.ID())
	}
	if err := got.Decode(&buf); err != nil {
		t.Fatalf("Polygon.Decode() = %v, want nil", err)
	}
	if !got.IsFull() {
		t.Errorf("Polygon.Decode().IsFull() = false, want true")
	}
	if !got.ContainsCell(outside) {
		t.Errorf("Polygon.Decode().ContainsCell(%v) = false, want true", outside.ID())
	}
	if !got.IntersectsCell(outside) {
		t.Errorf("Polygon.Decode().IntersectsCell(%v) = false, want true", outside.ID())
	}
}

func TestPolygonDecodeAboveInitialCap(t *testing.T) {
	numLoops := maxInitialDecodeCap + 50
	loops := make([]*Loop, 0, numLoops)
	// Level 6 has 4096 cells per face; build small disjoint triangles at cell centers.
	cid := CellIDFromFace(0).ChildBeginAtLevel(6)
	for range numLoops {
		loops = append(loops, LoopFromPoints(regularPoints(CellFromCellID(cid).Center(), 0.05*s1.Degree, 3)))
		cid = cid.Next()
	}
	want := PolygonFromLoops(loops)

	var losslessBuf bytes.Buffer
	if err := want.Encode(&losslessBuf); err != nil {
		t.Fatalf("Polygon.Encode() failed: %v", err)
	}

	var compressedBuf bytes.Buffer
	e := encoder{w: &compressedBuf}
	vs := make([]xyzFaceSiTi, 0, want.numVertices)
	for _, l := range want.loops {
		vs = append(vs, l.xyzFaceSiTiVertices()...)
	}
	want.encodeCompressed(&e, MaxLevel, vs)
	if e.err != nil {
		t.Fatalf("Polygon.encodeCompressed() failed: %v", e.err)
	}

	tests := []struct {
		name    string
		encoded []byte
	}{
		{name: "lossless", encoded: losslessBuf.Bytes()},
		{name: "compressed", encoded: compressedBuf.Bytes()},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got Polygon
			if err := got.Decode(bytes.NewReader(tc.encoded)); err != nil {
				t.Fatalf("Polygon.Decode(%s) failed: %v", tc.name, err)
			}
			if got.NumLoops() != want.NumLoops() || got.NumEdges() != want.NumEdges() {
				t.Fatalf("Polygon.Decode(%s) = %d loops (%d edges), want %d loops (%d edges)", tc.name, got.NumLoops(), got.NumEdges(), want.NumLoops(), want.NumEdges())
			}
			if got.hasHoles != want.hasHoles {
				t.Errorf("Polygon.Decode(%s).hasHoles = %v, want %v", tc.name, got.hasHoles, want.hasHoles)
			}
			if got.RectBound() != want.RectBound() {
				t.Errorf("Polygon.Decode(%s).RectBound() = %v, want %v", tc.name, got.RectBound(), want.RectBound())
			}
			for i := range want.NumLoops() {
				if !got.Loop(i).Equal(want.Loop(i)) {
					t.Fatalf("Polygon.Decode(%s) loop %d = %v, want %v", tc.name, i, got.Loop(i), want.Loop(i))
				}
			}
		})
	}
}

// go test -fuzz=FuzzDecodePolygon github.com/golang/geo/s2
func FuzzDecodePolygon(f *testing.F) {
	for _, p := range []*Polygon{near0Polygon, near01Polygon, near30Polygon, near23Polygon, far01Polygon, far21Polygon, south0abPolygon} {
		// Add lossless encoding.
		var buf bytes.Buffer
		if err := p.Encode(&buf); err != nil {
			f.Errorf("error encoding %v: ", err)
		}
		f.Add(buf.Bytes())

		// Add compressed encoding.
		var bufCompressed bytes.Buffer
		e := encoder{w: &bufCompressed}

		vs := make([]xyzFaceSiTi, 0, p.numVertices)
		for _, l := range p.loops {
			vs = append(vs, l.xyzFaceSiTiVertices()...)
		}

		p.encodeCompressed(&e, 0, vs)
		if e.err != nil {
			f.Errorf("error encoding compressed polygon: %v", e.err)
		}
		f.Add(bufCompressed.Bytes())
	}

	f.Fuzz(func(t *testing.T, encoded []byte) {
		p := &Polygon{}
		if err := p.Decode(bytes.NewReader(encoded)); err != nil {
			// Construction failed, no need to test further.
			return
		}
		if err := p.Validate(); err != nil {
			// Decoded but invalid polygon. Skip property checks.
			return
		}
		if got := p.Area(); got < 0 {
			t.Errorf("Area() = %v, want >= 0. Polygon: %v", got, p)
		}
		// TODO: Test more methods on Polygon.
	})
}

func BenchmarkPolygonFromLoops(b *testing.B) {
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	radius := kmToAngle(10.0)

	b.Run("shape=singleLoop", func(b *testing.B) {
		for _, n := range []int{16, 64, 256, 1024} {
			b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
				loops := []*Loop{RegularLoop(center, radius, n)}
				b.ReportAllocs()
				for b.Loop() {
					PolygonFromLoops(loops)
				}
			})
		}
	})

	b.Run("shape=grid4", func(b *testing.B) {
		for _, n := range []int{16, 64, 256, 1024} {
			b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
				// Two disjoint shells each containing a nested hole so loop
				// nesting and hole depth assignment are exercised.
				perLoop := max(4, n/4)
				step := 3 * radius.Degrees()
				c0 := PointFromLatLng(LatLngFromDegrees(0, 0))
				c1 := PointFromLatLng(LatLngFromDegrees(0, step))
				loops := []*Loop{
					RegularLoop(c0, radius, perLoop),
					RegularLoop(c0, 0.5*radius, perLoop),
					RegularLoop(c1, radius, perLoop),
					RegularLoop(c1, 0.5*radius, perLoop),
				}
				p := PolygonFromLoops(loops)
				if err := p.Validate(); err != nil || !p.hasHoles {
					b.Fatalf("BenchmarkPolygonFromLoops/shape=grid4(vertices=%d): Validate()=%v hasHoles=%v, want nil and true", n, err, p.hasHoles)
				}
				b.ReportAllocs()
				for b.Loop() {
					PolygonFromLoops(loops)
				}
			})
		}
	})
}

func BenchmarkPolygonValidate(b *testing.B) {
	for _, shape := range []string{"singleLoop", "concentric4", "fractal"} {
		b.Run("shape="+shape, func(b *testing.B) {
			for _, n := range []int{64, 256, 1024} {
				b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
					rng := rand.New(rand.NewSource(1))
					p := makeBenchmarkPolygon(b, shape, n, rng)
					buildPolygonLoopIndexes(p)
					b.ReportAllocs()
					for b.Loop() {
						if err := p.Validate(); err != nil {
							b.Fatalf("Polygon.Validate(shape=%s, vertices=%d) error = %v, want nil", shape, n, err)
						}
					}
				})
			}
		})
	}
}

func BenchmarkPolygonContainsPoint(b *testing.B) {
	const numQueries = 256
	for _, shape := range []string{"singleLoop", "concentric4", "fractal"} {
		b.Run("shape="+shape, func(b *testing.B) {
			for _, n := range []int{64, 256, 1024, 4096} {
				b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
					rng := rand.New(rand.NewSource(1))
					p := makeBenchmarkPolygon(b, shape, n, rng)
					buildPolygonLoopIndexes(p)
					pts := make([]Point, numQueries)
					for i := range pts {
						pts[i] = samplePointFromRect(p.RectBound(), rng)
					}
					b.ReportAllocs()
					i := 0
					for b.Loop() {
						p.ContainsPoint(pts[i&(numQueries-1)])
						i++
					}
				})
			}
		})
	}
}

func BenchmarkPolygonContainsPolygon(b *testing.B) {
	for _, n := range []int{64, 256, 1024} {
		b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
			for _, rel := range []string{"contains", "disjoint", "crosses"} {
				b.Run("rel="+rel, func(b *testing.B) {
					a, other := makeBenchmarkPolygonPair(b, n, rel)
					b.ReportAllocs()
					for b.Loop() {
						a.Contains(other)
					}
				})
			}
		})
	}
}

func BenchmarkPolygonIntersectsPolygon(b *testing.B) {
	for _, n := range []int{64, 256, 1024} {
		b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
			for _, rel := range []string{"contains", "disjoint", "crosses"} {
				b.Run("rel="+rel, func(b *testing.B) {
					a, other := makeBenchmarkPolygonPair(b, n, rel)
					b.ReportAllocs()
					for b.Loop() {
						a.Intersects(other)
					}
				})
			}
		})
	}
}

func BenchmarkPolygonShapeEdge(b *testing.B) {
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	for _, numLoops := range []int{1, 16, 64} {
		b.Run(fmt.Sprintf("loops=%d", numLoops), func(b *testing.B) {
			for _, vertsPerLoop := range []int{64, 256} {
				b.Run(fmt.Sprintf("vertices=%d", vertsPerLoop), func(b *testing.B) {
					p := concentricLoopsPolygon(center, numLoops, vertsPerLoop)
					if err := p.Validate(); err != nil {
						b.Fatalf("BenchmarkPolygonShapeEdge(loops=%d, vertices=%d): Validate() error = %v, want nil", numLoops, vertsPerLoop, err)
					}
					buildPolygonLoopIndexes(p)
					numEdges := p.NumEdges()
					b.ReportAllocs()
					i := 0
					for b.Loop() {
						p.Edge(i)
						i++
						if i == numEdges {
							i = 0
						}
					}
				})
			}
		})
	}
}

func BenchmarkPolygonCovering(b *testing.B) {
	rc := &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 8}
	for _, shape := range []string{"singleLoop", "fractal"} {
		b.Run("shape="+shape, func(b *testing.B) {
			for _, n := range []int{64, 256, 1024} {
				b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
					rng := rand.New(rand.NewSource(1))
					p := makeBenchmarkPolygon(b, shape, n, rng)
					buildPolygonLoopIndexes(p)
					b.ReportAllocs()
					for b.Loop() {
						rc.Covering(p)
					}
				})
			}
		})
	}
}

func BenchmarkPolygonAnnulusCovering(b *testing.B) {
	rc := &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 8}
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	outerR := kmToAngle(10.0)
	innerR := kmToAngle(8.0)
	for _, n := range []int{64, 256, 1024} {
		b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
			outer := RegularLoop(center, outerR, n)
			inner := RegularLoop(center, innerR, n)
			p := PolygonFromLoops([]*Loop{outer, inner})
			if err := p.Validate(); err != nil {
				b.Fatalf("BenchmarkPolygonAnnulusCovering(vertices=%d): Validate() error = %v, want nil", n, err)
			}
			buildPolygonLoopIndexes(p)
			b.ReportAllocs()
			for b.Loop() {
				rc.Covering(p)
			}
		})
	}
}

func BenchmarkPolygonDisjoint(b *testing.B) {
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	radius := kmToAngle(10.0)
	for _, n := range []int{64, 256, 1024} {
		b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
			// Easy disjoint: far apart, rejected by RectBound.
			outerEasy := PolygonFromLoops([]*Loop{RegularLoop(center, radius, n)})
			otherEasy := PolygonFromLoops([]*Loop{RegularLoop(PointFromLatLng(LatLngFromDegrees(0, 5*radius.Degrees())), radius, n)})
			if err := outerEasy.Validate(); err != nil {
				b.Fatalf("BenchmarkPolygonDisjoint(easy, vertices=%d): outerEasy.Validate() = %v, want nil", n, err)
			}
			if err := otherEasy.Validate(); err != nil {
				b.Fatalf("BenchmarkPolygonDisjoint(easy, vertices=%d): otherEasy.Validate() = %v, want nil", n, err)
			}
			buildPolygonLoopIndexes(outerEasy)
			buildPolygonLoopIndexes(otherEasy)

			// Hard disjoint: B sits strictly inside a hole of A so RectBounds overlap completely.
			shell := RegularLoop(center, radius, n)
			hole := RegularLoop(center, 0.7*radius, n)
			outerHard := PolygonFromLoops([]*Loop{shell, hole})
			otherHard := PolygonFromLoops([]*Loop{RegularLoop(center, 0.4*radius, n)})
			if err := outerHard.Validate(); err != nil {
				b.Fatalf("BenchmarkPolygonDisjoint(hard, vertices=%d): outerHard.Validate() = %v, want nil", n, err)
			}
			if err := otherHard.Validate(); err != nil {
				b.Fatalf("BenchmarkPolygonDisjoint(hard, vertices=%d): otherHard.Validate() = %v, want nil", n, err)
			}
			buildPolygonLoopIndexes(outerHard)
			buildPolygonLoopIndexes(otherHard)
			if outerHard.Intersects(otherHard) {
				b.Fatalf("BenchmarkPolygonDisjoint(hard, vertices=%d): outerHard.Intersects(otherHard) = true, want false", n)
			}

			for _, tc := range []struct {
				difficulty string
				a, other   *Polygon
			}{
				{difficulty: "easy", a: outerEasy, other: otherEasy},
				{difficulty: "hard", a: outerHard, other: otherHard},
			} {
				b.Run("case="+tc.difficulty, func(b *testing.B) {
					b.Run("op=Contains", func(b *testing.B) {
						b.ReportAllocs()
						for b.Loop() {
							tc.a.Contains(tc.other)
						}
					})
					b.Run("op=Intersects", func(b *testing.B) {
						b.ReportAllocs()
						for b.Loop() {
							tc.a.Intersects(tc.other)
						}
					})
				})
			}
		})
	}
}

func BenchmarkPolygonSelfAndComplement(b *testing.B) {
	for _, shape := range []string{"loopGrid", "nestedFractals"} {
		b.Run("shape="+shape, func(b *testing.B) {
			for _, n := range []int{64, 256} {
				b.Run(fmt.Sprintf("vertices=%d", n), func(b *testing.B) {
					rng := rand.New(rand.NewSource(1))
					var p, complement *Polygon
					if shape == "loopGrid" {
						p = makeBenchmarkLoopGridPolygon(b, 3, max(8, n/9))
						complement = makeBenchmarkLoopGridPolygon(b, 3, max(8, n/9))
					} else {
						p = makeBenchmarkNestedFractalsPolygon(b, n, rng)
						var buf bytes.Buffer
						if err := p.Encode(&buf); err != nil {
							b.Fatalf("Polygon.Encode(shape=%s, vertices=%d) error = %v, want nil", shape, n, err)
						}
						complement = &Polygon{}
						if err := complement.Decode(&buf); err != nil {
							b.Fatalf("Polygon.Decode(shape=%s, vertices=%d) error = %v, want nil", shape, n, err)
						}
					}
					complement.Invert()
					buildPolygonLoopIndexes(p)
					buildPolygonLoopIndexes(complement)

					b.Run("op=ContainsSelf", func(b *testing.B) {
						b.ReportAllocs()
						for b.Loop() {
							p.Contains(p)
						}
					})
					b.Run("op=IntersectsSelf", func(b *testing.B) {
						b.ReportAllocs()
						for b.Loop() {
							p.Intersects(p)
						}
					})
					b.Run("op=IntersectsComplement", func(b *testing.B) {
						b.ReportAllocs()
						for b.Loop() {
							p.Intersects(complement)
						}
					})
				})
			}
		})
	}
}

func buildPolygonLoopIndexes(p *Polygon) {
	p.index.Build()
	for _, l := range p.Loops() {
		l.index.Build()
	}
}

func makeBenchmarkPolygon(b *testing.B, shape string, vertices int, rng *rand.Rand) *Polygon {
	b.Helper()
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	radius := kmToAngle(10.0)
	var p *Polygon
	switch shape {
	case "singleLoop":
		p = PolygonFromLoops([]*Loop{RegularLoop(center, radius, vertices)})
	case "concentric4":
		p = concentricLoopsPolygon(center, 4, max(4, vertices/4))
	case "fractal":
		f := newFractal()
		f.setLevelForApproxMaxEdges(vertices)
		f.minLevel = f.maxLevel
		loop := f.makeLoop(randomFrameAtPoint(center, rng), radius)
		p = PolygonFromLoops([]*Loop{loop})
	default:
		b.Fatalf("makeBenchmarkPolygon(shape=%q, vertices=%d): unknown shape", shape, vertices)
	}
	if err := p.Validate(); err != nil {
		b.Fatalf("makeBenchmarkPolygon(shape=%q, vertices=%d): Validate() error = %v, want nil", shape, vertices, err)
	}
	return p
}

// makeBenchmarkPolygonPair builds two valid 2-loop annulus polygons (outer
// shell plus inner hole) with the requested spatial relation so Polygon's
// multi-loop relation engine is exercised rather than the 1-loop fast path.
func makeBenchmarkPolygonPair(b *testing.B, n int, rel string) (*Polygon, *Polygon) {
	b.Helper()
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	radius := kmToAngle(defaultRadiusKm)
	perLoop := max(4, n/2)

	a := PolygonFromLoops([]*Loop{
		RegularLoop(center, radius, perLoop),
		RegularLoop(center, 0.2*radius, perLoop),
	})
	var other *Polygon
	switch rel {
	case "contains":
		// Annulus sitting strictly inside a's ring [0.2*r, r].
		other = PolygonFromLoops([]*Loop{
			RegularLoop(center, 0.8*radius, perLoop),
			RegularLoop(center, 0.4*radius, perLoop),
		})
	case "disjoint":
		otherCenter := PointFromLatLng(LatLngFromDegrees(0, 2.2*radius.Degrees()))
		other = PolygonFromLoops([]*Loop{
			RegularLoop(otherCenter, radius, perLoop),
			RegularLoop(otherCenter, 0.2*radius, perLoop),
		})
	case "crosses":
		otherCenter := PointFromLatLng(LatLngFromDegrees(0, radius.Degrees()))
		other = PolygonFromLoops([]*Loop{
			RegularLoop(otherCenter, radius, perLoop),
			RegularLoop(otherCenter, 0.2*radius, perLoop),
		})
	default:
		b.Fatalf("makeBenchmarkPolygonPair(n=%d, rel=%q): unknown relation", n, rel)
	}
	if err := a.Validate(); err != nil {
		b.Fatalf("makeBenchmarkPolygonPair(n=%d, rel=%s): a.Validate() error = %v, want nil", n, rel, err)
	}
	if err := other.Validate(); err != nil {
		b.Fatalf("makeBenchmarkPolygonPair(n=%d, rel=%s): other.Validate() error = %v, want nil", n, rel, err)
	}
	buildPolygonLoopIndexes(a)
	buildPolygonLoopIndexes(other)
	return a, other
}

func makeBenchmarkLoopGridPolygon(b *testing.B, gridDim, vertsPerLoop int) *Polygon {
	b.Helper()
	radius := kmToAngle(5.0)
	step := 3 * radius.Degrees()
	loops := make([]*Loop, 0, gridDim*gridDim)
	for i := range gridDim {
		for j := range gridDim {
			c := PointFromLatLng(LatLngFromDegrees(float64(i)*step, float64(j)*step))
			loops = append(loops, RegularLoop(c, radius, vertsPerLoop))
		}
	}
	p := PolygonFromLoops(loops)
	if err := p.Validate(); err != nil {
		b.Fatalf("makeBenchmarkLoopGridPolygon(dim=%d, verts=%d): Validate() error = %v, want nil", gridDim, vertsPerLoop, err)
	}
	buildPolygonLoopIndexes(p)
	return p
}

func makeBenchmarkNestedFractalsPolygon(b *testing.B, vertices int, rng *rand.Rand) *Polygon {
	b.Helper()
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	f1 := newFractal()
	f1.setLevelForApproxMaxEdges(vertices)
	f1.minLevel = f1.maxLevel
	outer := f1.makeLoop(randomFrameAtPoint(center, rng), kmToAngle(20.0))
	f2 := newFractal()
	f2.setLevelForApproxMaxEdges(vertices)
	f2.minLevel = f2.maxLevel
	inner := f2.makeLoop(randomFrameAtPoint(center, rng), kmToAngle(8.0))
	p := PolygonFromLoops([]*Loop{outer, inner})
	if err := p.Validate(); err != nil {
		b.Fatalf("makeBenchmarkNestedFractalsPolygon(vertices=%d): Validate() error = %v, want nil", vertices, err)
	}
	buildPolygonLoopIndexes(p)
	return p
}
