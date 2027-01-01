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
	"math"
	"testing"

	"github.com/golang/geo/s1"
)

func TestIdentitySnapper(t *testing.T) {
	rad := s1.Angle(1.0)
	i := NewIdentitySnapper(rad)

	if i.SnapRadius() != rad {
		t.Errorf("identSnap.SnapRadius() = %v, want %v", i.SnapRadius(), rad)
	}

	if i.MinVertexSeparation() != rad {
		t.Errorf("identSnap.MinVertexSeparation() = %v, want %v", i.MinVertexSeparation(), rad)
	}

	if i.MinEdgeVertexSeparation() != 0.5*rad {
		t.Errorf("identSnap.MinEdgeVertexSeparation() = %v, want %v", i.MinEdgeVertexSeparation(), 0.5*rad)
	}

	p := randomPoint()
	if got := i.SnapPoint(p); !p.ApproxEqual(got) {
		t.Errorf("identSnap.SnapPoint(%v) = %v, want %v", p, got, p)
	}

}

func TestNewCellIDSnapper(t *testing.T) {
	cs := NewCellIDSnapper()

	if cs.level != MaxLevel {
		t.Errorf("NewCellIDSnapper().level = %d, want %d", cs.level, MaxLevel)
	}
	if want := cs.minSnapRadiusForLevel(MaxLevel); cs.SnapRadius() != want || !(cs.SnapRadius() > 0) {
		t.Errorf("NewCellIDSnapper().SnapRadius() = %v, want %v (> 0)", cs.SnapRadius(), want)
	}
	if got := cs.MinVertexSeparation(); !(got > 0 && got <= cs.SnapRadius()) {
		t.Errorf("NewCellIDSnapper().MinVertexSeparation() = %v, want in (0, %v]", got, cs.SnapRadius())
	}
	wantEdgeSep := 0.565 * s1.Angle(MinDiagMetric.Value(MaxLevel))
	if got := cs.MinEdgeVertexSeparation(); got != wantEdgeSep || !(got > 0 && got <= cs.SnapRadius()) {
		t.Errorf("NewCellIDSnapper().MinEdgeVertexSeparation() = %v, want %v (in (0, %v])", got, wantEdgeSep, cs.SnapRadius())
	}
	p := PointFromCoords(1, 2, 3)
	if dist := p.Distance(cs.SnapPoint(p)); !(dist <= cs.SnapRadius()) {
		t.Errorf("NewCellIDSnapper().SnapPoint(%v) moved by %v, want <= %v", p, dist, cs.SnapRadius())
	}
}

func TestCellIDSnapperLevelToFromSnapRadius(t *testing.T) {
	f := NewCellIDSnapper()
	for level := 0; level <= MaxLevel; level++ {
		radius := f.minSnapRadiusForLevel(level)
		if got := f.levelForMaxSnapRadius(radius); got != level {
			t.Errorf("levelForMaxSnapRadius(%v) = %v, want %v", radius, got, level)
		}
		if got, want := f.levelForMaxSnapRadius(0.999*radius), min(level+1, MaxLevel); got != want {
			t.Errorf("levelForMaxSnapRadius(0.999*%v) = %v, want %v (level %d)", radius, got, want, level)
		}
	}

	if got := f.levelForMaxSnapRadius(5); got != 0 {
		t.Errorf("levelForMaxSnapRadius(5) = %v, want 0", got)
	}
	if got := f.levelForMaxSnapRadius(1e-30); got != MaxLevel {
		t.Errorf("levelForMaxSnapRadius(1e-30) = %v, want 0", got)
	}
}

func TestCellIDSnapperSnapPoint(t *testing.T) {
	for range 1 {
		for level := 0; level <= MaxLevel; level++ {
			// This checks that points are snapped to the correct level, since
			// CellID centers at different levels are always different.
			f := CellIDSnapperForLevel(level)
			p := randomCellIDForLevel(level).Point()
			if got, want := f.SnapPoint(p), p; !got.ApproxEqual(want) {
				t.Errorf("%v.SnapPoint(%v) = %v, want %v", f, p, got, want)
			}
		}
	}
}

func TestIntLatLngSnapperExponentToFromSnapRadius(t *testing.T) {
	for exp := minIntSnappingExponent; exp <= maxIntSnappingExponent; exp++ {
		sf := NewIntLatLngSnapper(exp)
		radius := sf.minSnapRadiusForExponent(exp)
		if got := sf.exponentForMaxSnapRadius(radius); got != exp {
			t.Errorf("exponentForMaxSnapRadius(%v) = %v, want %v", radius, got, exp)
		}
		if got, want := sf.exponentForMaxSnapRadius(0.999*radius), min(exp+1, maxIntSnappingExponent); got != want {
			t.Errorf("exponentForMaxSnapRadius(%v) = %v, want %v", 0.999*radius, got, want)
		}
	}
	sf := IntLatLngSnapper{}
	if got := sf.exponentForMaxSnapRadius(5); got != minIntSnappingExponent {
		t.Errorf("exponentForMaxSnapRadius(5) = %v, want %v", got, minIntSnappingExponent)
	}
	if got := sf.exponentForMaxSnapRadius(1e-30); got != maxIntSnappingExponent {
		t.Errorf("exponentForMaxSnapRadius(1e-30) = %v, want %v", got, maxIntSnappingExponent)
	}
}

// intLatLngPoint returns the point at the given integer multiples of unit.
func intLatLngPoint(lat, lng int64, unit s1.Angle) Point {
	return PointFromLatLng(LatLng{s1.Angle(lat) * unit, s1.Angle(lng) * unit})
}

func TestIntLatLngSnapperSnapPoint(t *testing.T) {
	for range 1000 {
		// Test that IntLatLngSnapper does not modify points that were
		// generated using s1.E5, s1.E6, or s1.E7. This ensures that both
		// are using bitwise-compatible conversion methods.
		p := randomPoint()
		ll := LatLngFromPoint(p)

		// SnapPoint clamps to the valid range, but 180 degrees in E5 is
		// slightly more than math.Pi.
		ll5 := LatLng{s1.Angle(ll.Lat.E5()) * s1.E5, s1.Angle(ll.Lng.E5()) * s1.E5}
		if ll5.IsValid() {
			p5 := PointFromLatLng(ll5)
			if got := NewIntLatLngSnapper(5).SnapPoint(p5); got != p5 {
				t.Errorf("NewIntLatLngSnapper(5).SnapPoint(%v) = %v, want %v", p5, got, p5)
			}
		}
		p6 := intLatLngPoint(int64(ll.Lat.E6()), int64(ll.Lng.E6()), s1.E6)
		if got := NewIntLatLngSnapper(6).SnapPoint(p6); got != p6 {
			t.Errorf("NewIntLatLngSnapper(6).SnapPoint(%v) = %v, want %v", p6, got, p6)
		}
		p7 := intLatLngPoint(int64(ll.Lat.E7()), int64(ll.Lng.E7()), s1.E7)
		if got := NewIntLatLngSnapper(7).SnapPoint(p7); got != p7 {
			t.Errorf("NewIntLatLngSnapper(7).SnapPoint(%v) = %v, want %v", p7, got, p7)
		}

		// Make sure that we're not snapping using some lower exponent.
		p7not6 := intLatLngPoint(int64(10*ll.Lat.E6()+1), int64(10*ll.Lng.E6()+1), s1.E7)
		if got := NewIntLatLngSnapper(6).SnapPoint(p7not6); p7not6 == got {
			t.Errorf("NewIntLatLngSnapper(6).SnapPoint(%v) = %v, want a different point", p7not6, got)
		}
	}
}

func TestIntLatLngSnapperSnapPointExact(t *testing.T) {
	tests := []struct {
		exponent         int
		unit             s1.Angle
		lat, lng         float64 // degrees
		wantLat, wantLng int64   // multiples of unit
	}{
		// Positive coordinates round down, negative ones away from zero.
		{exponent: 5, unit: s1.E5, lat: 23.123454, lng: -45.654326, wantLat: 2312345, wantLng: -4565433},
		{exponent: 6, unit: s1.E6, lat: 23.1234564, lng: -45.6543216, wantLat: 23123456, wantLng: -45654322},
		{exponent: 7, unit: s1.E7, lat: 23.12345674, lng: -45.65432176, wantLat: 231234567, wantLng: -456543218},
		// The example from the documentation of IntLatLngSnapper. Positive
		// coordinates round up, negative ones toward zero.
		{exponent: 6, unit: s1.E6, lat: 23.12345651, lng: -45.65432149, wantLat: 23123457, wantLng: -45654321},
		// From exponent 8 on, the multiples do not fit in an int32.
		{exponent: 8, unit: s1.Degree / 1e8, lat: 23.123456784, lng: -45.654321786, wantLat: 2312345678, wantLng: -4565432179},
		{exponent: 8, unit: s1.Degree / 1e8, lat: -89.123456784, lng: 179.123456786, wantLat: -8912345678, wantLng: 17912345679},
		{exponent: 9, unit: s1.Degree / 1e9, lat: 23.1234567894, lng: -45.6543217896, wantLat: 23123456789, wantLng: -45654321790},
		{exponent: 10, unit: s1.Degree / 1e10, lat: 23.12345678914, lng: -45.65432178916, wantLat: 231234567891, wantLng: -456543217892},
	}
	for _, test := range tests {
		p := PointFromLatLng(LatLngFromDegrees(test.lat, test.lng))
		want := intLatLngPoint(test.wantLat, test.wantLng, test.unit)
		if got := NewIntLatLngSnapper(test.exponent).SnapPoint(p); got != want {
			t.Errorf("NewIntLatLngSnapper(%d).SnapPoint(%v) = %v, want %v", test.exponent, p, got, want)
		}
	}
}

func TestIntLatLngSnapperSnapPointIdempotentAtBoundaries(t *testing.T) {
	points := []Point{
		// The poles.
		PointFromCoords(0, 0, 1),
		PointFromCoords(0, 0, -1),
		// The antimeridian.
		PointFromCoords(-1, 0, 0),
		PointFromLatLng(LatLngFromDegrees(0, 180)),
		PointFromLatLng(LatLngFromDegrees(0, -180)),
	}
	for exp := minIntSnappingExponent; exp <= maxIntSnappingExponent; exp++ {
		sf := NewIntLatLngSnapper(exp)
		for _, p := range points {
			got := sf.SnapPoint(p)
			if again := sf.SnapPoint(got); again != got {
				t.Errorf("NewIntLatLngSnapper(%d).SnapPoint(%v) = %v, want %v", exp, got, again, got)
			}
		}
	}
}

func TestIntLatLngSnapperSnapPointNoNegativeZero(t *testing.T) {
	// Both coordinates round to zero from below. Comparing points does not
	// find a negative zero, because -0.0 == +0.0.
	p := PointFromLatLng(LatLngFromDegrees(-1e-9, -1e-9))
	got := NewIntLatLngSnapper(6).SnapPoint(p)
	if math.Signbit(got.Y) || math.Signbit(got.Z) {
		t.Errorf("NewIntLatLngSnapper(6).SnapPoint(%v) = %v, want no negative zeros", p, got)
	}
}

func TestIntLatLngSnapperSnapPointWithinSnapRadius(t *testing.T) {
	for exp := minIntSnappingExponent; exp <= maxIntSnappingExponent; exp++ {
		sf := NewIntLatLngSnapper(exp)
		for range 1000 {
			p := randomPoint()
			got := sf.SnapPoint(p)
			if dist := p.Distance(got); dist > sf.SnapRadius() {
				t.Errorf("NewIntLatLngSnapper(%d).SnapPoint(%v) = %v, moved by %v, want at most %v",
					exp, p, got, dist, sf.SnapRadius())
			}
		}
	}
}

// TODO(roberts): Differences from C++:
// bunch of helper methods for these tests:
// func TestCellIdSnapFunctionMinVertexSeparationSnapRadiusRatio(t *testing.T) {
// func TestCellIdSnapFunctionMinEdgeVertexSeparationForLevel(t *testing.T) {
// func TestCellIdSnapFunctionMinEdgeVertexSeparationAtMinSnapRadius(t *testing.T) {
// func TestCellIdSnapFunctionMinEdgeVertexSeparationSnapRadiusRatio(t *testing.T) {
// func TestIntLatLngSnapFunctionMinVertexSeparationSnapRadiusRatio(t *testing.T) {
// func TestIntLatLngSnapFunctionMinEdgeVertexSeparationForLevel(t *testing.T) {
// func TestIntLatLngSnapFunctionMinEdgeVertexSeparationSnapRadiusRatio(t *testing.T) {
