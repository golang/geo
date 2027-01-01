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
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/golang/geo/s1"
)

func TestFractalGeometricProperties(t *testing.T) {
	tests := []struct {
		label     string
		minLevel  int
		maxLevel  int
		dimension float64
	}{
		{
			label:     "TriangleFractal",
			minLevel:  7,
			maxLevel:  7,
			dimension: 1.0,
		},
		{
			label:     "TriangleMultiFractal",
			minLevel:  2,
			maxLevel:  6,
			dimension: 1.0,
		},
		{
			label:     "LowDimensionFractal",
			minLevel:  4,
			maxLevel:  4,
			dimension: 1.05,
		},
		{
			label:     "SpaceFillingFractal",
			minLevel:  4,
			maxLevel:  4,
			dimension: 1.999,
		},
		{
			label:     "KochCurveFractal",
			minLevel:  7,
			maxLevel:  7,
			dimension: math.Log(4) / math.Log(3),
		},
		{
			label:     "KochCurveMultiFractal",
			minLevel:  4,
			maxLevel:  8,
			dimension: math.Log(4) / math.Log(3),
		},
		{
			label:     "CesaroFractal",
			minLevel:  7,
			maxLevel:  7,
			dimension: 1.8,
		},
		{
			label:     "CesaroMultiFractal",
			minLevel:  3,
			maxLevel:  6,
			dimension: 1.8,
		},
	}

	// Use a small nominal radius (~6km on Earth) to limit spherical distortion
	// when comparing tangent-plane geometry and fractal perimeter growth.
	const (
		nominalRadius   = 0.001 // radians
		distortionError = 1e-5
		vertexError     = 1e-14
	)

	center := PointFromLatLng(LatLngFromDegrees(20, 30))

	for _, tc := range tests {
		t.Run(tc.label, func(t *testing.T) {
			f := NewFractal(rand.New(rand.NewPCG(12345, 67890)))
			f.SetMinLevel(tc.minLevel)
			f.SetMaxLevel(tc.maxLevel)
			f.SetFractalDimension(tc.dimension)

			if got := f.MinLevel(); got != tc.minLevel {
				t.Fatalf("MinLevel() = %d, want %d", got, tc.minLevel)
			}
			if got := f.MaxLevel(); got != tc.maxLevel {
				t.Fatalf("MaxLevel() = %d, want %d", got, tc.maxLevel)
			}
			if got := f.FractalDimension(); got != tc.dimension {
				t.Fatalf("FractalDimension() = %g, want %g", got, tc.dimension)
			}

			// Verify MinRadiusFactor and MaxRadiusFactor are valid before MakeLoop.
			minFactor := f.MinRadiusFactor()
			maxFactor := f.MaxRadiusFactor()
			if minFactor <= 0 || maxFactor < 1.0 || minFactor > maxFactor {
				t.Fatalf("radius factors for dim=%g = (min=%g, max=%g), want 0 < min <= max and max >= 1", tc.dimension, minFactor, maxFactor)
			}

			loop := f.MakeLoop(center, nominalRadius)
			if err := loop.Validate(); err != nil {
				t.Fatalf("MakeLoop(min=%d, max=%d, dim=%g).Validate() = %v, want nil", tc.minLevel, tc.maxLevel, tc.dimension, err)
			}

			// For multi-level fractals, relativeError corresponds to two standard
			// deviations of the binomial stopping distribution at minLevel:
			// let n = 3*(4**minLevel) and k = maxLevel - minLevel + 1; each edge
			// stops with probability 1/k, giving relative std dev sqrt((k-1)/n).
			numLevels := tc.maxLevel - tc.minLevel + 1
			minVertices := numVerticesAtLevel(tc.minLevel)
			maxVertices := numVerticesAtLevel(tc.maxLevel)
			relativeError := 2.0 * math.Sqrt((float64(numLevels)-1.0)/float64(minVertices))

			expansionFactor := math.Pow(4, 1-1/tc.dimension)
			trianglePerim := 3 * sqrt3 * math.Tan(nominalRadius)
			minLengthSum := trianglePerim * math.Pow(expansionFactor, float64(tc.minLevel))

			expectedNumVertices := 0.0
			expectedLengthSum := 0.0
			for level := tc.minLevel; level <= tc.maxLevel; level++ {
				expectedNumVertices += float64(numVerticesAtLevel(level))
				expectedLengthSum += math.Pow(expansionFactor, float64(level))
			}
			expectedNumVertices /= float64(numLevels)
			expectedLengthSum *= trianglePerim / float64(numLevels)

			if got := loop.NumVertices(); got < minVertices || got > maxVertices {
				t.Errorf("MakeLoop(min=%d, max=%d).NumVertices() = %d, want in [%d, %d]", tc.minLevel, tc.maxLevel, got, minVertices, maxVertices)
			}
			vertexTol := relativeError * (expectedNumVertices - float64(minVertices))
			if got := float64(loop.NumVertices()); !float64Near(got, expectedNumVertices, vertexTol) {
				t.Errorf("MakeLoop(min=%d, max=%d).NumVertices() = %v, want %v (tol %v)", tc.minLevel, tc.maxLevel, got, expectedNumVertices, vertexTol)
			}

			minRadius := 2 * math.Pi
			maxRadius := 0.0
			var lengthSum s1.Angle
			for i := range loop.NumVertices() {
				r := math.Tan(center.Distance(loop.Vertex(i)).Radians())
				minRadius = math.Min(minRadius, r)
				maxRadius = math.Max(maxRadius, r)
				lengthSum += loop.Vertex(i).Distance(loop.Vertex(i + 1))
			}

			// MinRadiusFactor is exact (within vertexError) unless dimension is in (1.0, 1.09).
			wantMinR := minFactor * nominalRadius
			if tc.dimension == 1.0 || tc.dimension >= 1.09 {
				if !float64Near(minRadius, wantMinR, vertexError) {
					t.Errorf("tangent-plane minRadius(dim=%g) = %g, want %g (tol %g)", tc.dimension, minRadius, wantMinR, vertexError)
				}
			} else if minRadius < wantMinR-vertexError {
				t.Errorf("tangent-plane minRadius(dim=%g) = %g, want >= %g", tc.dimension, minRadius, wantMinR-vertexError)
			}

			wantMaxR := maxFactor * nominalRadius
			if !float64Near(maxRadius, wantMaxR, vertexError) {
				t.Errorf("tangent-plane maxRadius(dim=%g) = %g, want %g (tol %g)", tc.dimension, maxRadius, wantMaxR, vertexError)
			}

			lengthTol := relativeError*(expectedLengthSum-minLengthSum) + distortionError*lengthSum.Radians()
			if got := lengthSum.Radians(); !float64Near(got, expectedLengthSum, lengthTol) {
				t.Errorf("perimeter length(min=%d, max=%d, dim=%g) = %g, want %g (tol %g)", tc.minLevel, tc.maxLevel, tc.dimension, got, expectedLengthSum, lengthTol)
			}
		})
	}
}

func TestFractalMinRadiusFactorLowDimension(t *testing.T) {
	f := NewFractal(nil)
	for _, dim := range []float64{1.0, 1.01, 1.05, 1.085} {
		f.SetFractalDimension(dim)
		if got := f.MinRadiusFactor(); got != 0.5 {
			t.Errorf("MinRadiusFactor() for dim=%g = %g, want 0.5", dim, got)
		}
	}

	// Above the level-1 threshold (~1.085223), MinRadiusFactor equals the
	// distance from the origin to the first-level subdivision vertex:
	// sqrt(1 + 3*e*(e-1)) where e = 4^(-1/dim).
	const (
		// dim = 1.09 => e = 4^(-1/1.09) ~= 0.28031825701302365
		wantDim109 = 0.6283153703399175
		// Standard Koch curve: dim = log(4)/log(3) => e = 1/3 => 1/sqrt(3).
		wantKoch = 0.5773502691896257
	)
	for _, tc := range []struct {
		dim  float64
		want float64
	}{
		{dim: 1.09, want: wantDim109},
		{dim: math.Log(4) / math.Log(3), want: wantKoch},
	} {
		f.SetFractalDimension(tc.dim)
		if got := f.MinRadiusFactor(); !float64Near(got, tc.want, 1e-15) {
			t.Errorf("MinRadiusFactor() for dim=%g = %g, want %g", tc.dim, got, tc.want)
		}
	}
}

func TestFractalZeroValue(t *testing.T) {
	var f Fractal
	def := NewFractal(nil)

	if got, want := f.MaxLevel(), def.MaxLevel(); got != want {
		t.Errorf("zero-value MaxLevel() = %d, want %d", got, want)
	}
	if got, want := f.MinLevel(), def.MinLevel(); got != want {
		t.Errorf("zero-value MinLevel() = %d, want %d", got, want)
	}
	if got, want := f.FractalDimension(), def.FractalDimension(); got != want {
		t.Errorf("zero-value FractalDimension() = %g, want %g", got, want)
	}
	if got, want := f.MinRadiusFactor(), def.MinRadiusFactor(); !float64Near(got, want, 1e-15) {
		t.Errorf("zero-value MinRadiusFactor() = %g, want %g", got, want)
	}
	if got, want := f.MaxRadiusFactor(), def.MaxRadiusFactor(); !float64Near(got, want, 1e-15) {
		t.Errorf("zero-value MaxRadiusFactor() = %g, want %g", got, want)
	}

	center := PointFromCoords(1, 0, 0)
	loop0 := f.MakeLoop(center, 0.1)
	if err := loop0.Validate(); err != nil {
		t.Fatalf("zero-value MakeLoop().Validate() = %v, want nil", err)
	}
	if got := loop0.NumVertices(); got != 3 {
		t.Errorf("zero-value MakeLoop().NumVertices() = %d, want 3", got)
	}

	var f2 Fractal
	f2.SetMaxLevel(2)
	loop2 := f2.MakeLoop(center, 0.1)
	if err := loop2.Validate(); err != nil {
		t.Fatalf("zero-value SetMaxLevel(2).MakeLoop().Validate() = %v, want nil", err)
	}
	if got := loop2.NumVertices(); got != 48 {
		t.Errorf("zero-value SetMaxLevel(2).MakeLoop().NumVertices() = %d, want 48", got)
	}

	var f3 Fractal
	f3.SetMinLevel(1)
	f3.SetMaxLevel(3)
	loop3 := f3.MakeLoop(center, 0.1)
	if err := loop3.Validate(); err != nil {
		t.Fatalf("zero-value multi-level MakeLoop().Validate() = %v, want nil", err)
	}
	if got := loop3.NumVertices(); got < 12 || got > 192 {
		t.Errorf("zero-value SetMinLevel(1)+SetMaxLevel(3).MakeLoop().NumVertices() = %d, want in [12, 192]", got)
	}
}

func TestFractalSetLevelForApproxEdges(t *testing.T) {
	tests := []struct {
		edges     int
		wantLevel int
	}{
		{edges: -10, wantLevel: 0},
		{edges: 0, wantLevel: 0},
		{edges: 1, wantLevel: 0},
		{edges: 3, wantLevel: 0},
		{edges: 12, wantLevel: 1},
		{edges: 48, wantLevel: 2},
		{edges: 3072, wantLevel: 5},
	}

	f := NewFractal(nil)
	for _, tc := range tests {
		f.SetLevelForApproxMaxEdges(tc.edges)
		if got := f.MaxLevel(); got != tc.wantLevel {
			t.Errorf("SetLevelForApproxMaxEdges(%d) -> MaxLevel() = %d, want %d", tc.edges, got, tc.wantLevel)
		}
		f.SetLevelForApproxMinEdges(tc.edges)
		if got := f.MinLevel(); got != tc.wantLevel {
			t.Errorf("SetLevelForApproxMinEdges(%d) -> MinLevel() = %d, want %d", tc.edges, got, tc.wantLevel)
		}
	}
}

func TestFractalMakeLoopForFrame(t *testing.T) {
	f := NewFractal(nil)
	// Non-identity right-handed orthonormal frame: x=(0,1,0), y=(0,0,1), z=(1,0,0).
	xAxis := PointFromCoords(0, 1, 0)
	yAxis := PointFromCoords(0, 0, 1)
	zAxis := PointFromCoords(1, 0, 0)

	loop := f.MakeLoopForFrame(xAxis, yAxis, zAxis, 0.1)
	if err := loop.Validate(); err != nil {
		t.Fatalf("MakeLoopForFrame().Validate() = %v, want nil", err)
	}
	if got := loop.NumVertices(); got != 3 {
		t.Errorf("MakeLoopForFrame() at default level NumVertices() = %d, want 3", got)
	}
	// First vertex is at (r, 0, 1) in the local frame -> positive xAxis & zAxis, zero yAxis.
	v0 := loop.Vertex(0)
	if v0.Dot(zAxis.Vector) <= 0 || v0.Dot(xAxis.Vector) <= 0 || math.Abs(v0.Dot(yAxis.Vector)) > 1e-12 {
		t.Errorf("MakeLoopForFrame().Vertex(0) = %v (dots x=%g, y=%g, z=%g), want x>0, y~=0, z>0",
			v0, v0.Dot(xAxis.Vector), v0.Dot(yAxis.Vector), v0.Dot(zAxis.Vector))
	}
}

func TestFractalLevelClamping(t *testing.T) {
	f := NewFractal(nil)
	if got := f.MaxLevel(); got != 0 {
		t.Errorf("default MaxLevel() = %d, want 0", got)
	}
	if got := f.MinLevel(); got != -1 {
		t.Errorf("default MinLevel() = %d, want -1", got)
	}

	f.SetMinLevel(-5)
	if got := f.MinLevel(); got != -1 {
		t.Errorf("SetMinLevel(-5) -> MinLevel() = %d, want -1", got)
	}
	f.SetMaxLevel(-2)
	if got := f.MaxLevel(); got != 0 {
		t.Errorf("SetMaxLevel(-2) -> MaxLevel() = %d, want 0", got)
	}

	// Setting MinLevel above MaxLevel clamps the effective minimum to MaxLevel.
	f.SetMinLevel(5)
	f.SetMaxLevel(2)
	if got := f.MakeLoop(PointFromCoords(0, 1, 0), 0.1).NumVertices(); got != 48 {
		t.Errorf("MakeLoop(min=5, max=2).NumVertices() = %d, want 48", got)
	}
}

func TestFractalDeterminism(t *testing.T) {
	makeSeeded := func(seed1, seed2 uint64) *Loop {
		f := NewFractal(rand.New(rand.NewPCG(seed1, seed2)))
		f.SetMinLevel(1)
		f.SetMaxLevel(4)
		return f.MakeLoop(PointFromCoords(0, 0, 1), 0.1)
	}

	l1 := makeSeeded(777, 888)
	l2 := makeSeeded(777, 888)
	if l1.NumVertices() != l2.NumVertices() {
		t.Fatalf("seeded MakeLoop().NumVertices() = %d, want %d", l1.NumVertices(), l2.NumVertices())
	}
	for i := range l1.NumVertices() {
		if l1.Vertex(i) != l2.Vertex(i) {
			t.Fatalf("seeded MakeLoop().Vertex(%d) = %v, want %v", i, l1.Vertex(i), l2.Vertex(i))
		}
	}
}

func TestFractalSetDimensionPanic(t *testing.T) {
	for _, bad := range []float64{0.99, 0.0, -1.0, 2.0, 2.5, math.NaN(), math.Inf(1), math.Inf(-1)} {
		func() {
			defer func() {
				if r := recover(); r == nil {
					t.Errorf("SetFractalDimension(%g) did not panic, want panic", bad)
				}
			}()
			NewFractal(nil).SetFractalDimension(bad)
		}()
	}
}

func BenchmarkFractalMakeLoop(b *testing.B) {
	center := PointFromLatLng(LatLngFromDegrees(10, 20))
	f := NewFractal(rand.New(rand.NewPCG(1, 2)))
	f.SetLevelForApproxMaxEdges(3072)
	b.ReportAllocs()
	for b.Loop() {
		loop := f.MakeLoop(center, 0.1)
		if loop.NumVertices() == 0 {
			b.Fatal("empty loop")
		}
	}
}

func numVerticesAtLevel(level int) int {
	if level < 0 || level > 14 {
		panic(fmt.Sprintf("level %d out of range for fractal tests", level))
	}
	return 3 * (1 << (2 * uint(level))) // 3*(4**level)
}
