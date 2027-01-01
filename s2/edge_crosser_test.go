// Copyright 2017 Google Inc. All rights reserved.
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
	"fmt"
	"math"
	"testing"

	"github.com/golang/geo/r3"
)

func TestEdgeCrosserCrossings(t *testing.T) {
	na1 := math.Nextafter(1, 0)
	na2 := math.Nextafter(1, 2)

	tests := []struct {
		msg          string
		a, b, c, d   Point
		robust       Crossing
		edgeOrVertex bool
	}{
		{
			msg:          "two regular edges that cross",
			a:            Point{r3.Vector{X: 1, Y: 2, Z: 1}},
			b:            Point{r3.Vector{X: 1, Y: -3, Z: 0.5}},
			c:            Point{r3.Vector{X: 1, Y: -0.5, Z: -3}},
			d:            Point{r3.Vector{X: 0.1, Y: 0.5, Z: 3}},
			robust:       Cross,
			edgeOrVertex: true,
		},
		{
			msg:          "two regular edges that intersect antipodal points",
			a:            Point{r3.Vector{X: 1, Y: 2, Z: 1}},
			b:            Point{r3.Vector{X: 1, Y: -3, Z: 0.5}},
			c:            Point{r3.Vector{X: -1, Y: 0.5, Z: 3}},
			d:            Point{r3.Vector{X: -0.1, Y: -0.5, Z: -3}},
			robust:       DoNotCross,
			edgeOrVertex: false,
		},
		{
			msg:          "two edges on the same great circle that start at antipodal points",
			a:            Point{r3.Vector{X: 0, Y: 0, Z: -1}},
			b:            Point{r3.Vector{X: 0, Y: 1, Z: 0}},
			c:            Point{r3.Vector{X: 0, Y: 0, Z: 1}},
			d:            Point{r3.Vector{X: 0, Y: 1, Z: 1}},
			robust:       DoNotCross,
			edgeOrVertex: false,
		},
		{
			msg:          "two edges that cross where one vertex is the OriginPoint",
			a:            Point{r3.Vector{X: 1, Y: 0, Z: 0}},
			b:            OriginPoint(),
			c:            Point{r3.Vector{X: 1, Y: -0.1, Z: 1}},
			d:            Point{r3.Vector{X: 1, Y: 1, Z: -0.1}},
			robust:       Cross,
			edgeOrVertex: true,
		},
		{
			msg:          "two edges that intersect antipodal points where one vertex is the OriginPoint",
			a:            Point{r3.Vector{X: 1, Y: 0, Z: 0}},
			b:            OriginPoint(),
			c:            Point{r3.Vector{X: 1, Y: 0.1, Z: -1}},
			d:            Point{r3.Vector{X: 1, Y: 1, Z: -0.1}},
			robust:       DoNotCross,
			edgeOrVertex: false,
		},
		{
			msg:          "two edges that cross antipodal points",
			a:            Point{r3.Vector{X: 1, Y: 0, Z: 0}},
			b:            Point{r3.Vector{X: 0, Y: 1, Z: 0}},
			c:            Point{r3.Vector{X: 0, Y: 0, Z: -1}},
			d:            Point{r3.Vector{X: -1, Y: -1, Z: 1}},
			robust:       DoNotCross,
			edgeOrVertex: false,
		},
		{
			// The Ortho() direction is (-4,0,2) and edge CD
			// is further CCW around (2,3,4) than AB.
			msg:          "two edges that share an endpoint",
			a:            Point{r3.Vector{X: 2, Y: 3, Z: 4}},
			b:            Point{r3.Vector{X: -1, Y: 2, Z: 5}},
			c:            Point{r3.Vector{X: 7, Y: -2, Z: 3}},
			d:            Point{r3.Vector{X: 2, Y: 3, Z: 4}},
			robust:       MaybeCross,
			edgeOrVertex: false,
		},
		{
			// The edge AB is approximately in the x=y plane, while CD is approximately
			// perpendicular to it and ends exactly at the x=y plane.
			msg:          "two edges that barely cross near the middle of one edge",
			a:            Point{r3.Vector{X: 1, Y: 1, Z: 1}},
			b:            Point{r3.Vector{X: 1, Y: na1, Z: -1}},
			c:            Point{r3.Vector{X: 11, Y: -12, Z: -1}},
			d:            Point{r3.Vector{X: 10, Y: 10, Z: 1}},
			robust:       Cross,
			edgeOrVertex: true,
		},
		{
			msg:          "two edges that barely cross near the middle separated by a distance of about 1e-15",
			a:            Point{r3.Vector{X: 1, Y: 1, Z: 1}},
			b:            Point{r3.Vector{X: 1, Y: na2, Z: -1}},
			c:            Point{r3.Vector{X: 1, Y: -1, Z: 0}},
			d:            Point{r3.Vector{X: 1, Y: 1, Z: 0}},
			robust:       DoNotCross,
			edgeOrVertex: false,
		},
		{
			// This example cannot be handled using regular float64
			// arithmetic due to floating-point underflow.
			msg:          "two edges that barely cross each other near the end of both edges",
			a:            Point{r3.Vector{X: 0, Y: 0, Z: 1}},
			b:            Point{r3.Vector{X: 2, Y: -1e-323, Z: 1}},
			c:            Point{r3.Vector{X: 1, Y: -1, Z: 1}},
			d:            Point{r3.Vector{X: 1e-323, Y: 0, Z: 1}},
			robust:       Cross,
			edgeOrVertex: true,
		},
		{
			msg:          "two edges that barely cross each other near the end separated by a distance of about 1e-640",
			a:            Point{r3.Vector{X: 0, Y: 0, Z: 1}},
			b:            Point{r3.Vector{X: 2, Y: 1e-323, Z: 1}},
			c:            Point{r3.Vector{X: 1, Y: -1, Z: 1}},
			d:            Point{r3.Vector{X: 1e-323, Y: 0, Z: 1}},
			robust:       DoNotCross,
			edgeOrVertex: false,
		},
		{
			msg: "two edges that barely cross each other near the middle of one edge",
			// Computing the exact determinant of some of the triangles in this test
			// requires more than 2000 bits of precision.
			a:            Point{r3.Vector{X: 1, Y: -1e-323, Z: -1e-323}},
			b:            Point{r3.Vector{X: 1e-323, Y: 1, Z: 1e-323}},
			c:            Point{r3.Vector{X: 1, Y: -1, Z: 1e-323}},
			d:            Point{r3.Vector{X: 1, Y: 1, Z: 0}},
			robust:       Cross,
			edgeOrVertex: true,
		},
		{
			msg:          "two edges that barely cross each other near the middle separated by a distance of about 1e-640",
			a:            Point{r3.Vector{X: 1, Y: 1e-323, Z: -1e-323}},
			b:            Point{r3.Vector{X: -1e-323, Y: 1, Z: 1e-323}},
			c:            Point{r3.Vector{X: 1, Y: -1, Z: 1e-323}},
			d:            Point{r3.Vector{X: 1, Y: 1, Z: 0}},
			robust:       DoNotCross,
			edgeOrVertex: false,
		},
	}

	for _, test := range tests {
		// just normalize them once
		a := Point{test.a.Normalize()}
		b := Point{test.b.Normalize()}
		c := Point{test.c.Normalize()}
		d := Point{test.d.Normalize()}
		testCrossing(t, test.msg, a, b, c, d, test.robust, test.edgeOrVertex)
		testCrossing(t, test.msg, b, a, c, d, test.robust, test.edgeOrVertex)
		testCrossing(t, test.msg, a, b, d, c, test.robust, test.edgeOrVertex)
		testCrossing(t, test.msg, b, a, d, c, test.robust, test.edgeOrVertex)

		// test degenerate cases
		testCrossing(t, test.msg, a, a, c, d, DoNotCross, false)
		testCrossing(t, test.msg, a, b, c, c, DoNotCross, false)
		testCrossing(t, test.msg, a, a, c, c, DoNotCross, false)

		testCrossing(t, test.msg, a, b, a, b, MaybeCross, true)
		testCrossing(t, test.msg, c, d, a, b, test.robust, test.edgeOrVertex != (test.robust == MaybeCross))
	}
}

func testCrossing(t *testing.T, msg string, a, b, c, d Point, robust Crossing, edgeOrVertex bool) {
	// Modify the expected result if two vertices from different edges match.
	if a == c || a == d || b == c || b == d {
		robust = MaybeCross
	}

	input := fmt.Sprintf("%s: a: %v, b: %v, c: %v, d: %v", msg, a, b, c, d)

	crosser := NewChainEdgeCrosser(a, b, c)
	if got, want := crosser.ChainCrossingSign(d), robust; got != want {
		t.Errorf("%v, ChainCrossingSign(d) = %d, want %d", input, got, want)
	}
	if got, want := crosser.ChainCrossingSign(c), robust; got != want {
		t.Errorf("%v, ChainCrossingSign(c) = %d, want %d", input, got, want)
	}
	if got, want := crosser.CrossingSign(d, c), robust; got != want {
		t.Errorf("%v, CrossingSign(d, c) = %d, want %d", input, got, want)
	}
	if got, want := crosser.CrossingSign(c, d), robust; got != want {
		t.Errorf("%v, CrossingSign(c, d) = %d, want %d", input, got, want)
	}

	crosser.RestartAt(c)
	if got, want := crosser.EdgeOrVertexChainCrossing(d), edgeOrVertex; got != want {
		t.Errorf("%v, EdgeOrVertexChainCrossing(d) = %t, want %t", input, got, want)
	}
	if got, want := crosser.EdgeOrVertexChainCrossing(c), edgeOrVertex; got != want {
		t.Errorf("%v, EdgeOrVertexChainCrossing(c) = %t, want %t", input, got, want)
	}
	if got, want := crosser.EdgeOrVertexCrossing(d, c), edgeOrVertex; got != want {
		t.Errorf("%v, EdgeOrVertexCrossing(d, c) = %t, want %t", input, got, want)
	}
	if got, want := crosser.EdgeOrVertexCrossing(c, d), edgeOrVertex; got != want {
		t.Errorf("%v, EdgeOrVertexCrossing(c, d) = %t, want %t", input, got, want)
	}
}

func TestEdgeCrosserNonFinite(t *testing.T) {
	nan := math.NaN()
	posInf := math.Inf(1)
	negInf := math.Inf(-1)

	p := PointFromCoords(1, 0, 0)
	q := PointFromCoords(0, 1, 0)
	r := PointFromCoords(0, 0, 1)
	s := PointFromCoords(1, 1, 1)

	nonFinitePoints := []struct {
		name string
		pt   Point
	}{
		{name: "allNaN", pt: Point{r3.Vector{X: nan, Y: nan, Z: nan}}},
		{name: "nanX", pt: Point{r3.Vector{X: nan, Y: 1, Z: 0}}},
		{name: "nanY", pt: Point{r3.Vector{X: 1, Y: nan, Z: 0}}},
		{name: "nanZ", pt: Point{r3.Vector{X: 1, Y: 0, Z: nan}}},
		{name: "posInfX", pt: Point{r3.Vector{X: posInf, Y: 1, Z: 0}}},
		{name: "negInfY", pt: Point{r3.Vector{X: 1, Y: negInf, Z: 0}}},
	}

	for _, tc := range nonFinitePoints {
		nf := tc.pt
		t.Run(tc.name, func(t *testing.T) {
			cases := []struct {
				desc       string
				a, b, c, d Point
			}{
				{desc: "all non-finite", a: nf, b: nf, c: nf, d: nf},
				{desc: "pos a", a: nf, b: q, c: r, d: s},
				{desc: "pos b", a: p, b: nf, c: r, d: s},
				{desc: "pos c", a: p, b: q, c: nf, d: s},
				{desc: "pos d", a: p, b: q, c: r, d: nf},
				{desc: "shared vertex a==c with d non-finite", a: p, b: q, c: p, d: nf},
				{desc: "shared vertex a==d with c non-finite", a: p, b: q, c: nf, d: p},
				{desc: "shared vertex b==c with d non-finite", a: p, b: q, c: q, d: nf},
				{desc: "shared vertex b==d with c non-finite", a: p, b: q, c: nf, d: q},
				{desc: "shared vertex b==c with a non-finite", a: nf, b: q, c: q, d: r},
				{desc: "shared vertex a==c with b non-finite", a: p, b: nf, c: p, d: r},
			}

			for _, c := range cases {
				if got := CrossingSign(c.a, c.b, c.c, c.d); got != DoNotCross {
					t.Errorf("%s: CrossingSign(%v, %v, %v, %v) = %v, want DoNotCross",
						c.desc, c.a, c.b, c.c, c.d, got)
				}
				if EdgeOrVertexCrossing(c.a, c.b, c.c, c.d) {
					t.Errorf("%s: EdgeOrVertexCrossing(%v, %v, %v, %v) = true, want false",
						c.desc, c.a, c.b, c.c, c.d)
				}

				crosser := NewChainEdgeCrosser(c.a, c.b, c.c)
				if got := crosser.ChainCrossingSign(c.d); got != DoNotCross {
					t.Errorf("%s: ChainCrossingSign(%v, %v, %v, %v) = %v, want DoNotCross",
						c.desc, c.a, c.b, c.c, c.d, got)
				}
				crosser.RestartAt(c.c)
				if crosser.EdgeOrVertexChainCrossing(c.d) {
					t.Errorf("%s: EdgeOrVertexChainCrossing(%v, %v, %v, %v) = true, want false",
						c.desc, c.a, c.b, c.c, c.d)
				}
			}
		})
	}
}

// TODO(roberts): Differences from C++:
// TestEdgeCrosserCollinearEdgesThatDontTouch
// TestEdgeCrosserCoincidentZeroLengthEdgesThatDontTouch

func BenchmarkCrossingSign(b *testing.B) {
	a, c := parsePoint("0:-1"), parsePoint("-1:0")
	bb, d := parsePoint("0:1"), parsePoint("1:0")
	b.ReportAllocs()
	for b.Loop() {
		CrossingSign(a, bb, c, d)
	}
}

func BenchmarkEdgeOrVertexCrossing(b *testing.B) {
	a, c := parsePoint("0:-1"), parsePoint("-1:0")
	bb, d := parsePoint("0:1"), parsePoint("1:0")
	b.ReportAllocs()
	for b.Loop() {
		EdgeOrVertexCrossing(a, bb, c, d)
	}
}

func BenchmarkEdgeCrosserChainCrossingSign(b *testing.B) {
	a, bb := parsePoint("0:-1"), parsePoint("0:1")
	chain := parsePoints("-1:0, 1:0, -1:0.5, 1:0.5, -1:-0.5, 1:-0.5")
	b.ReportAllocs()
	for b.Loop() {
		crosser := NewChainEdgeCrosser(a, bb, chain[0])
		for _, p := range chain[1:] {
			crosser.ChainCrossingSign(p)
		}
	}
}
