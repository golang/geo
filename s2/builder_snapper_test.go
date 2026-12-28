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

func TestIntLatLngSnapperSnapPoint(t *testing.T) {
	// The example from the documentation of IntLatLngSnapper.
	p := PointFromLatLng(LatLngFromDegrees(23.12345651, -45.65432149))
	want := PointFromLatLng(LatLng{s1.Angle(23123457) * s1.E6, s1.Angle(-45654321) * s1.E6})
	if got := NewIntLatLngSnapper(6).SnapPoint(p); got != want {
		t.Errorf("NewIntLatLngSnapper(6).SnapPoint(%v) = %v, want %v", p, got, want)
	}

	for iter := 0; iter < 1000; iter++ {
		// Test that IntLatLngSnapper does not modify points that were
		// generated using s1.E5, s1.E6, or s1.E7. This ensures that both
		// are using bitwise-compatible conversion methods.
		p := randomPoint()
		ll := LatLngFromPoint(p)

		p5 := PointFromLatLng(LatLng{s1.Angle(ll.Lat.E5()) * s1.E5, s1.Angle(ll.Lng.E5()) * s1.E5})
		if got := NewIntLatLngSnapper(5).SnapPoint(p5); got != p5 {
			t.Errorf("NewIntLatLngSnapper(5).SnapPoint(%v) = %v, want %v", p5, got, p5)
		}
		p6 := PointFromLatLng(LatLng{s1.Angle(ll.Lat.E6()) * s1.E6, s1.Angle(ll.Lng.E6()) * s1.E6})
		if got := NewIntLatLngSnapper(6).SnapPoint(p6); got != p6 {
			t.Errorf("NewIntLatLngSnapper(6).SnapPoint(%v) = %v, want %v", p6, got, p6)
		}
		p7 := PointFromLatLng(LatLng{s1.Angle(ll.Lat.E7()) * s1.E7, s1.Angle(ll.Lng.E7()) * s1.E7})
		if got := NewIntLatLngSnapper(7).SnapPoint(p7); got != p7 {
			t.Errorf("NewIntLatLngSnapper(7).SnapPoint(%v) = %v, want %v", p7, got, p7)
		}

		// Make sure that we're not snapping using some lower exponent.
		p7not6 := PointFromLatLng(LatLng{s1.Angle(10*ll.Lat.E6()+1) * s1.E7, s1.Angle(10*ll.Lng.E6()+1) * s1.E7})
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
		{5, s1.E5, 23.123454, -45.654326, 2312345, -4565433},
		{6, s1.E6, 23.1234564, -45.6543216, 23123456, -45654322},
		{7, s1.E7, 23.12345674, -45.65432176, 231234567, -456543218},
		// Positive coordinates round up, negative ones toward zero.
		{6, s1.E6, 23.1234566, -45.6543214, 23123457, -45654321},
		// From exponent 8 on, the multiples do not fit in an int32.
		{8, s1.Degree / 1e8, 23.123456784, -45.654321786, 2312345678, -4565432179},
		{8, s1.Degree / 1e8, -89.123456784, 179.123456786, -8912345678, 17912345679},
		{9, s1.Degree / 1e9, 23.1234567894, -45.6543217896, 23123456789, -45654321790},
		{10, s1.Degree / 1e10, 23.12345678914, -45.65432178916, 231234567891, -456543217892},
	}
	for _, test := range tests {
		p := PointFromLatLng(LatLngFromDegrees(test.lat, test.lng))
		want := PointFromLatLng(LatLng{s1.Angle(test.wantLat) * test.unit, s1.Angle(test.wantLng) * test.unit})
		if got := NewIntLatLngSnapper(test.exponent).SnapPoint(p); got != want {
			t.Errorf("NewIntLatLngSnapper(%d).SnapPoint(%v) = %v, want %v", test.exponent, p, got, want)
		}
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
