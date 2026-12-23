// Copyright 2018 Google Inc. All rights reserved.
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
	"testing"

	"github.com/golang/geo/r2"
	"github.com/golang/geo/s1"
)

func TestEdgeTessellatorProjectedNoTessellation(t *testing.T) {
	proj := NewPlateCarreeProjection(180)
	tess := NewEdgeTessellator(proj, 0.01*s1.Degree)

	var vertices []r2.Point
	vertices = tess.AppendProjected(PointFromCoords(1, 0, 0), PointFromCoords(0, 1, 0), vertices)

	if len(vertices) != 2 {
		t.Errorf("2 points which don't need tessellation should only end with 2 points. got %d points", len(vertices))
	}
}

func TestEdgeTessellatorUnprojectedNoTessellation(t *testing.T) {
	proj := NewPlateCarreeProjection(180)
	tess := NewEdgeTessellator(proj, 0.01*s1.Degree)

	var vertices []Point
	vertices = tess.AppendUnprojected(r2.Point{X: 0, Y: 30}, r2.Point{X: 0, Y: 50}, vertices)

	if len(vertices) != 2 {
		t.Errorf("2 points which don't need tessellation should only end with 2 points. got %d points", len(vertices))
	}
}

func TestEdgeTessellatorUnprojectedWrapping(t *testing.T) {
	// This tests that a projected edge that crosses the 180 degree meridian
	// goes the "short way" around the sphere.
	proj := NewPlateCarreeProjection(180)
	tess := NewEdgeTessellator(proj, 0.01*s1.Degree)

	var vertices []Point
	vertices = tess.AppendUnprojected(r2.Point{X: -170, Y: 0}, r2.Point{X: 170, Y: 80}, vertices)
	for i, v := range vertices {
		if got := math.Abs(longitude(v).Degrees()); got < 170 {
			t.Errorf("unprojected segment %d should be close to the meridian. got %v, want >= 170", i, got)
		}
	}
}

func TestEdgeTessellatorProjectedWrapping(t *testing.T) {
	// This tests projecting a geodesic edge that crosses the 180 degree
	// meridian.  This results in a set of vertices that may be non-canonical
	// (i.e., absolute longitudes greater than 180 degrees) but that don't have
	// any sudden jumps in value, which is convenient for interpolating them.
	proj := NewPlateCarreeProjection(180)
	tess := NewEdgeTessellator(proj, 0.01*s1.Degree)

	var vertices []r2.Point
	vertices = tess.AppendProjected(PointFromLatLng(LatLngFromDegrees(0, -170)), PointFromLatLng(LatLngFromDegrees(0, 170)), vertices)
	for i, v := range vertices {
		if v.X > -170 {
			t.Errorf("projected vertex %d should be close to the meridian, got %v, want <= -170 ", i, v.X)
		}
	}
}

func TestEdgeTessellatorUnprojectedWrappingMultipleCrossings(t *testing.T) {
	// Tests an edge chain that crosses the 180 degree meridian multiple times.
	// Note that due to coordinate wrapping, the last vertex of one edge may not
	// exactly match the first edge of the next edge after unprojection.
	proj := NewPlateCarreeProjection(180)
	tess := NewEdgeTessellator(proj, 0.01*s1.Degree)

	var vertices []Point
	for lat := 1.0; lat <= 60; lat += 1.0 {
		vertices = tess.AppendUnprojected(r2.Point{X: 180 - 0.03*lat, Y: lat},
			r2.Point{X: -180 + 0.07*lat, Y: lat}, vertices)
		vertices = tess.AppendUnprojected(r2.Point{X: -180 + 0.07*lat, Y: lat},
			r2.Point{X: 180 - 0.03*(lat+1), Y: lat + 1}, vertices)
	}

	for i, v := range vertices {
		if got := math.Abs(longitude(v).Degrees()); got < 175 {
			t.Errorf("vertex %d should be close to the meridian, got %v", i, got)
		}
	}
}

func TestEdgeTessellatorProjectedWrappingMultipleCrossings(t *testing.T) {
	// The following loop crosses the 180 degree meridian four times (twice in
	// each direction).
	loop := parsePoints("0:160, 0:-40, 0:120, 0:-80, 10:120, 10:-40, 0:160")
	proj := NewPlateCarreeProjection(180)
	tess := NewEdgeTessellator(proj, 1e-7*s1.Degree)

	var vertices []r2.Point
	for i := 0; i+1 < len(loop); i++ {
		vertices = tess.AppendProjected(loop[i], loop[i+1], vertices)
	}
	if got, want := vertices[0], vertices[len(vertices)-1]; got != want {
		t.Errorf("the first and last vertices should be the same. got %v, want %v", got, want)
	}

	// Note that the r2.Point coordinates are in (lng, lat) order.
	minLng := vertices[0].X
	maxLng := vertices[0].X
	for _, v := range vertices {
		minLng = math.Min(minLng, v.X)
		maxLng = math.Max(maxLng, v.X)
	}
	if minLng != 160 {
		t.Errorf("minLng = %v, want %v", minLng, 160)
	}
	if maxLng != 640 {
		t.Errorf("maxLng = %v, want %v", maxLng, 640)
	}
}

// maxProjectedEdgeDistance returns the maximum distance from the projected edge
// between px and py to the geodesic edge XY.
func maxProjectedEdgeDistance(proj Projection, px r2.Point, x Point, py r2.Point, y Point) s1.Angle {
	// Step along the projected edge at a fine resolution and keep track of the
	// maximum distance of any point to the geodesic edge.
	const numSteps = 100
	maxDist := s1.ChordAngle(0)
	for i := range numSteps {
		p := proj.Unproject(proj.Interpolate((float64(i)+0.5)/numSteps, px, py))
		dist, _ := UpdateMinDistance(p, x, y, s1.InfChordAngle())
		maxDist = max(maxDist, dist)
	}
	// Return a lower bound rather than an upper bound, since the tests should
	// only fail if the tolerance is definitely exceeded.
	return maxDist.Expanded(-minUpdateDistanceMaxError(maxDist)).Angle()
}

// maxUnprojectedError converts a projected edge to a chain of geodesic edges and
// returns the maximum distance between the two.
func maxUnprojectedError(proj Projection, tolerance s1.Angle, pa, pb r2.Point) s1.Angle {
	vertices := NewEdgeTessellator(proj, tolerance).AppendUnprojected(pa, pb, nil)
	var maxDist s1.Angle
	x, px := vertices[0], proj.Project(vertices[0])
	for _, y := range vertices[1:] {
		py := proj.WrapDestination(px, proj.Project(y))
		maxDist = max(maxDist, maxProjectedEdgeDistance(proj, px, x, py, y))
		x, px = y, py
	}
	return maxDist
}

// maxProjectedError converts a geodesic edge to a chain of projected edges and
// returns the maximum distance between the two.
func maxProjectedError(proj Projection, tolerance s1.Angle, a, b Point) s1.Angle {
	vertices := NewEdgeTessellator(proj, tolerance).AppendProjected(a, b, nil)
	var maxDist s1.Angle
	x, px := proj.Unproject(vertices[0]), vertices[0]
	for _, py := range vertices[1:] {
		y := proj.Unproject(py)
		maxDist = max(maxDist, maxProjectedEdgeDistance(proj, px, x, py, y))
		x, px = y, py
	}
	return maxDist
}

func TestEdgeTessellatorUnprojectedAccuracy(t *testing.T) {
	tests := []struct {
		desc      string
		proj      Projection
		tolerance s1.Angle
		a, b      r2.Point
	}{
		{"long edge", NewMercatorProjection(180), 1e-5 * s1.Degree, r2.Point{X: 0, Y: 0}, r2.Point{X: 89.999999, Y: 179}},
		{"cross equator", NewMercatorProjection(180), 1e-5 * s1.Degree, r2.Point{X: -10, Y: -10}, r2.Point{X: 10, Y: 10}},
		{"midpoint on equator", NewPlateCarreeProjection(180), kmToAngle(0.001), r2.Point{X: 80, Y: 50}, r2.Point{X: -80, Y: -50}},
	}
	for _, test := range tests {
		if got := maxUnprojectedError(test.proj, test.tolerance, test.a, test.b); got > test.tolerance {
			t.Errorf("%s: max distance = %v, want <= %v", test.desc, got.Radians(), test.tolerance.Radians())
		}
	}
}

func TestEdgeTessellatorProjectedAccuracy(t *testing.T) {
	tests := []struct {
		desc      string
		tolerance s1.Angle
		a, b      LatLng
	}{
		{"near pole", 1e-7 * s1.Degree, LatLngFromDegrees(-89.999, -170), LatLngFromDegrees(50, 100)},
		{"midpoint on equator", kmToAngle(0.001), LatLngFromDegrees(50, 80), LatLngFromDegrees(-50, -80)},
		{"cross equator", 1e-7 * s1.Degree, LatLngFromDegrees(-20, -20), LatLngFromDegrees(20, 20)},
		{"Seattle to New York", kmToAngle(0.001), LatLngFromDegrees(47.6062, -122.3321), LatLngFromDegrees(40.7128, -74.0059)},
	}
	proj := NewPlateCarreeProjection(180)
	for _, test := range tests {
		if got := maxProjectedError(proj, test.tolerance, PointFromLatLng(test.a), PointFromLatLng(test.b)); got > test.tolerance {
			t.Errorf("%s: max distance = %v, want <= %v", test.desc, got.Radians(), test.tolerance.Radians())
		}
	}
}

func TestEdgeTessellatorInfiniteRecursionBug(t *testing.T) {
	tess := NewEdgeTessellator(NewPlateCarreeProjection(180), s1.Angle(1e-6/6371.0))
	vertices := tess.AppendProjected(PointFromLatLng(LatLngFromDegrees(3, 21)),
		PointFromLatLng(LatLngFromDegrees(1, -159)), nil)
	if got, want := len(vertices), 36; got != want {
		t.Errorf("len(vertices) = %d, want %d", got, want)
	}
}

func TestEdgeTessellatorRandomEdges(t *testing.T) {
	const numIters = 50
	tolerance := kmToAngle(0.1)
	tests := []struct {
		desc string
		proj Projection
	}{
		{"plate carree", NewPlateCarreeProjection(180)},
		{"mercator", NewMercatorProjection(180)},
	}
	for _, test := range tests {
		for range numIters {
			a, b := randomPoint(), randomPoint()
			if got := maxProjectedError(test.proj, tolerance, a, b); got > tolerance {
				t.Errorf("%s: projecting %v to %v: max distance = %v, want <= %v", test.desc,
					LatLngFromPoint(a), LatLngFromPoint(b), got.Radians(), tolerance.Radians())
			}
			pa, pb := test.proj.Project(a), test.proj.Project(b)
			if got := maxUnprojectedError(test.proj, tolerance, pa, pb); got > tolerance {
				t.Errorf("%s: unprojecting %v to %v: max distance = %v, want <= %v", test.desc,
					pa, pb, got.Radians(), tolerance.Radians())
			}
		}
	}
}

// TODO(roberts): Differences from C++
// The MaxEdgeError test cases.
