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
	"testing"

	"github.com/golang/geo/s1"
)

func TestDistanceOrdering(t *testing.T) {
	minZero := minDistance(0).zero()
	minNeg := minDistance(0).negative()
	minInf := minDistance(0).infinity()

	if minZero != minDistance(0) {
		t.Errorf("minDistance(0).zero() = %+v, want %+v", minZero, minDistance(0))
	}
	if minNeg != minDistance(s1.NegativeChordAngle) {
		t.Errorf("minDistance(0).negative() = %+v, want %+v", minNeg, minDistance(s1.NegativeChordAngle))
	}
	if !minInf.chordAngle().IsInfinity() || minInf.findMax {
		t.Errorf("minDistance(0).infinity() = %+v, want Inf with findMax=false", minInf)
	}

	maxZero := maxDistance(0).zero()
	maxNeg := maxDistance(0).negative()
	maxInf := maxDistance(0).infinity()

	if maxZero != maxDistance(s1.StraightChordAngle) {
		t.Errorf("maxDistance(0).zero() = %+v, want %+v", maxZero, maxDistance(s1.StraightChordAngle))
	}
	if !maxNeg.chordAngle().IsInfinity() || !maxNeg.findMax {
		t.Errorf("maxDistance(0).negative() = %+v, want Inf with findMax=true", maxNeg)
	}
	if maxInf != maxDistance(s1.NegativeChordAngle) {
		t.Errorf("maxDistance(0).infinity() = %+v, want %+v", maxInf, maxDistance(s1.NegativeChordAngle))
	}

	lessTests := []struct {
		name string
		a, b distance
		want bool
	}{
		{name: "min_neg_lt_zero", a: minNeg, b: minZero, want: true},
		{name: "min_zero_lt_one", a: minZero, b: minDistance(1), want: true},
		{name: "min_one_lt_inf", a: minDistance(1), b: minInf, want: true},
		{name: "min_equal", a: minDistance(1), b: minDistance(1), want: false},
		{name: "min_greater", a: minDistance(2), b: minDistance(1), want: false},
		{name: "max_neg_lt_zero", a: maxNeg, b: maxZero, want: true},
		{name: "max_zero_lt_one", a: maxZero, b: maxDistance(1), want: true},
		{name: "max_one_lt_inf", a: maxDistance(1), b: maxInf, want: true},
		{name: "max_equal", a: maxDistance(1), b: maxDistance(1), want: false},
		{name: "max_greater", a: maxDistance(1), b: maxDistance(2), want: false},
	}
	for _, tc := range lessTests {
		if got := tc.a.less(tc.b); got != tc.want {
			t.Errorf("%s: (%+v).less(%+v) = %v, want %v", tc.name, tc.a, tc.b, got, tc.want)
		}
	}

	// Verify fromChordAngle preserves polarity.
	if got, want := minDistance(0).fromChordAngle(1.5), minDistance(1.5); got != want {
		t.Errorf("minDistance(0).fromChordAngle(1.5) = %+v, want %+v", got, want)
	}
	if got, want := maxDistance(0).fromChordAngle(1.5), maxDistance(1.5); got != want {
		t.Errorf("maxDistance(0).fromChordAngle(1.5) = %+v, want %+v", got, want)
	}

	// Verify zero-value MinDistance and MaxDistance targets report the expected polarity.
	zeroTargets := []struct {
		name        string
		target      distanceTarget
		wantFindMax bool
	}{
		{name: "MinDistanceToPointTarget", target: &MinDistanceToPointTarget{}, wantFindMax: false},
		{name: "MinDistanceToEdgeTarget", target: &MinDistanceToEdgeTarget{}, wantFindMax: false},
		{name: "MinDistanceToCellTarget", target: &MinDistanceToCellTarget{}, wantFindMax: false},
		{name: "MinDistanceToShapeIndexTarget", target: &MinDistanceToShapeIndexTarget{}, wantFindMax: false},
		{name: "MaxDistanceToPointTarget", target: &MaxDistanceToPointTarget{}, wantFindMax: true},
		{name: "MaxDistanceToEdgeTarget", target: &MaxDistanceToEdgeTarget{}, wantFindMax: true},
		{name: "MaxDistanceToCellTarget", target: &MaxDistanceToCellTarget{}, wantFindMax: true},
		{name: "MaxDistanceToShapeIndexTarget", target: &MaxDistanceToShapeIndexTarget{}, wantFindMax: true},
	}
	for _, tc := range zeroTargets {
		if got := tc.target.distance().findMax; got != tc.wantFindMax {
			t.Errorf("(&%s{}).distance().findMax = %v, want %v", tc.name, got, tc.wantFindMax)
		}
	}
}

func TestDistanceSub(t *testing.T) {
	tests := []struct {
		name  string
		d     distance
		delta distance
		want  distance
	}{
		{name: "min_sub_positive", d: minDistance(3), delta: minDistance(1), want: minDistance(2)},
		{name: "min_sub_zero", d: minDistance(2), delta: minDistance(0), want: minDistance(2)},
		{name: "min_sub_equal", d: minDistance(1.5), delta: minDistance(1.5), want: minDistance(0)},
		{name: "max_sub_adds_delta", d: maxDistance(1), delta: maxDistance(0.5), want: maxDistance(1.5)},
		{name: "max_sub_zero", d: maxDistance(2), delta: maxDistance(0), want: maxDistance(2)},
	}
	for _, tc := range tests {
		if got := tc.d.sub(tc.delta); got != tc.want {
			t.Errorf("%s: (%+v).sub(%+v) = %+v, want %+v", tc.name, tc.d, tc.delta, got, tc.want)
		}
	}
}

func TestDistanceChordAngleBound(t *testing.T) {
	tests := []struct {
		name string
		d    distance
		want s1.ChordAngle
	}{
		{name: "min_zero", d: minDistance(0), want: s1.ChordAngle(0).Expanded(s1.ChordAngle(0).MaxAngleError())},
		{name: "min_one", d: minDistance(1), want: s1.ChordAngle(1).Expanded(s1.ChordAngle(1).MaxAngleError())},
		{name: "min_straight", d: minDistance(s1.StraightChordAngle), want: s1.StraightChordAngle.Expanded(s1.StraightChordAngle.MaxAngleError())},
		{name: "max_zero", d: maxDistance(0), want: s1.StraightChordAngle},
		{name: "max_one", d: maxDistance(1), want: s1.StraightChordAngle - 1},
		{name: "max_straight", d: maxDistance(s1.StraightChordAngle), want: 0},
	}
	for _, tc := range tests {
		if got := tc.d.chordAngleBound(); got != tc.want {
			t.Errorf("%s: (%+v).chordAngleBound() = %v, want %v", tc.name, tc.d, got, tc.want)
		}
	}
}

func TestDistanceUpdateDistance(t *testing.T) {
	tests := []struct {
		name     string
		d, other distance
		wantDist distance
		wantOK   bool
	}{
		{name: "min_improves", d: minDistance(2), other: minDistance(1), wantDist: minDistance(1), wantOK: true},
		{name: "min_worse_noop", d: minDistance(1), other: minDistance(2), wantDist: minDistance(1), wantOK: false},
		{name: "min_equal_noop", d: minDistance(1), other: minDistance(1), wantDist: minDistance(1), wantOK: false},
		{name: "max_improves", d: maxDistance(1), other: maxDistance(2), wantDist: maxDistance(2), wantOK: true},
		{name: "max_worse_noop", d: maxDistance(2), other: maxDistance(1), wantDist: maxDistance(2), wantOK: false},
		{name: "max_equal_noop", d: maxDistance(2), other: maxDistance(2), wantDist: maxDistance(2), wantOK: false},
	}
	for _, tc := range tests {
		gotDist, gotOK := tc.d.updateDistance(tc.other)
		if gotDist != tc.wantDist || gotOK != tc.wantOK {
			t.Errorf("%s: (%+v).updateDistance(%+v) = (%+v, %v), want (%+v, %v)",
				tc.name, tc.d, tc.other, gotDist, gotOK, tc.wantDist, tc.wantOK)
		}
	}
}
