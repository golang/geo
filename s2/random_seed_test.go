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
	"math/rand"
	"testing"

	"github.com/golang/geo/s1"
)

func TestResolveRandomSeed(t *testing.T) {
	tests := []struct {
		name     string
		flagSeed int64
		nowNano  int64
		want     int64
	}{
		{name: "explicit positive", flagSeed: 12345, nowNano: 99999, want: 12345},
		{name: "explicit negative", flagSeed: -42, nowNano: 99999, want: -42},
		{name: "auto non-zero", flagSeed: 0, nowNano: 1700000000, want: 1700000000},
		{name: "auto zero fallback", flagSeed: 0, nowNano: 0, want: 1},
	}
	for _, tc := range tests {
		if got := resolveRandomSeed(tc.flagSeed, tc.nowNano); got != tc.want {
			t.Errorf("%s: resolveRandomSeed(%d, %d) = %d, want %d", tc.name, tc.flagSeed, tc.nowNano, got, tc.want)
		}
	}
}

func TestRandomSeedInitialized(t *testing.T) {
	if activeSeed == 0 {
		t.Errorf("activeSeed = %d, want non-zero", activeSeed)
	}
	if *s2RandomSeed != 0 && activeSeed != *s2RandomSeed {
		t.Errorf("activeSeed = %d, want %d (from --s2_random_seed)", activeSeed, *s2RandomSeed)
	}
	if random == nil {
		t.Errorf("random = nil, want non-nil")
	}
}

func TestRandomHelpersNilRNGFallback(t *testing.T) {
	savedRandom := random
	defer func() { random = savedRandom }()

	// Seed package-level random identically before each pair of calls to verify
	// passing a nil *rand.Rand element falls back to package-level random.
	const seed = 424242

	random = rand.New(rand.NewSource(seed))
	wantBits := randomBits(16)
	random = rand.New(rand.NewSource(seed))
	if got := randomBits(16, nil); got != wantBits {
		t.Errorf("randomBits(16, nil) = %d, want %d", got, wantBits)
	}

	random = rand.New(rand.NewSource(seed))
	wantU64 := randomUint64()
	random = rand.New(rand.NewSource(seed))
	if got := randomUint64(nil); got != wantU64 {
		t.Errorf("randomUint64(nil) = %d, want %d", got, wantU64)
	}

	random = rand.New(rand.NewSource(seed))
	wantSkew := skewedInt(10)
	random = rand.New(rand.NewSource(seed))
	if got := skewedInt(10, nil); got != wantSkew {
		t.Errorf("skewedInt(10, nil) = %d, want %d", got, wantSkew)
	}

	frame := getFrame(parsePoint("0:0"))
	random = rand.New(rand.NewSource(seed))
	fWant := newFractal()
	fWant.setLevelForApproxMinEdges(12)
	fWant.setLevelForApproxMaxEdges(192)
	wantLoop := fWant.makeLoop(&frame, s1.Angle(5)*s1.Degree)

	random = rand.New(rand.NewSource(seed))
	fGot := newFractal(nil)
	fGot.setLevelForApproxMinEdges(12)
	fGot.setLevelForApproxMaxEdges(192)
	if gotLoop := fGot.makeLoop(&frame, s1.Angle(5)*s1.Degree); !gotLoop.Equal(wantLoop) {
		t.Errorf("newFractal(nil).makeLoop().Equal(wantLoop) = false, want true (seed %d; got %d vertices, want %d)",
			seed, gotLoop.NumVertices(), wantLoop.NumVertices())
	}
}

func TestRandomHelpersExplicitRNGForwarding(t *testing.T) {
	// Set package-level random to nil so any unforwarded helper call panics immediately.
	savedRandom := random
	random = nil
	defer func() { random = savedRandom }()

	const seed = 98765
	a1 := rand.New(rand.NewSource(seed))
	a2 := rand.New(rand.NewSource(seed))

	p := PointFromCoords(1, 0, 0)
	q := PointFromCoords(0, 1, 0)
	rect := RectFromLatLng(LatLngFromDegrees(-10, -20)).AddPoint(LatLngFromDegrees(10, 20))
	capRegion := CapFromCenterAngle(parsePoint("0:0"), s1.Angle(10)*s1.Degree)

	for i := range 50 {
		if got, want := randomCellID(a1), randomCellID(a2); got != want {
			t.Errorf("iter %d: randomCellID(rng) = %v, want %v", i, got, want)
		}
		if got, want := randomFrame(a1), randomFrame(a2); *got != *want {
			t.Errorf("iter %d: randomFrame(rng) = %v, want %v", i, *got, *want)
		}
		if got, want := perturbedCornerOrMidpoint(p, q, a1), perturbedCornerOrMidpoint(p, q, a2); got != want {
			t.Errorf("iter %d: perturbedCornerOrMidpoint(%v, %v, rng) = %v, want %v", i, p, q, got, want)
		}
		if got, want := skewedInt(12, a1), skewedInt(12, a2); got != want {
			t.Errorf("iter %d: skewedInt(12, rng) = %d, want %d", i, got, want)
		}
		if got, want := randomCap(0.01, 1.0, a1), randomCap(0.01, 1.0, a2); got != want {
			t.Errorf("iter %d: randomCap(0.01, 1.0, rng) = %v, want %v", i, got, want)
		}
		if got, want := randomCellUnion(5, a1), randomCellUnion(5, a2); !got.Equal(want) {
			t.Errorf("iter %d: randomCellUnion(5, rng) = %v, want %v", i, got, want)
		}
		if got, want := samplePointFromRect(rect, a1), samplePointFromRect(rect, a2); got != want {
			t.Errorf("iter %d: samplePointFromRect(%v, rng) = %v, want %v", i, rect, got, want)
		}
		if got, want := samplePointFromCap(capRegion, a1), samplePointFromCap(capRegion, a2); got != want {
			t.Errorf("iter %d: samplePointFromCap(%v, rng) = %v, want %v", i, capRegion, got, want)
		}
		if got, want := perturbATowardsB(p, q, a1), perturbATowardsB(p, q, a2); got != want {
			t.Errorf("iter %d: perturbATowardsB(%v, %v, rng) = %v, want %v", i, p, q, got, want)
		}
	}

	// Set minLevel < maxLevel so fractal subdivision branches on f.rng.
	frame := getFrame(parsePoint("0:0"))
	f1 := newFractal(a1)
	f1.setLevelForApproxMinEdges(12)
	f1.setLevelForApproxMaxEdges(192)
	f2 := newFractal(a2)
	f2.setLevelForApproxMinEdges(12)
	f2.setLevelForApproxMaxEdges(192)
	gotLoop := f1.makeLoop(&frame, s1.Angle(5)*s1.Degree)
	wantLoop := f2.makeLoop(&frame, s1.Angle(5)*s1.Degree)
	if !gotLoop.Equal(wantLoop) {
		t.Errorf("newFractal(seed %d).makeLoop().Equal(wantLoop) = false, want true (got %d vertices, want %d)",
			seed, gotLoop.NumVertices(), wantLoop.NumVertices())
	}

	// Verify a different seed produces a distinct multi-level fractal.
	f3 := newFractal(rand.New(rand.NewSource(11111)))
	f3.setLevelForApproxMinEdges(12)
	f3.setLevelForApproxMaxEdges(192)
	otherLoop := f3.makeLoop(&frame, s1.Angle(5)*s1.Degree)
	if gotLoop.Equal(otherLoop) {
		t.Errorf("newFractal(seed 11111).makeLoop() equaled seed %d loop, want distinct loops", seed)
	}
}
