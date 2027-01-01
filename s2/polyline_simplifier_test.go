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

import (
	"math"
	"math/rand"
	"testing"

	"github.com/golang/geo/s1"
)

func simplifyExtend(src, dst, target, avoid string, discOnLeft []bool, radiusDegrees float64) bool {
	radius := s1.ChordAngleFromAngle(s1.Angle(radiusDegrees) * s1.Degree)
	var s PolylineSimplifier
	s.Init(parsePoint(src))
	if target != "" {
		for _, p := range parsePoints(target) {
			s.TargetDisc(p, radius)
		}
	}
	if avoid != "" {
		for i, p := range parsePoints(avoid) {
			s.AvoidDisc(p, radius, discOnLeft[i])
		}
	}
	return s.Extend(parsePoint(dst))
}

func TestPolylineSimplifierSrc(t *testing.T) {
	p := PointFromCoords(1, 0, 0)
	s := NewPolylineSimplifier(p)
	if got := s.Src(); got != p {
		t.Errorf("NewPolylineSimplifier(%v).Src() = %v, want %v", p, got, p)
	}
}

func TestPolylineSimplifierReuse(t *testing.T) {
	var s PolylineSimplifier
	radius := s1.ChordAngleFromAngle(10 * s1.Degree)

	src1 := PointFromCoords(1, 0, 0)
	t1a, t1b, dst1 := PointFromCoords(1, 1, 0), PointFromCoords(1, 1, 0.1), PointFromCoords(1, 1, 0.4)
	s.Init(src1)
	if got := s.TargetDisc(t1a, radius); !got {
		t.Errorf("TargetDisc(%v, %v) = %v, want true", t1a, radius, got)
	}
	if got := s.TargetDisc(t1b, radius); !got {
		t.Errorf("TargetDisc(%v, %v) = %v, want true", t1b, radius, got)
	}
	if got := s.Extend(dst1); got {
		t.Errorf("Extend(%v) = %v, want false", dst1, got)
	}

	src2 := PointFromCoords(0, 1, 0)
	t2a, t2b, dst2 := PointFromCoords(1, 1, 0.3), PointFromCoords(1, 1, 0.2), PointFromCoords(1, 1, 0)
	s.Init(src2)
	if got := s.TargetDisc(t2a, radius); !got {
		t.Errorf("reused TargetDisc(%v, %v) = %v, want true", t2a, radius, got)
	}
	if got := s.TargetDisc(t2b, radius); !got {
		t.Errorf("reused TargetDisc(%v, %v) = %v, want true", t2b, radius, got)
	}
	if got := s.Extend(dst2); got {
		t.Errorf("reused Extend(%v) = %v, want false", dst2, got)
	}
}

func TestPolylineSimplifierNoConstraints(t *testing.T) {
	tests := []struct {
		src, dst string
		want     bool
	}{
		// dst == src.
		{"0:1", "0:1", true},
		// dst != src.
		{"0:1", "1:0", true},
		// (src, dst) longer than 90 degrees (not supported).
		{"0:0", "0:91", false},
	}
	for _, tc := range tests {
		if got := simplifyExtend(tc.src, tc.dst, "", "", nil, 0); got != tc.want {
			t.Errorf("simplifyExtend(src=%q, dst=%q) = %v, want %v", tc.src, tc.dst, got, tc.want)
		}
	}
}

func TestPolylineSimplifierTargetOnePoint(t *testing.T) {
	tests := []struct {
		src, dst, target string
		radiusDeg        float64
		want             bool
	}{
		// Three points on a straight line (tiny tolerance accounts for FP error).
		{"0:0", "0:2", "0:1", 1e-10, true},
		// Middle point too far away.
		{"0:0", "0:2", "1:1", 0.9, false},
		// Target disc containing the source vertex.
		{"0:0", "0:2", "0:0.1", 1.0, true},
		// Target disc containing the destination vertex.
		{"0:0", "0:2", "0:2.1", 1.0, true},
	}
	for _, tc := range tests {
		if got := simplifyExtend(tc.src, tc.dst, tc.target, "", nil, tc.radiusDeg); got != tc.want {
			t.Errorf("simplifyExtend(src=%q, dst=%q, target=%q, r=%g) = %v, want %v",
				tc.src, tc.dst, tc.target, tc.radiusDeg, got, tc.want)
		}
	}
}

func TestPolylineSimplifierAvoidOnePoint(t *testing.T) {
	tests := []struct {
		src, dst, avoid string
		discOnLeft      []bool
		radiusDeg       float64
		want            bool
	}{
		// Three points on a straight line, attempting to avoid the middle point.
		{"0:0", "0:2", "0:1", []bool{true}, 1e-10, false},
		// Middle point can be successfully avoided.
		{"0:0", "0:2", "1:1", []bool{true}, 0.9, true},
		// Middle point is on the left, but required to be on the right.
		{"0:0", "0:2", "1:1", []bool{false}, 1e-10, false},
		// Point to avoid is behind the source vertex ("discOnLeft" has no effect).
		{"0:0", "0:2", "1:-1", []bool{false}, 1.4, true},
		{"0:0", "0:2", "1:-1", []bool{true}, 1.4, true},
		{"0:0", "0:2", "-1:-1", []bool{false}, 1.4, true},
		{"0:0", "0:2", "-1:-1", []bool{true}, 1.4, true},
	}
	for _, tc := range tests {
		if got := simplifyExtend(tc.src, tc.dst, "", tc.avoid, tc.discOnLeft, tc.radiusDeg); got != tc.want {
			t.Errorf("simplifyExtend(src=%q, dst=%q, avoid=%q, discOnLeft=%v, r=%g) = %v, want %v",
				tc.src, tc.dst, tc.avoid, tc.discOnLeft, tc.radiusDeg, got, tc.want)
		}
	}
}

func TestPolylineSimplifierAvoidSeveralPoints(t *testing.T) {
	// When several discs are avoided but none are targeted, the acceptable
	// directions are not collapsed into a single interval: 3 small discs
	// spaced 120 degrees apart leave 3 ~30-degree gaps.
	const avoid = "0.01:2, 1.732:-1.01, -1.732:-0.99"
	const radius = 0.00001
	for _, dst := range []string{"0:2", "1.732:-1", "-1.732:-1"} {
		for _, tc := range []struct {
			discOnLeft []bool
			want       bool
		}{
			{[]bool{true, true, true}, true},
			{[]bool{false, false, false}, false},
		} {
			if got := simplifyExtend("0:0", dst, "", avoid, tc.discOnLeft, radius); got != tc.want {
				t.Errorf("simplifyExtend(src=%q, dst=%q, avoid=%q, discOnLeft=%v, r=%g) = %v, want %v",
					"0:0", dst, avoid, tc.discOnLeft, radius, got, tc.want)
			}
		}
	}
}

func TestPolylineSimplifierTargetAndAvoid(t *testing.T) {
	tests := []struct {
		target, avoid string
		discOnLeft    []bool
		want          bool
	}{
		// Target points ~0.7 deg away, avoid points ~1.4 deg away.
		{"2:3, 4:3, 7:8", "4:2, 7:5, 7:9", []bool{true, true, false}, true},
		// One target point is ~1.4 deg away.
		{"2:3, 4:6, 7:8", "4:2, 7:5, 7:9", []bool{true, true, false}, false},
		// One avoided point is ~0.7 deg away.
		{"2:3, 4:3, 7:8", "4:2, 6:5, 7:9", []bool{true, true, false}, false},
	}
	for _, tc := range tests {
		if got := simplifyExtend("0:0", "10:10", tc.target, tc.avoid, tc.discOnLeft, 1.0); got != tc.want {
			t.Errorf("simplifyExtend(src=%q, dst=%q, target=%q, avoid=%q, discOnLeft=%v, r=1) = %v, want %v",
				"0:0", "10:10", tc.target, tc.avoid, tc.discOnLeft, got, tc.want)
		}
	}
}

func TestPolylineSimplifierAvoidBeforeTargetFlushesDeferredRanges(t *testing.T) {
	s := NewPolylineSimplifier(parsePoint("0:0"))
	r := s1.ChordAngleFromAngle(0.5 * s1.Degree)
	avoidPt := parsePoint("1:1")
	targetPt := parsePoint("0:5")
	if got := s.AvoidDisc(avoidPt, r, true); !got {
		t.Fatalf("AvoidDisc(%v, %v, true) = %v, want true", avoidPt, r, got)
	}
	if got := s.TargetDisc(targetPt, r); !got {
		t.Fatalf("TargetDisc(%v, %v) = %v, want true", targetPt, r, got)
	}
	if dst := parsePoint("0:10"); !s.Extend(dst) {
		t.Errorf("Extend(%v) = false, want true", dst)
	}
	if dst := parsePoint("2:2"); s.Extend(dst) {
		t.Errorf("Extend(%v) = true, want false", dst)
	}
}

func TestPolylineSimplifierNegativeRadius(t *testing.T) {
	src := PointFromCoords(1, 0, 0)
	p := PointFromCoords(1, 0.1, 0)
	s := NewPolylineSimplifier(src)
	if got := s.AvoidDisc(p, s1.NegativeChordAngle, true); !got {
		t.Errorf("AvoidDisc(%v, NegativeChordAngle, true) = %v, want true", p, got)
	}
	if got := s.TargetDisc(p, s1.NegativeChordAngle); got {
		t.Errorf("TargetDisc(%v, NegativeChordAngle) = %v, want false", p, got)
	}
	if got := s.Extend(p); got {
		t.Errorf("Extend(%v) after NegativeChordAngle TargetDisc = %v, want false", p, got)
	}
}

func TestPolylineSimplifierZeroRadius(t *testing.T) {
	src := parsePoint("0:0")
	// Zero-radius TargetDisc shrinks below 0 due to conservative error bounds.
	sTarget := NewPolylineSimplifier(src)
	if got := sTarget.TargetDisc(parsePoint("0:1"), 0); got {
		t.Errorf("TargetDisc(0:1, 0) = %v, want false", got)
	}
	if got := sTarget.Extend(parsePoint("0:2")); got {
		t.Errorf("Extend(0:2) after TargetDisc(0:1, 0) = %v, want false", got)
	}

	// Zero-radius AvoidDisc avoids the exact ray and wrong side, while allowing
	// rays strictly on the requested side.
	sAvoid := NewPolylineSimplifier(src)
	if got := sAvoid.AvoidDisc(parsePoint("1:1"), 0, true); !got {
		t.Fatalf("AvoidDisc(1:1, 0, true) = %v, want true", got)
	}
	if got := sAvoid.Extend(parsePoint("0:2")); !got {
		t.Errorf("Extend(0:2) after AvoidDisc(1:1, 0, true) = %v, want true", got)
	}
	if got := sAvoid.Extend(parsePoint("2:2")); got {
		t.Errorf("Extend(2:2) after AvoidDisc(1:1, 0, true) = %v, want false", got)
	}
}

func TestPolylineSimplifierDiscContainingSrc(t *testing.T) {
	src := PointFromCoords(0, 0, 1)
	r := s1.ChordAngleFromAngle(s1.Degree)
	s := NewPolylineSimplifier(src)
	if got := s.AvoidDisc(src, r, true); got {
		t.Errorf("AvoidDisc(src, %v, true) = %v, want false", r, got)
	}
	if dst := PointFromCoords(0, 0.1, 1); s.Extend(dst) {
		t.Errorf("Extend(%v) after AvoidDisc(src) = true, want false", dst)
	}
	// TargetDisc containing src still returns false if window is already empty.
	if got := s.TargetDisc(src, r); got {
		t.Errorf("TargetDisc(src, %v) on empty window = %v, want false", r, got)
	}
}

func TestPolylineSimplifierUnsatisfiableConstraints(t *testing.T) {
	src := parsePoint("0:0")
	r := s1.ChordAngleFromAngle(1 * s1.Degree)

	// Disjoint TargetDiscs cause the second TargetDisc to return false.
	simp1 := NewPolylineSimplifier(src)
	if got := simp1.TargetDisc(parsePoint("0:10"), r); !got {
		t.Fatalf("TargetDisc(0:10, 1deg) = %v, want true", got)
	}
	if got := simp1.TargetDisc(parsePoint("10:0"), r); got {
		t.Errorf("TargetDisc(10:0, 1deg) after disjoint TargetDisc = %v, want false", got)
	}

	// AvoidDisc covering the entire remaining TargetDisc window returns false.
	simp2 := NewPolylineSimplifier(src)
	if got := simp2.TargetDisc(parsePoint("0:10"), r); !got {
		t.Fatalf("TargetDisc(0:10, 1deg) = %v, want true", got)
	}
	bigR := s1.ChordAngleFromAngle(5 * s1.Degree)
	if got := simp2.AvoidDisc(parsePoint("0:10"), bigR, true); got {
		t.Errorf("AvoidDisc(0:10, 5deg, true) covering target window = %v, want false", got)
	}
}

func TestPolylineSimplifierAntipodalDisc(t *testing.T) {
	src := PointFromCoords(1, 0, 0)
	antipode := PointFromCoords(-1, 0, 0)

	// Small antipodal disc: AvoidDisc succeeds for all directions, TargetDisc fails.
	r1 := s1.ChordAngleFromAngle(s1.Degree)
	s := NewPolylineSimplifier(src)
	if got := s.AvoidDisc(antipode, r1, true); !got {
		t.Errorf("AvoidDisc(antipode, 1deg, true) = %v, want true", got)
	}
	for _, dst := range []Point{
		PointFromCoords(1, 0.1, 0),
		PointFromCoords(1, -0.1, 0.1),
		PointFromCoords(1, 0, -0.1),
	} {
		if got := s.Extend(dst); !got {
			t.Errorf("Extend(%v) after AvoidDisc(antipode, 1deg) = %v, want true", dst, got)
		}
	}
	if got := s.TargetDisc(antipode, r1); got {
		t.Errorf("TargetDisc(antipode, 1deg) = %v, want false", got)
	}
	if dst := PointFromCoords(1, 0.1, 0); s.Extend(dst) {
		t.Errorf("Extend(%v) after TargetDisc(antipode, 1deg) = true, want false", dst)
	}

	// TargetDisc at p = -src must be conservative and monotonically
	// non-decreasing across RightChordAngle through InfChordAngle.
	radii := []struct {
		name string
		r    s1.ChordAngle
		want bool
	}{
		{"Right.Predecessor", s1.RightChordAngle.Predecessor(), false},
		{"Right", s1.RightChordAngle, false},
		{"Right.Successor", s1.RightChordAngle.Successor(), false},
		{"90.01deg", s1.ChordAngleFromAngle(90.01 * s1.Degree), true},
		{"Straight", s1.StraightChordAngle, true},
		{"Inf", s1.InfChordAngle(), true},
	}
	prevTrue := false
	for _, tc := range radii {
		st := NewPolylineSimplifier(src)
		got := st.TargetDisc(antipode, tc.r)
		if got != tc.want {
			t.Errorf("TargetDisc(-src, %s) = %v, want %v", tc.name, got, tc.want)
		}
		if prevTrue && !got {
			t.Errorf("TargetDisc(-src, %s) = false after smaller radius returned true (non-monotonic)", tc.name)
		}
		prevTrue = got
	}

	// AvoidDisc(-src, RightChordAngle, true) must conservatively return false
	// because every 90-degree ray reaches distance 90 deg from -src.
	sa := NewPolylineSimplifier(src)
	if got := sa.AvoidDisc(antipode, s1.RightChordAngle, true); got {
		t.Errorf("AvoidDisc(-src, RightChordAngle, true) = %v, want false", got)
	}
}

func TestPolylineSimplifierNearAntipodeAsymmetric(t *testing.T) {
	// Near-antipode p at 180 deg - 1e-12 rad from an asymmetric
	// src = normalize(0.3, 0.5, 0.7). direction(p) has O(dblErr/sin(a)) error,
	// so both TargetDisc and AvoidDisc must be conservative.
	src := PointFromCoords(0.3, 0.5, 0.7)
	ortho := Point{src.Cross(PointFromCoords(1, 0, 0).Vector).Normalize()}
	p := PointOnLine(src, ortho, s1.Angle(math.Pi-1e-12))

	for _, tc := range []struct {
		name      string
		r         s1.ChordAngle
		wantTarg  bool
		wantAvoid bool
	}{
		{"1deg", s1.ChordAngleFromAngle(s1.Degree), false, true},
		{"90deg-1e-13", s1.ChordAngleFromAngle(s1.Angle(math.Pi/2 - 1e-13)), false, false},
		{"Right", s1.RightChordAngle, false, false},
		{"90deg+1e-13", s1.ChordAngleFromAngle(s1.Angle(math.Pi/2 + 1e-13)), false, false},
		{"90deg+1e-5", s1.ChordAngleFromAngle(s1.Angle(math.Pi/2 + 1e-5)), true, false},
	} {
		st := NewPolylineSimplifier(src)
		if got := st.TargetDisc(p, tc.r); got != tc.wantTarg {
			t.Errorf("near-antipode TargetDisc(%s) = %v, want %v", tc.name, got, tc.wantTarg)
		}
		sa := NewPolylineSimplifier(src)
		if got := sa.AvoidDisc(p, tc.r, true); got != tc.wantAvoid {
			t.Errorf("near-antipode AvoidDisc(%s, true) = %v, want %v", tc.name, got, tc.wantAvoid)
		}
	}
}

func TestPolylineSimplifierObtuseDiscs(t *testing.T) {
	// Place src at (0,0), obtuse disc center p at (0, 120 deg) so a = 120 deg > 90 deg.
	src := parsePoint("0:0")
	p := parsePoint("0:120")

	// Case 1: a = 120 deg, r = 40 deg. True max bearing reaching the disc within
	// d <= 90 deg is acos(cos(40 deg) / sin(120 deg)) ~= 27.80 deg.
	r40 := s1.ChordAngleFromAngle(40 * s1.Degree)
	dst40 := PointFromLatLng(LatLngFromDegrees(40, 90))
	s := NewPolylineSimplifier(src)
	if got := s.TargetDisc(p, r40); !got {
		t.Fatalf("TargetDisc(0:120, 40deg) = %v, want true", got)
	}
	if got := s.Extend(dst40); got {
		t.Errorf("Extend(40:90) for obtuse TargetDisc(a=120, r=40) = %v, want false", got)
	}
	dst20 := PointFromLatLng(LatLngFromDegrees(20, 90))
	if got := s.Extend(dst20); !got {
		t.Errorf("Extend(20:90) for obtuse TargetDisc(a=120, r=40) = %v, want true", got)
	}

	// Case 2: a = 120 deg, r = 80 deg (src is outside disc, sin(r) > sin(a)).
	r80 := s1.ChordAngleFromAngle(80 * s1.Degree)
	dstAway := PointFromLatLng(LatLngFromDegrees(0, -90))
	s2 := NewPolylineSimplifier(src)
	if got := s2.TargetDisc(p, r80); !got {
		t.Fatalf("TargetDisc(0:120, 80deg) = %v, want true", got)
	}
	if got := s2.Extend(dstAway); got {
		t.Errorf("Extend(0:-90) for obtuse TargetDisc(a=120, r=80) = %v, want false", got)
	}
	s3 := NewPolylineSimplifier(src)
	if got := s3.AvoidDisc(p, r80, true); !got {
		t.Fatalf("AvoidDisc(0:120, 80deg, true) = %v, want true", got)
	}
	if got := s3.Extend(dstAway); !got {
		t.Errorf("Extend(0:-90) after AvoidDisc(a=120, r=80, true) = %v, want true", got)
	}

	// AvoidDisc with semiwidth > pi/2 (a=120 deg, r=100 deg,
	// semiwidth ~= 101.57 deg). Both sides must avoid at least semiwidth, so
	// LatLng(85, -90) (bearing 95 deg from p) must be rejected.
	r100 := s1.ChordAngleFromAngle(100 * s1.Degree)
	for _, tc := range []struct {
		discOnLeft bool
		dst        Point
		want       bool
	}{
		{true, PointFromLatLng(LatLngFromDegrees(85, -90)), false},
		{false, PointFromLatLng(LatLngFromDegrees(-85, -90)), false},
		{true, dstAway, true},
		{false, dstAway, true},
	} {
		sa := NewPolylineSimplifier(src)
		if got := sa.AvoidDisc(p, r100, tc.discOnLeft); !got {
			t.Errorf("AvoidDisc(0:120, 100deg, %v) = %v, want true", tc.discOnLeft, got)
			continue
		}
		if got := sa.Extend(tc.dst); got != tc.want {
			t.Errorf("Extend(%v) after AvoidDisc(0:120, 100deg, %v) = %v, want %v",
				tc.dst, tc.discOnLeft, got, tc.want)
		}
	}
}

func TestPolylineSimplifierObtuseTargetWithAvoidPreservesWindow(t *testing.T) {
	// Obtuse TargetDisc (a=150 deg, r=119 deg) leaves a window wider than 180 deg
	// (~331.7 deg). AvoidDisc must remain deferred while window is not narrowed
	// to less than 180 deg so valid directions behind src are preserved.
	src := parsePoint("0:0")
	pTarget := parsePoint("0:150")
	rTarget := s1.ChordAngleFromAngle(119 * s1.Degree)

	// Avoid a small disc at 0:10 with discOnLeft=true (disallows bearings in
	// [0, 90 deg] approximately). Direction 45:-90 (bearing ~135 deg from 0:150,
	// outside avoid interval and inside the ~165.8 deg target semiwidth) must
	// remain valid in both call orders.
	pAvoid := parsePoint("0:10")
	rAvoid := s1.ChordAngleFromAngle(1 * s1.Degree)
	dstValid := PointFromLatLng(LatLngFromDegrees(45, -90))
	dstBlocked := PointFromLatLng(LatLngFromDegrees(45, 45))

	// Order 1: obtuse TargetDisc followed by AvoidDisc.
	simp1 := NewPolylineSimplifier(src)
	if !simp1.TargetDisc(pTarget, rTarget) {
		t.Fatalf("TargetDisc(0:150, 119deg) = false, want true")
	}
	if !simp1.AvoidDisc(pAvoid, rAvoid, true) {
		t.Fatalf("AvoidDisc(0:10, 1deg, true) after obtuse TargetDisc = false, want true")
	}
	if !simp1.Extend(dstValid) {
		t.Errorf("TargetDisc-then-AvoidDisc Extend(%v) = false, want true", dstValid)
	}
	if simp1.Extend(dstBlocked) {
		t.Errorf("TargetDisc-then-AvoidDisc Extend(%v) = true, want false", dstBlocked)
	}

	// Order 2: deferred AvoidDisc followed by obtuse TargetDisc.
	simp2 := NewPolylineSimplifier(src)
	if !simp2.AvoidDisc(pAvoid, rAvoid, true) {
		t.Fatalf("deferred AvoidDisc(0:10, 1deg, true) = false, want true")
	}
	if !simp2.TargetDisc(pTarget, rTarget) {
		t.Fatalf("obtuse TargetDisc(0:150, 119deg) after AvoidDisc = false, want true")
	}
	if !simp2.Extend(dstValid) {
		t.Errorf("AvoidDisc-then-TargetDisc Extend(%v) = false, want true", dstValid)
	}
	if simp2.Extend(dstBlocked) {
		t.Errorf("AvoidDisc-then-TargetDisc Extend(%v) = true, want false", dstBlocked)
	}
}

func TestPolylineSimplifierMultiTargetObtuse(t *testing.T) {
	src := parsePoint("0:0")
	r115 := s1.ChordAngleFromAngle(115 * s1.Degree)
	r35 := s1.ChordAngleFromAngle(35 * s1.Degree)
	r10 := s1.ChordAngleFromAngle(10 * s1.Degree)

	pObtuseEast := parsePoint("0:150")
	pObtuseWest := parsePoint("0:-150")
	pAcuteWest := parsePoint("0:-45")

	dstWest := parsePoint("0:-90")
	dstEast := parsePoint("0:90")
	dstValidNW := parsePoint("45:-90")
	dstValidSW := parsePoint("-45:-90")
	dstNorth := parsePoint("90:0")
	dstSouth := parsePoint("-90:0")

	// 1. Obtuse then acute: excluded arc around west splits the acute window
	// into two disjoint arcs; Extend(0:-90) must be rejected while both
	// remaining arcs remain valid.
	simp1 := NewPolylineSimplifier(src)
	if !simp1.TargetDisc(pObtuseEast, r115) {
		t.Fatalf("obtuse-then-acute: TargetDisc(0:150, 115deg) = false, want true")
	}
	if !simp1.TargetDisc(pAcuteWest, r35) {
		t.Fatalf("obtuse-then-acute: TargetDisc(0:-45, 35deg) = false, want true")
	}
	if simp1.Extend(dstWest) {
		t.Errorf("obtuse-then-acute: Extend(0:-90) = true, want false")
	}
	if !simp1.Extend(dstValidNW) || !simp1.Extend(dstValidSW) {
		t.Errorf("obtuse-then-acute: Extend(±45:-90) = (%v, %v), want (true, true)",
			simp1.Extend(dstValidNW), simp1.Extend(dstValidSW))
	}

	// 2. Acute then obtuse (reverse order): identical behavior.
	simp2 := NewPolylineSimplifier(src)
	if !simp2.TargetDisc(pAcuteWest, r35) {
		t.Fatalf("acute-then-obtuse: TargetDisc(0:-45, 35deg) = false, want true")
	}
	if !simp2.TargetDisc(pObtuseEast, r115) {
		t.Fatalf("acute-then-obtuse: TargetDisc(0:150, 115deg) = false, want true")
	}
	if simp2.Extend(dstWest) {
		t.Errorf("acute-then-obtuse: Extend(0:-90) = true, want false")
	}
	if !simp2.Extend(dstValidNW) || !simp2.Extend(dstValidSW) {
		t.Errorf("acute-then-obtuse: Extend(±45:-90) = (%v, %v), want (true, true)",
			simp2.Extend(dstValidNW), simp2.Extend(dstValidSW))
	}

	// 3. Obtuse then obtuse: opposite obtuse targets exclude both east and west
	// while keeping north and south valid.
	simp3 := NewPolylineSimplifier(src)
	if !simp3.TargetDisc(pObtuseEast, r115) {
		t.Fatalf("obtuse-then-obtuse: TargetDisc(0:150, 115deg) = false, want true")
	}
	if !simp3.TargetDisc(pObtuseWest, r115) {
		t.Fatalf("obtuse-then-obtuse: TargetDisc(0:-150, 115deg) = false, want true")
	}
	if simp3.Extend(dstEast) {
		t.Errorf("obtuse-then-obtuse: Extend(0:90) = true, want false")
	}
	if simp3.Extend(dstWest) {
		t.Errorf("obtuse-then-obtuse: Extend(0:-90) = true, want false")
	}
	if !simp3.Extend(dstNorth) || !simp3.Extend(dstSouth) {
		t.Errorf("obtuse-then-obtuse: Extend(±90:0) = (%v, %v), want (true, true)",
			simp3.Extend(dstNorth), simp3.Extend(dstSouth))
	}

	// 4. Obtuse exclusion covering the entire acute window returns false in both orders.
	simp4 := NewPolylineSimplifier(src)
	if !simp4.TargetDisc(pObtuseEast, r115) {
		t.Fatalf("covered-obtuse-first: TargetDisc(0:150, 115deg) = false, want true")
	}
	if simp4.TargetDisc(pAcuteWest, r10) {
		t.Errorf("covered-obtuse-first: TargetDisc(0:-45, 10deg) = true, want false")
	}
	if simp4.Extend(dstWest) {
		t.Errorf("covered-obtuse-first: Extend(0:-90) = true, want false")
	}

	simp5 := NewPolylineSimplifier(src)
	if !simp5.TargetDisc(pAcuteWest, r10) {
		t.Fatalf("covered-acute-first: TargetDisc(0:-45, 10deg) = false, want true")
	}
	if simp5.TargetDisc(pObtuseEast, r115) {
		t.Errorf("covered-acute-first: TargetDisc(0:150, 115deg) = true, want false")
	}
	if simp5.Extend(dstWest) {
		t.Errorf("covered-acute-first: Extend(0:-90) = true, want false")
	}

	// 5. Opposite pi-length semicircles must both be deferred (never collapsing
	// to a convex hull on Intersection): Extend(0:90) and Extend(0:-90) must
	// both be rejected.
	rSemicircle := s1.ChordAngle(2.00000000000000577)
	simp6 := NewPolylineSimplifier(src)
	if !simp6.TargetDisc(parsePoint("0:120"), rSemicircle) {
		t.Fatalf("opposite-semicircles: TargetDisc(0:120, rSemicircle) = false, want true")
	}
	if !simp6.TargetDisc(parsePoint("0:-120"), rSemicircle) {
		t.Fatalf("opposite-semicircles: TargetDisc(0:-120, rSemicircle) = false, want true")
	}
	if simp6.Extend(dstEast) {
		t.Errorf("opposite-semicircles: Extend(0:90) = true, want false")
	}
	if simp6.Extend(dstWest) {
		t.Errorf("opposite-semicircles: Extend(0:-90) = true, want false")
	}

	// 6. Boundary-sharing excluded ranges and cascading applyExcludedRanges.
	// Verify all clipExcludedRange interval relationships (disjoint,
	// endpoint-touch, shared-Lo, shared-Hi, partial-overlap, strictly-interior,
	// covers-window) across both normal and inverted (+/-pi crossing) windows.
	clipCases := []struct {
		name       string
		win, excl  s1.Interval
		wantWin    s1.Interval
		wantKeep   bool
		wantShrunk bool
		wantOK     bool
	}{
		{
			name:    "disjoint",
			win:     s1.IntervalFromEndpoints(0, 1),
			excl:    s1.IntervalFromEndpoints(1.5, 2.5),
			wantWin: s1.IntervalFromEndpoints(0, 1),
			wantOK:  true,
		},
		{
			name:     "endpoint-touch-hi",
			win:      s1.IntervalFromEndpoints(0, 1),
			excl:     s1.IntervalFromEndpoints(1, 2),
			wantWin:  s1.IntervalFromEndpoints(0, 1),
			wantKeep: true,
			wantOK:   true,
		},
		{
			name:     "endpoint-touch-lo",
			win:      s1.IntervalFromEndpoints(0, 1),
			excl:     s1.IntervalFromEndpoints(-1, 0),
			wantWin:  s1.IntervalFromEndpoints(0, 1),
			wantKeep: true,
			wantOK:   true,
		},
		{
			name:       "shared-lo",
			win:        s1.IntervalFromEndpoints(0, 1),
			excl:       s1.IntervalFromEndpoints(0, 0.4),
			wantWin:    s1.IntervalFromEndpoints(0.4, 1),
			wantShrunk: true,
			wantOK:     true,
		},
		{
			name:       "shared-lo-inverted",
			win:        s1.IntervalFromEndpoints(2.5, -2.5),
			excl:       s1.IntervalFromEndpoints(2.5, 3.0),
			wantWin:    s1.IntervalFromEndpoints(3.0, -2.5),
			wantShrunk: true,
			wantOK:     true,
		},
		{
			name:       "shared-hi",
			win:        s1.IntervalFromEndpoints(0, 1),
			excl:       s1.IntervalFromEndpoints(0.6, 1),
			wantWin:    s1.IntervalFromEndpoints(0, 0.6),
			wantShrunk: true,
			wantOK:     true,
		},
		{
			name:       "shared-hi-inverted",
			win:        s1.IntervalFromEndpoints(2.5, -2.5),
			excl:       s1.IntervalFromEndpoints(3.0, -2.5),
			wantWin:    s1.IntervalFromEndpoints(2.5, 3.0),
			wantShrunk: true,
			wantOK:     true,
		},
		{
			name:       "partial-overlap-lo",
			win:        s1.IntervalFromEndpoints(0, 1),
			excl:       s1.IntervalFromEndpoints(-0.5, 0.3),
			wantWin:    s1.IntervalFromEndpoints(0.3, 1),
			wantShrunk: true,
			wantOK:     true,
		},
		{
			name:       "partial-overlap-hi",
			win:        s1.IntervalFromEndpoints(0, 1),
			excl:       s1.IntervalFromEndpoints(0.7, 1.5),
			wantWin:    s1.IntervalFromEndpoints(0, 0.7),
			wantShrunk: true,
			wantOK:     true,
		},
		{
			name:     "strictly-interior",
			win:      s1.IntervalFromEndpoints(0, 1),
			excl:     s1.IntervalFromEndpoints(0.3, 0.7),
			wantWin:  s1.IntervalFromEndpoints(0, 1),
			wantKeep: true,
			wantOK:   true,
		},
		{
			name:     "strictly-interior-inverted",
			win:      s1.IntervalFromEndpoints(2.5, -2.5),
			excl:     s1.IntervalFromEndpoints(2.8, -2.8),
			wantWin:  s1.IntervalFromEndpoints(2.5, -2.5),
			wantKeep: true,
			wantOK:   true,
		},
		{
			name:    "covers-window-exact",
			win:     s1.IntervalFromEndpoints(0, 1),
			excl:    s1.IntervalFromEndpoints(0, 1),
			wantWin: s1.EmptyInterval(),
			wantOK:  false,
		},
		{
			name:    "covers-window-strict",
			win:     s1.IntervalFromEndpoints(0, 1),
			excl:    s1.IntervalFromEndpoints(-0.5, 1.5),
			wantWin: s1.EmptyInterval(),
			wantOK:  false,
		},
	}
	for _, tc := range clipCases {
		sc := NewPolylineSimplifier(src)
		sc.window = tc.win
		gotKeep, gotShrunk, gotOK := sc.clipExcludedRange(tc.excl)
		if gotKeep != tc.wantKeep || gotShrunk != tc.wantShrunk || gotOK != tc.wantOK || sc.window != tc.wantWin {
			t.Errorf("clipExcludedRange(%s): got (keep=%v, shrunk=%v, ok=%v, win=%v), want (keep=%v, shrunk=%v, ok=%v, win=%v)",
				tc.name, gotKeep, gotShrunk, gotOK, sc.window, tc.wantKeep, tc.wantShrunk, tc.wantOK, tc.wantWin)
		}
	}

	// Endpoint-touching exclusion must remain in excludedRanges so Extend
	// rejects the exact boundary direction (0:-90 has bearing pi/2 from 0:0).
	sTouch := NewPolylineSimplifier(src)
	sTouch.window = s1.IntervalFromEndpoints(0, math.Pi/2)
	sTouch.excludedRanges = []s1.Interval{s1.IntervalFromEndpoints(math.Pi/2, math.Pi)}
	if !sTouch.applyExcludedRanges() {
		t.Fatalf("endpoint-touch applyExcludedRanges() = false, want true")
	}
	if len(sTouch.excludedRanges) != 1 {
		t.Errorf("endpoint-touch len(excludedRanges) = %d, want 1", len(sTouch.excludedRanges))
	}
	if sTouch.Extend(dstWest) {
		t.Errorf("endpoint-touch Extend(0:-90) = true, want false")
	}
	if !sTouch.Extend(dstValidNW) {
		t.Errorf("endpoint-touch Extend(45:-90) = false, want true")
	}

	// Cascading applyExcludedRanges: [0.3, 0.6] is initially strictly interior
	// to [0, 1], then [0, 0.3] clips Lo to 0.3, enabling [0.3, 0.6] to cascade
	// on pass 2 and shrink window to [0.6, 1].
	sCascade := NewPolylineSimplifier(src)
	sCascade.window = s1.IntervalFromEndpoints(0, 1)
	sCascade.excludedRanges = []s1.Interval{
		s1.IntervalFromEndpoints(0.3, 0.6),
		s1.IntervalFromEndpoints(0, 0.3),
	}
	if !sCascade.applyExcludedRanges() {
		t.Fatalf("cascading applyExcludedRanges() = false, want true")
	}
	wantCascadeWin := s1.IntervalFromEndpoints(0.6, 1)
	if sCascade.window != wantCascadeWin || len(sCascade.excludedRanges) != 0 {
		t.Errorf("cascading applyExcludedRanges: got win=%v, len(excl)=%d, want win=%v, len(excl)=0",
			sCascade.window, len(sCascade.excludedRanges), wantCascadeWin)
	}

	// Cascading to empty: three boundary-sharing exclusions partition [0, 1].
	sCascadeEmpty := NewPolylineSimplifier(src)
	sCascadeEmpty.window = s1.IntervalFromEndpoints(0, 1)
	sCascadeEmpty.excludedRanges = []s1.Interval{
		s1.IntervalFromEndpoints(0.3, 0.6),
		s1.IntervalFromEndpoints(0.6, 1),
		s1.IntervalFromEndpoints(0, 0.3),
	}
	if sCascadeEmpty.applyExcludedRanges() {
		t.Errorf("cascading-empty applyExcludedRanges() = true, want false")
	}
	if !sCascadeEmpty.window.IsEmpty() || len(sCascadeEmpty.excludedRanges) != 0 {
		t.Errorf("cascading-empty state: win=%v, len(excl)=%d, want empty",
			sCascadeEmpty.window, len(sCascadeEmpty.excludedRanges))
	}
}

func TestPolylineSimplifierNearAntipodeAvoidSide(t *testing.T) {
	// Near-antipode AvoidDisc condition (2): direction(p) has O(dblErr/sin(a))
	// error at a = pi - 3e-7, so the pi/2 side of the avoided interval must
	// include the directional error margin to reject wrong-side directions with
	// dstTan.Dot(pTan) > 0.
	src := PointFromCoords(0.3, 0.5, 0.7)
	ortho := Point{src.Cross(PointFromCoords(1, 0, 0).Vector).Normalize()}
	p := PointOnLine(src, ortho, s1.Angle(math.Pi-3e-7))
	pTan := p.Sub(src.Mul(p.Dot(src.Vector)))
	pTanDir := Point{pTan.Normalize()}
	perp := Point{src.Cross(pTanDir.Vector).Normalize()}
	r := s1.ChordAngleFromAngle(1 * s1.Degree)

	for _, discOnLeft := range []bool{true, false} {
		// perp lies to the left of (src, pTanDir), so p lies to the right of
		// (src, perp) (Sign(src, perp, p) == false) and to the left of
		// (src, -perp) (Sign(src, -perp, p) == true).
		wrongBase := perp
		if !discOnLeft {
			wrongBase = Point{perp.Mul(-1)}
		}
		sa := NewPolylineSimplifier(src)
		if !sa.AvoidDisc(p, r, discOnLeft) {
			t.Fatalf("AvoidDisc(p, 1deg, %v) = false, want true", discOnLeft)
		}
		for _, eps := range []float64{1e-12, 1e-10, 1e-9} {
			dirPt := Point{wrongBase.Add(pTanDir.Mul(eps)).Normalize()}
			dst := PointOnLine(src, dirPt, s1.Angle(0.5))
			dstTan := dst.Sub(src.Mul(dst.Dot(src.Vector)))
			if dstTan.Dot(pTan) <= 0 {
				t.Fatalf("test setup error (discOnLeft=%v, eps=%g): dstTan.Dot(pTan) = %g, want > 0",
					discOnLeft, eps, dstTan.Dot(pTan))
			}
			if Sign(src, dst, p) == discOnLeft {
				t.Fatalf("test setup error (discOnLeft=%v, eps=%g): Sign(src, dst, p) == discOnLeft",
					discOnLeft, eps)
			}
			if sa.Extend(dst) {
				t.Errorf("AvoidDisc(a=pi-3e-7, left=%v): Extend(eps=%g) = true, want false",
					discOnLeft, eps)
			}
		}
	}
}

func TestPolylineSimplifierPrecision(t *testing.T) {
	rng := rand.New(rand.NewSource(12345))
	const maxErr = s1.Angle(25 * machineEpsilon64)

	const iters = 1000
	var simplifier PolylineSimplifier
	for iter := range iters {
		src := randomPoint(rng)
		simplifier.Init(src)
		dst := PointOnLine(src, randomPoint(rng), s1.Angle(rng.Float64()))
		n := Point{src.PointCross(dst).Normalize()}

		const numDiscs = 5
		badDisc := rng.Intn(2*numDiscs) - numDiscs // [-numDiscs, numDiscs)
		for i := range numDiscs {
			f := -0.5 + 1.5*rng.Float64()
			a := Point{src.Mul(1 - f).Add(dst.Mul(f)).Normalize()}
			r := s1.Angle(rng.Float64())
			onLeft := rng.Intn(2) == 0
			dir := n
			if !onLeft {
				dir = Point{n.Mul(-1)}
			}
			x := PointOnLine(a, dir, r)
			if f < 0 {
				r = src.Distance(x)
			}
			avoid := rng.Intn(2) == 0
			growRadius := avoid == (i == badDisc)
			var ang s1.Angle
			if growRadius {
				ang = r + maxErr
			} else {
				ang = r - maxErr
			}
			radius := s1.ChordAngleFromAngle(ang)
			if avoid {
				simplifier.AvoidDisc(x, radius, onLeft)
			} else {
				simplifier.TargetDisc(x, radius)
			}
		}
		want := badDisc < 0
		if got := simplifier.Extend(dst); got != want {
			t.Fatalf("iter %d (badDisc=%d): Extend(%v) = %v, want %v", iter, badDisc, dst, got, want)
		}
	}
}

func TestPolylineSimplifierObtusePrecision(t *testing.T) {
	// Randomized stress test verifying conservative guarantees for obtuse discs
	// (a2 > RightChordAngle), including near-antipodal centers and semiwidth > pi/2.
	rng := rand.New(rand.NewSource(67890))
	const iters = 2000
	var s PolylineSimplifier

	for iter := range iters {
		src := randomPoint(rng)
		// Construct dst at distance <= 90 deg from src (half at exact 90 deg,
		// where obtuse disc constraints are tightest).
		perp := Point{src.PointCross(randomPoint(rng)).Normalize()}
		dst := perp
		if iter%2 == 1 {
			dst = PointOnLine(src, perp, s1.Angle(rng.Float64()*(math.Pi/2)))
		}
		if ChordAngleBetweenPoints(src, dst) > s1.RightChordAngle {
			continue
		}

		// Construct p at angle a in (90 deg, 180 deg] from src, with 1/4 near antipode.
		var a float64
		if iter%4 == 0 {
			exp := -14.0 + 8.0*rng.Float64()
			a = math.Pi - math.Pow(10, exp)
		} else {
			a = math.Pi/2 + (math.Pi/2)*rng.Float64()
		}
		p := PointOnLine(src, randomPoint(rng), s1.Angle(a))
		if ChordAngleBetweenPoints(src, p) <= s1.RightChordAngle {
			continue
		}

		// Choose radius near exact distance from dst to p (stressing the boundary)
		// or uniformly across [0, pi].
		var r s1.ChordAngle
		if iter%3 == 0 {
			r = ChordAngleBetweenPoints(p, dst)
			switch rng.Intn(3) {
			case 0:
				r = r.Predecessor()
			case 2:
				r = r.Successor()
			}
		} else {
			r = s1.ChordAngleFromAngle(s1.Angle(rng.Float64() * math.Pi))
		}

		// Conservatism check for single and multi-TargetDisc sequences when
		// d(src, dst) == pi/2: if TargetDisc + Extend accepts dst, every targeted
		// disc must intersect (src, dst).
		if iter%2 == 0 {
			s.Init(src)
			if s.TargetDisc(p, r) && s.Extend(dst) {
				if CompareDistance(p, dst, r) > 0 && CompareDistance(p, src, r) > 0 {
					t.Errorf("iter %d: TargetDisc(a=%.6g, r=%.6g) accepted non-intersecting dst",
						iter, a, r.Angle().Radians())
				}
			}

			// Multi-TargetDisc sequence mixing obtuse and acute discs in varied orders.
			type disc struct {
				p Point
				r s1.ChordAngle
			}
			numTargets := 2 + rng.Intn(2)
			discs := make([]disc, numTargets)
			discs[0] = disc{p: p, r: r}
			for k := 1; k < numTargets; k++ {
				var ak float64
				if rng.Intn(2) == 0 {
					ak = math.Pi/2 + (math.Pi/2)*rng.Float64()
				} else {
					ak = 1e-4 + (math.Pi/2-1e-4)*rng.Float64()
				}
				pk := PointOnLine(src, randomPoint(rng), s1.Angle(ak))
				rk := s1.ChordAngleFromAngle(s1.Angle(rng.Float64() * math.Pi))
				discs[k] = disc{p: pk, r: rk}
			}
			if iter%4 == 2 {
				discs[0], discs[1] = discs[1], discs[0]
			}
			s.Init(src)
			ok := true
			for _, d := range discs {
				if !s.TargetDisc(d.p, d.r) {
					ok = false
					break
				}
			}
			if ok && s.Extend(dst) {
				for k, d := range discs {
					if !IsDistanceLess(d.p, src, dst, d.r.Successor()) {
						t.Errorf("iter %d: multi-TargetDisc[%d] (r=%.6g) accepted non-intersecting dst",
							iter, k, d.r.Angle().Radians())
					}
				}
			}
		}

		// Conservatism check for AvoidDisc:
		// if AvoidDisc + Extend accepts dst, exact distance from p to (src, dst)
		// must be > r, and if p is strictly in front of src along dst (outside
		// the near-antipode zone), p must lie on the requested side of (src, dst).
		discOnLeft := rng.Intn(2) == 0
		s.Init(src)
		if s.AvoidDisc(p, r, discOnLeft) && s.Extend(dst) {
			if CompareDistance(p, dst, r) <= 0 || CompareDistance(p, src, r) <= 0 {
				t.Errorf("iter %d: AvoidDisc(a=%.6g, r=%.6g, left=%v) accepted intersecting dst",
					iter, a, r.Angle().Radians(), discOnLeft)
			}
			dstTan := dst.Sub(src.Mul(dst.Dot(src.Vector)))
			pTan := p.Sub(src.Mul(p.Dot(src.Vector)))
			if a < math.Pi-3e-7 && dstTan.Dot(pTan) > 0 && Sign(src, dst, p) != discOnLeft {
				t.Errorf("iter %d: AvoidDisc(a=%.6g, r=%.6g, left=%v) violated side condition",
					iter, a, r.Angle().Radians(), discOnLeft)
			}
		}
	}
}

func BenchmarkPolylineSimplifier(b *testing.B) {
	loop := RegularLoop(parsePoint("10:20"), 5*s1.Degree, 1024)
	pts := loop.Vertices()
	tol := s1.ChordAngleFromAngle(0.01 * s1.Degree)
	var s PolylineSimplifier

	b.ReportAllocs()
	for b.Loop() {
		s.Init(pts[0])
		kept := 1
		for i := 1; i < len(pts); i++ {
			if !s.Extend(pts[i]) {
				kept++
				s.Init(pts[i-1])
			}
			s.TargetDisc(pts[i], tol)
		}
		_ = kept
	}
}
