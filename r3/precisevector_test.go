// Copyright 2016 Google Inc. All rights reserved.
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

package r3

import (
	"math"
	"math/big"
	"testing"
)

// preciseEq compares two big.Floats and checks if the are the same.
func preciseEq(a, b *big.Float) bool {
	return a.SetPrec(MaxPrec).Cmp(b.SetPrec(MaxPrec)) == 0
}

func scalePow2(coeff float64, shift int) *big.Float {
	f := new(big.Float).SetPrec(64).SetFloat64(coeff)
	return f.SetMantExp(f, shift)
}

func TestPreciseRoundtrip(t *testing.T) {
	tests := []struct {
		v Vector
	}{
		{Vector{0, 0, 0}},
		{Vector{1, 2, 3}},
		{Vector{3, -4, 12}},
		{Vector{1, 1e-16, 1e-32}},
	}

	for _, test := range tests {
		if got, want := PreciseVectorFromVector(test.v).Vector(), test.v.Normalize(); !got.ApproxEqual(want) {
			t.Errorf("PreciseVectorFromVector(%v).Vector() = %v, want %v", test.v, got, want)
		}
	}
}

func assertExponentBounds(t *testing.T, v PreciseVector, wantMin, wantMax int) {
	t.Helper()
	var gotMin, gotMax int
	hasExp := false
	for _, c := range [3]*big.Float{v.X, v.Y, v.Z} {
		if c.Sign() == 0 || c.IsInf() {
			continue
		}
		e := c.MantExp(nil)
		if !hasExp {
			gotMin, gotMax = e, e
			hasExp = true
		} else {
			gotMin = min(gotMin, e)
			gotMax = max(gotMax, e)
		}
	}
	if !hasExp || gotMin != wantMin || gotMax != wantMax {
		t.Fatalf("(%v) exponent bounds = (%d, %d) (hasExp=%v), want (%d, %d)", v, gotMin, gotMax, hasExp, wantMin, wantMax)
	}
}

func TestPreciseVectorScaling(t *testing.T) {
	a := NewPreciseVector(1, 0, 0)
	b := NewPreciseVector(1, 2e-300, 0)
	cross := a.Cross(b) // (0, 0, 2e-300)
	cross2 := cross.Mul(cross.Z)

	huge := NewPreciseVector(1e300, 2e300, 0)
	huge2 := huge.Mul(huge.X)

	tests := []struct {
		name string
		v    PreciseVector
		want Vector
	}{
		{
			name: "cross_near_underflow",
			v:    cross2,
			want: Vector{0, 0, 1},
		},
		{
			name: "huge_squared",
			v:    huge2,
			want: Vector{1 / math.Sqrt(5), 2 / math.Sqrt(5), 0},
		},
		{
			name: "neg_extreme_small",
			v:    PreciseVector{X: scalePow2(-3, -2000), Y: scalePow2(-4, -2000), Z: precInt(0)},
			want: Vector{-0.6, -0.8, 0},
		},
		{
			name: "neg_extreme_large",
			v:    PreciseVector{X: scalePow2(-3, 2000), Y: scalePow2(4, 2000), Z: scalePow2(-12, 2000)},
			want: Vector{-3.0 / 13, 4.0 / 13, -12.0 / 13},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.v.Vector(); !got.IsUnit() || got.Sub(tc.want).Norm() > 1e-15 {
				t.Errorf("(%v).Vector() = %v, want %v", tc.v, got, tc.want)
			}
		})
	}
}

func TestPreciseVectorScalingBoundaries(t *testing.T) {
	// For {3, 4, 0}, 4*2^shift has MantExp == shift+3 and 3*2^shift has shift+2.
	tests := []struct {
		name       string
		v          PreciseVector
		want       Vector
		wantMinExp int
		wantMaxExp int
	}{
		{
			name:       "boundary_max_exp_neg451",
			v:          PreciseVector{X: scalePow2(3, -454), Y: scalePow2(4, -454), Z: precInt(0)},
			want:       Vector{0.6, 0.8, 0},
			wantMinExp: -452,
			wantMaxExp: -451,
		},
		{
			name:       "boundary_max_exp_neg450",
			v:          PreciseVector{X: scalePow2(3, -453), Y: scalePow2(4, -453), Z: precInt(0)},
			want:       Vector{0.6, 0.8, 0},
			wantMinExp: -451,
			wantMaxExp: -450,
		},
		{
			name:       "boundary_max_exp_pos450",
			v:          PreciseVector{X: scalePow2(3, 447), Y: scalePow2(4, 447), Z: precInt(0)},
			want:       Vector{0.6, 0.8, 0},
			wantMinExp: 449,
			wantMaxExp: 450,
		},
		{
			name:       "boundary_max_exp_pos451",
			v:          PreciseVector{X: scalePow2(3, 448), Y: scalePow2(4, 448), Z: precInt(0)},
			want:       Vector{0.6, 0.8, 0},
			wantMinExp: 450,
			wantMaxExp: 451,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertExponentBounds(t, tc.v, tc.wantMinExp, tc.wantMaxExp)
			if got := tc.v.Vector(); !got.IsUnit() || got.Sub(tc.want).Norm() > 1e-15 {
				t.Errorf("(%v).Vector() = %v, want %v", tc.v, got, tc.want)
			}
		})
	}
}

func TestPreciseVectorScalingExact(t *testing.T) {
	// Full 53-bit mantissa (1 + 2^-52): at shift -1023 (MantExp == -1022,
	// subnormal in float64), taking the fast path would round off the lowest
	// mantissa bit and fail exact equality.
	fullMant := math.Nextafter(1, 2)

	tests := []struct {
		name       string
		v          PreciseVector
		want       Vector
		wantMinExp int
		wantMaxExp int
	}{
		{
			name:       "wide_spread_underflowing_secondary",
			v:          PreciseVector{X: scalePow2(1, -451), Y: scalePow2(1, -1080), Z: precInt(0)},
			want:       Vector{1, math.Ldexp(1, -629), 0},
			wantMinExp: -1079,
			wantMaxExp: -450,
		},
		{
			// Exponent spread > 2^31 would overflow 32-bit int subtraction e - maxExp.
			name:       "huge_exponent_spread",
			v:          PreciseVector{X: scalePow2(1, 1<<30), Y: scalePow2(1, -(1<<30)-2), Z: precInt(0)},
			want:       Vector{1, 0, 0},
			wantMinExp: -(1 << 30) - 1,
			wantMaxExp: (1 << 30) + 1,
		},
		{
			name:       "min_exp_neg1021_fast_path",
			v:          PreciseVector{X: scalePow2(1, -451), Y: scalePow2(fullMant, -1022), Z: precInt(0)},
			want:       Vector{1, math.Ldexp(fullMant, -571), 0},
			wantMinExp: -1021,
			wantMaxExp: -450,
		},
		{
			name:       "min_exp_neg1022_scaled_path",
			v:          PreciseVector{X: scalePow2(1, -451), Y: scalePow2(fullMant, -1023), Z: precInt(0)},
			want:       Vector{1, math.Ldexp(fullMant, -572), 0},
			wantMinExp: -1022,
			wantMaxExp: -450,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertExponentBounds(t, tc.v, tc.wantMinExp, tc.wantMaxExp)
			if got := tc.v.Vector(); got != tc.want {
				t.Errorf("(%v).Vector() = %v, want %v", tc.v, got, tc.want)
			}
		})
	}
}

func TestPreciseVectorImmutability(t *testing.T) {
	a := NewPreciseVector(1, 0, 0)
	b := NewPreciseVector(1, 2e-300, 0)
	cross := a.Cross(b)
	v := cross.Mul(cross.Z)

	origX := new(big.Float).Copy(v.X)
	origY := new(big.Float).Copy(v.Y)
	origZ := new(big.Float).Copy(v.Z)

	_ = v.Vector()

	if v.X.Cmp(origX) != 0 || v.Y.Cmp(origY) != 0 || v.Z.Cmp(origZ) != 0 {
		t.Errorf("(%v).Vector() mutated receiver: got (%v, %v, %v), want (%v, %v, %v)", v, v.X, v.Y, v.Z, origX, origY, origZ)
	}
}

func TestPreciseVectorInf(t *testing.T) {
	// Inf components (pure Inf and mixed Inf + extreme finite with maxExp >= 1075)
	// must not drop Inf to 0 (which would falsely yield (1, 0, 0)).
	posInf := new(big.Float).SetPrec(64).SetInf(false)
	tests := []struct {
		name  string
		v     PreciseVector
		check func(Vector) bool
		want  string
	}{
		{
			name:  "pure_inf",
			v:     PreciseVector{X: posInf, Y: precInt(0), Z: precInt(0)},
			check: func(got Vector) bool { return math.IsNaN(got.X) && got.Y == 0 && got.Z == 0 },
			want:  "(NaN, 0, 0)",
		},
		{
			name:  "mixed_inf_large_finite",
			v:     PreciseVector{X: scalePow2(1, 2000), Y: posInf, Z: precInt(0)},
			check: func(got Vector) bool { return got.X == 0 && math.IsNaN(got.Y) && got.Z == 0 },
			want:  "(0, NaN, 0)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.v.Vector(); !tc.check(got) {
				t.Errorf("(%v).Vector() = %v, want %s", tc.v, got, tc.want)
			}
		})
	}
}

func TestPreciseIsUnit(t *testing.T) {
	const epsilon = 1e-14
	tests := []struct {
		v    PreciseVector
		want bool
	}{
		{
			v:    NewPreciseVector(0, 0, 0),
			want: false,
		},
		{
			v:    NewPreciseVector(1, 0, 0),
			want: true,
		},
		{
			v:    NewPreciseVector(0, 1, 0),
			want: true,
		},
		{
			v:    NewPreciseVector(0, 0, 1),
			want: true,
		},
		{
			v:    NewPreciseVector(1+2*epsilon, 0, 0),
			want: false,
		},
		{
			v:    NewPreciseVector(0*(1+epsilon), 0, 0),
			want: false,
		},
		{
			v:    NewPreciseVector(1, 1, 1),
			want: false,
		},
	}

	for _, test := range tests {
		if got := test.v.IsUnit(); got != test.want {
			t.Errorf("%v.IsUnit() = %v, want %v", test.v, got, test.want)
		}
	}
}

func TestPreciseNorm2(t *testing.T) {
	tests := []struct {
		v    PreciseVector
		want *big.Float
	}{
		{
			v:    NewPreciseVector(0, 0, 0),
			want: precise0,
		},
		{
			v:    NewPreciseVector(0, 1, 0),
			want: precise1,
		},
		{
			v:    NewPreciseVector(1, 1, 1),
			want: precStr("3"),
		},
		{
			v:    NewPreciseVector(1, 2, 3),
			want: precStr("14"),
		},
		{
			v:    NewPreciseVector(3, -4, 12),
			want: precStr("169"),
		},
	}

	for _, test := range tests {
		if got := test.v.Norm2(); !preciseEq(got, test.want) {
			t.Errorf("%v.Norm2() = %v, want %v", test.v, test.v.Norm2(), test.want)
		}
	}
}

func TestPreciseAdd(t *testing.T) {
	tests := []struct {
		v1, v2, want PreciseVector
	}{
		{
			v1:   NewPreciseVector(0, 0, 0),
			v2:   NewPreciseVector(0, 0, 0),
			want: NewPreciseVector(0, 0, 0),
		},
		{
			v1:   NewPreciseVector(1, 0, 0),
			v2:   NewPreciseVector(0, 0, 0),
			want: NewPreciseVector(1, 0, 0),
		},
		{
			v1:   NewPreciseVector(1, 2, 3),
			v2:   NewPreciseVector(4, 5, 7),
			want: NewPreciseVector(5, 7, 10),
		},
		{
			v1:   NewPreciseVector(1, -3, 5),
			v2:   NewPreciseVector(1, -6, -6),
			want: NewPreciseVector(2, -9, -1),
		},
	}

	for _, test := range tests {
		if got := test.v1.Add(test.v2); !got.Equal(test.want) {
			t.Errorf("%v + %v = %v, want %v", test.v1, test.v2, got, test.want)
		}
	}
}

func TestPreciseSub(t *testing.T) {
	tests := []struct {
		v1, v2, want PreciseVector
	}{
		{
			v1:   NewPreciseVector(0, 0, 0),
			v2:   NewPreciseVector(0, 0, 0),
			want: NewPreciseVector(0, 0, 0),
		},
		{
			v1:   NewPreciseVector(1, 0, 0),
			v2:   NewPreciseVector(0, 0, 0),
			want: NewPreciseVector(1, 0, 0),
		},
		{
			v1:   NewPreciseVector(1, 2, 3),
			v2:   NewPreciseVector(4, 5, 7),
			want: NewPreciseVector(-3, -3, -4),
		},
		{
			v1:   NewPreciseVector(1, -3, 5),
			v2:   NewPreciseVector(1, -6, -6),
			want: NewPreciseVector(0, 3, 11),
		},
	}

	for _, test := range tests {
		if got := test.v1.Sub(test.v2); !got.Equal(test.want) {
			t.Errorf("%v - %v = %v, want %v", test.v1, test.v2, got, test.want)
		}
	}
}

func TestPreciseMul(t *testing.T) {
	tests := []struct {
		v    PreciseVector
		f    *big.Float
		want PreciseVector
	}{
		{
			v:    NewPreciseVector(0, 0, 0),
			f:    precFloat(3),
			want: NewPreciseVector(0, 0, 0),
		},
		{
			v:    NewPreciseVector(1, 0, 0),
			f:    precFloat(1),
			want: NewPreciseVector(1, 0, 0),
		},
		{
			v:    NewPreciseVector(1, 0, 0),
			f:    precFloat(0),
			want: NewPreciseVector(0, 0, 0),
		},
		{
			v:    NewPreciseVector(1, 0, 0),
			f:    precFloat(3),
			want: NewPreciseVector(3, 0, 0),
		},
		{
			v:    NewPreciseVector(1, -3, 5),
			f:    precFloat(-1),
			want: NewPreciseVector(-1, 3, -5),
		},
		{
			v:    NewPreciseVector(1, -3, 5),
			f:    precFloat(2),
			want: NewPreciseVector(2, -6, 10),
		},
	}

	for _, test := range tests {
		if got := test.v.Mul(test.f); !got.Equal(test.want) {
			t.Errorf("%v.Mul(%v) = %v, want %v", test.v, test.f, got, test.want)
		}
	}
}

func TestPreciseMulByFloat64(t *testing.T) {
	tests := []struct {
		v    PreciseVector
		f    float64
		want PreciseVector
	}{
		{
			v:    NewPreciseVector(0, 0, 0),
			f:    3,
			want: NewPreciseVector(0, 0, 0),
		},
		{
			v:    NewPreciseVector(1, 0, 0),
			f:    1,
			want: NewPreciseVector(1, 0, 0),
		},
		{
			v:    NewPreciseVector(1, 0, 0),
			f:    0,
			want: NewPreciseVector(0, 0, 0),
		},
		{
			v:    NewPreciseVector(1, 0, 0),
			f:    3,
			want: NewPreciseVector(3, 0, 0),
		},
		{
			v:    NewPreciseVector(1, -3, 5),
			f:    -1,
			want: NewPreciseVector(-1, 3, -5),
		},
		{
			v:    NewPreciseVector(1, -3, 5),
			f:    2,
			want: NewPreciseVector(2, -6, 10),
		},
	}

	for _, test := range tests {
		if got := test.v.MulByFloat64(test.f); !got.Equal(test.want) {
			t.Errorf("%v.MulByFloat64(%v) = %v, want %v", test.v, test.f, got, test.want)
		}
	}
}

func TestPreciseDot(t *testing.T) {
	tests := []struct {
		v1, v2 PreciseVector
		want   *big.Float
	}{
		{
			// Dot with self should be 1.
			v1:   NewPreciseVector(1, 0, 0),
			v2:   NewPreciseVector(1, 0, 0),
			want: precise1,
		},
		{
			// Dot with self should be 1.
			v1:   NewPreciseVector(0, 1, 0),
			v2:   NewPreciseVector(0, 1, 0),
			want: precise1,
		},
		{
			// Dot with self should be 1.
			v1:   NewPreciseVector(0, 0, 1),
			v2:   NewPreciseVector(0, 0, 1),
			want: precise1,
		},
		{
			// Perpendicular should be 0.
			v1:   NewPreciseVector(1, 0, 0),
			v2:   NewPreciseVector(0, 1, 0),
			want: precise0,
		},
		{
			// Perpendicular should be 0.
			v1:   NewPreciseVector(1, 0, 0),
			v2:   NewPreciseVector(0, 1, 1),
			want: precise0,
		},
		{
			v1:   NewPreciseVector(1, 1, 1),
			v2:   NewPreciseVector(-1, -1, -1),
			want: precStr("-3"),
		},
	}

	for _, test := range tests {
		if got := test.v1.Dot(test.v2); !preciseEq(got, test.want) {
			t.Errorf("%v · %v = %v, want %v", test.v1, test.v2, got, test.want)
		}
		if got := test.v2.Dot(test.v1); !preciseEq(got, test.want) {
			t.Errorf("%v · %v = %v, want %v", test.v2, test.v1, got, test.want)
		}
	}
}

func TestPreciseCross(t *testing.T) {
	tests := []struct {
		v1, v2, want PreciseVector
	}{
		{
			// Cross with self should be 0.
			v1:   NewPreciseVector(1, 0, 0),
			v2:   NewPreciseVector(1, 0, 0),
			want: NewPreciseVector(0, 0, 0),
		},
		{
			// Cross with perpendicular should give the remaining axis.
			v1:   NewPreciseVector(1, 0, 0),
			v2:   NewPreciseVector(0, 1, 0),
			want: NewPreciseVector(0, 0, 1),
		},
		{
			// Cross with perpendicular should give the remaining axis.
			v1:   NewPreciseVector(0, 1, 0),
			v2:   NewPreciseVector(0, 0, 1),
			want: NewPreciseVector(1, 0, 0),
		},
		{
			// Cross with perpendicular should give the remaining axis.
			v1:   NewPreciseVector(0, 0, 1),
			v2:   NewPreciseVector(1, 0, 0),
			want: NewPreciseVector(0, 1, 0),
		},
		{
			v1:   NewPreciseVector(0, 1, 0),
			v2:   NewPreciseVector(1, 0, 0),
			want: NewPreciseVector(0, 0, -1),
		},
		{
			v1:   NewPreciseVector(1, 2, 3),
			v2:   NewPreciseVector(-4, 5, -6),
			want: NewPreciseVector(-27, -6, 13),
		},
	}

	for _, test := range tests {
		if got := test.v1.Cross(test.v2); !got.Equal(test.want) {
			t.Errorf("%v ⨯ %v = %v, want %v", test.v1, test.v2, got, test.want)
		}
	}
}

func TestPreciseIdentities(t *testing.T) {
	tests := []struct {
		v1, v2 PreciseVector
	}{
		{
			v1: NewPreciseVector(0, 0, 0),
			v2: NewPreciseVector(0, 0, 0),
		},
		{
			v1: NewPreciseVector(0, 0, 0),
			v2: NewPreciseVector(0, 1, 2),
		},
		{
			v1: NewPreciseVector(1, 0, 0),
			v2: NewPreciseVector(0, 1, 0),
		},
		{
			v1: NewPreciseVector(1, 0, 0),
			v2: NewPreciseVector(0, 1, 1),
		},
		{
			v1: NewPreciseVector(1, 1, 1),
			v2: NewPreciseVector(-1, -1, -1),
		},
		{
			v1: NewPreciseVector(1, 2, 2),
			v2: NewPreciseVector(-0.3, 0.4, -1.2),
		},
	}

	for _, test := range tests {
		c1 := test.v1.Cross(test.v2)
		c2 := test.v2.Cross(test.v1)
		d1 := test.v1.Dot(test.v2)
		d2 := test.v2.Dot(test.v1)

		// Dot commutes
		if !preciseEq(d1, d2) {
			t.Errorf("%v = %v · %v != %v · %v = %v", d1, test.v1, test.v2, test.v2, test.v1, d2)
		}
		// Cross anti-commutes
		if !c1.Equal(c2.MulByFloat64(-1.0)) {
			t.Errorf("%v = %v ⨯ %v != -(%v ⨯ %v) = -%v", c1, test.v1, test.v2, test.v2, test.v1, c2)
		}
		// Cross is orthogonal to original vectors
		if got := test.v1.Dot(c1); !preciseEq(got, precise0) {
			t.Errorf("%v · (%v ⨯ %v) = %v, want %v", test.v1, test.v1, test.v2, got, precise0)
		}
		if got := test.v2.Dot(c1); !preciseEq(got, precise0) {
			t.Errorf("%v · (%v ⨯ %v) = %v, want %v", test.v2, test.v1, test.v2, got, precise0)
		}
	}
}

func TestPreciseLargestSmallestComponents(t *testing.T) {
	tests := []struct {
		v                 PreciseVector
		largest, smallest Axis
	}{
		{
			v:        NewPreciseVector(0, 0, 0),
			largest:  ZAxis,
			smallest: ZAxis,
		},
		{
			v:        NewPreciseVector(1, 0, 0),
			largest:  XAxis,
			smallest: ZAxis,
		},
		{
			v:        NewPreciseVector(1, -1, 0),
			largest:  YAxis,
			smallest: ZAxis,
		},
		{
			v:        NewPreciseVector(-1, -1.1, -1.1),
			largest:  ZAxis,
			smallest: XAxis,
		},
		{
			v:        NewPreciseVector(0.5, -0.4, -0.5),
			largest:  ZAxis,
			smallest: YAxis,
		},
		{
			v:        NewPreciseVector(1e-15, 1e-14, 1e-13),
			largest:  ZAxis,
			smallest: XAxis,
		},
	}

	for _, test := range tests {
		if got := test.v.LargestComponent(); got != test.largest {
			t.Errorf("%v.LargestComponent() = %v, want %v", test.v, got, test.largest)
		}
		if got := test.v.SmallestComponent(); got != test.smallest {
			t.Errorf("%v.SmallestComponent() = %v, want %v", test.v, got, test.smallest)
		}
	}
}

func TestPreciseVectorIsZero(t *testing.T) {

	x := NewPreciseVector(1e20, 0, 0)
	y := NewPreciseVector(1, 0, 0)
	xy := x.Add(y)

	tests := []struct {
		have PreciseVector
		want bool
	}{
		{
			have: NewPreciseVector(0, 0, 0),
			want: true,
		},
		{
			// Test with one element being negatively signed 0.
			have: NewPreciseVector(0, -0, 0),
			want: true,
		},
		{
			// Test a non-zero value.
			have: NewPreciseVector(0, 0, 1),
			want: false,
		},
		{
			// 1e20+1-1e20 should equal 1.  Testing the case where the
			// numbers are outside the range a traditional float64 would
			// be able to handle correctly.
			have: x.Add(y).Add(x.Mul(precFloat(-1))),
			want: false,
		},
		{
			// (1e20+1) - (1e20+1) should be zero. Test the same case
			// where a non-representable double minus itself is 0.
			have: xy.Sub(xy),
			want: true,
		},
	}

	for _, test := range tests {
		if got := test.have.IsZero(); got != test.want {
			t.Errorf("%s.IsZero() = %v, want %v", test.have, got, test.want)
		}
	}
}
