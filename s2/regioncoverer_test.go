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
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"slices"
	"testing"
)

func TestCovererRandomCells(t *testing.T) {
	rc := &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 1}

	// Test random cell ids at all levels.
	for i := range 10000 {
		id := randomCellID()
		covering := rc.Covering(Region(CellFromCellID(id)))
		if len(covering) != 1 {
			t.Errorf("Iteration %d, cell ID token %s, got covering size = %d, want covering size = 1", i, id.ToToken(), len(covering))
			// if the covering isn't len 1, the next check will panic
			break
		}
		if (covering)[0] != id {
			t.Errorf("Iteration %d, cell ID token %s, got covering = %v, want covering = %v", i, id.ToToken(), covering, id)
		}
	}
}

// checkCovering reports whether covering is a valid cover for the region.
func checkCovering(t *testing.T, rc *RegionCoverer, r Region, covering CellUnion, interior bool) {
	// Keep track of how many cells have the same rc.MinLevel ancestor.
	minLevelCells := map[CellID]int{}
	var tempCover CellUnion
	for _, ci := range covering {
		level := ci.Level()
		if level < rc.MinLevel {
			t.Errorf("CellID(%s).Level() = %d, want >= %d", ci.ToToken(), level, rc.MinLevel)
		}
		if level > rc.MaxLevel {
			t.Errorf("CellID(%s).Level() = %d, want <= %d", ci.ToToken(), level, rc.MaxLevel)
		}
		if rem := (level - rc.MinLevel) % rc.LevelMod; rem != 0 {
			t.Errorf("(CellID(%s).Level() - MinLevel) mod LevelMod = %d, want = %d", ci.ToToken(), rem, 0)
		}
		tempCover = append(tempCover, ci)
		minLevelCells[ci.Parent(rc.MinLevel)]++
	}
	if len(covering) > rc.MaxCells {
		// If the covering has more than the requested number of cells, then check
		// that the cell count cannot be reduced by using the parent of some cell.
		for ci, count := range minLevelCells {
			if count > 1 {
				t.Errorf("Min level CellID %s, count = %d, want = %d", ci.ToToken(), count, 1)
			}
		}
	}
	if interior {
		for _, ci := range covering {
			if !r.ContainsCell(CellFromCellID(ci)) {
				t.Errorf("Region(%v).ContainsCell(%v) = %t, want = %t", r, CellFromCellID(ci), false, true)
			}
		}
	} else {
		tempCover.Normalize()
		checkCoveringTight(t, r, tempCover, true, 0)
	}
}

// checkCoveringTight checks that "cover" completely covers the given region.
// If "checkTight" is true, also checks that it does not contain any cells that
// do not intersect the given region. ("id" is only used internally.)
func checkCoveringTight(t *testing.T, r Region, cover CellUnion, checkTight bool, id CellID) {
	if !id.IsValid() {
		for f := range 6 {
			checkCoveringTight(t, r, cover, checkTight, CellIDFromFace(f))
		}
		return
	}

	if !r.IntersectsCell(CellFromCellID(id)) {
		// If region does not intersect id, then neither should the covering.
		if got := cover.IntersectsCellID(id); checkTight && got {
			t.Errorf("CellUnion(%v).IntersectsCellID(%s) = %t; want = %t", cover, id.ToToken(), got, false)
		}
	} else if !cover.ContainsCellID(id) {
		// The region may intersect id, but we can't assert that the covering
		// intersects id because we may discover that the region does not actually
		// intersect upon further subdivision.  (IntersectsCell is not exact.)
		if got := r.ContainsCell(CellFromCellID(id)); got {
			t.Errorf("Region(%v).ContainsCell(%v) = %t; want = %t", r, CellFromCellID(id), got, false)
		}
		if got := id.IsLeaf(); got {
			t.Errorf("CellID(%s).IsLeaf() = %t; want = %t", id.ToToken(), got, false)
		}

		for child := id.ChildBegin(); child != id.ChildEnd(); child = child.Next() {
			checkCoveringTight(t, r, cover, checkTight, child)
		}
	}
}

func TestCovererRandomCaps(t *testing.T) {
	rc := &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 1}
	for i := range 1000 {
		rc.MinLevel = int(rand.Int31n(MaxLevel + 1))
		rc.MaxLevel = int(rand.Int31n(MaxLevel + 1))
		for rc.MinLevel > rc.MaxLevel {
			rc.MinLevel = int(rand.Int31n(MaxLevel + 1))
			rc.MaxLevel = int(rand.Int31n(MaxLevel + 1))
		}
		rc.LevelMod = int(1 + rand.Int31n(3))
		rc.MaxCells = skewedInt(10)

		maxArea := math.Min(4*math.Pi, float64(3*rc.MaxCells+1)*AvgAreaMetric.Value(rc.MinLevel))
		r := Region(randomCap(0.1*AvgAreaMetric.Value(MaxLevel), maxArea))

		covering := rc.Covering(r)
		checkCovering(t, rc, r, covering, false)
		interior := rc.InteriorCovering(r)
		checkCovering(t, rc, r, interior, true)

		// Check that Covering is deterministic.
		covering2 := rc.Covering(r)
		if !reflect.DeepEqual(covering, covering2) {
			t.Errorf("Iteration %d, got covering = %v, want covering = %v", i, covering2, covering)
		}

		// Also check Denormalize. The denormalized covering
		// may still be different and smaller than "covering" because
		// s2.RegionCoverer does not guarantee that it will not output all four
		// children of the same parent.
		covering.Denormalize(rc.MinLevel, rc.LevelMod)
		checkCovering(t, rc, r, covering, false)
	}
}

func TestRegionCovererInteriorCovering(t *testing.T) {
	// We construct the region the following way. Start with Cell of level l.
	// Remove from it one of its grandchildren (level l+2). If we then set
	//   minLevel < l + 1
	//   MaxLevel > l + 2
	//   maxCells = 3
	// the best interior covering should contain 3 children of the initial cell,
	// that were not effected by removal of a grandchild.
	const level = 12
	smallCell := cellIDFromPoint(randomPoint()).Parent(level + 2)
	largeCell := smallCell.Parent(level)

	smallCellUnion := CellUnion([]CellID{smallCell})
	largeCellUnion := CellUnion([]CellID{largeCell})
	diff := CellUnionFromDifference(largeCellUnion, smallCellUnion)

	coverer := &RegionCoverer{
		MaxCells: 3,
		MaxLevel: level + 3,
		MinLevel: level,
	}

	interior := coverer.InteriorCovering(&diff)
	if len(interior) != 3 {
		t.Fatalf("len(coverer.InteriorCovering(%v)) = %v, want 3", diff, len(interior))
	}
	for i := range 3 {
		if got, want := interior[i].Level(), level+1; got != want {
			t.Errorf("interior[%d].Level() = %v, want %v", i, got, want)
		}
	}
}

func TestRegionCovererSimpleRegionCovering(t *testing.T) {
	const MaxLevel = MaxLevel
	for range 100 {
		level := randomUniformInt(MaxLevel + 1)
		maxArea := math.Min(4*math.Pi, 1000.0*AvgAreaMetric.Value(level))
		c := randomCap(0.1*AvgAreaMetric.Value(MaxLevel), maxArea)
		covering := SimpleRegionCovering(c, c.Center(), level)
		rc := &RegionCoverer{MaxLevel: level, MinLevel: level, MaxCells: math.MaxInt32, LevelMod: 1}
		checkCovering(t, rc, c, covering, false)
	}
}

func TestRegionCovererIsCanonical(t *testing.T) {
	tests := []struct {
		cells []string
		cov   *RegionCoverer
		want  bool
	}{
		// InvalidCellID
		{cells: []string{"1/"}, cov: NewRegionCoverer(), want: true},
		{cells: []string{"invalid"}, cov: NewRegionCoverer(), want: false},
		// Unsorted
		{cells: []string{"1/1", "1/3"}, cov: NewRegionCoverer(), want: true},
		{cells: []string{"1/3", "1/1"}, cov: NewRegionCoverer(), want: false},

		// Overlapping
		{cells: []string{"1/2", "1/33"}, cov: NewRegionCoverer(), want: true},
		{cells: []string{"1/3", "1/33"}, cov: NewRegionCoverer(), want: false},

		// MinLevel
		{
			cells: []string{"1/31"},
			cov:   &RegionCoverer{MinLevel: 2, MaxLevel: 30, LevelMod: 1, MaxCells: 8},
			want:  true,
		},
		{
			cells: []string{"1/3"},
			cov:   &RegionCoverer{MinLevel: 2, MaxLevel: 30, LevelMod: 1, MaxCells: 8},
			want:  false,
		},

		// MaxLevel
		{
			cells: []string{"1/31"},
			cov:   &RegionCoverer{MinLevel: 0, MaxLevel: 2, LevelMod: 1, MaxCells: 8},
			want:  true,
		},
		{
			cells: []string{"1/312"},
			cov:   &RegionCoverer{MinLevel: 0, MaxLevel: 2, LevelMod: 1, MaxCells: 8},
			want:  false,
		},

		// LevelMod
		{
			cells: []string{"1/31"},
			cov:   &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 2, MaxCells: 8},
			want:  true,
		},
		{
			cells: []string{"1/312"},
			cov:   &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 2, MaxCells: 8},
			want:  false,
		},

		// MaxCells
		{cells: []string{"1/1", "1/3"}, cov: &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 2}, want: true},
		{cells: []string{"1/1", "1/3", "2/"}, cov: &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 2}, want: false},
		{cells: []string{"1/123", "2/1", "3/0122"}, cov: &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 2}, want: true},

		// Normalized
		// Test that no sequence of cells could be replaced by an ancestor.
		{
			cells: []string{"1/01", "1/02", "1/03", "1/10", "1/11"},
			cov:   NewRegionCoverer(),
			want:  true,
		},
		{
			cells: []string{"1/00", "1/01", "1/02", "1/03", "1/10"},
			cov:   NewRegionCoverer(),
			want:  false,
		},

		{
			cells: []string{"0/22", "1/01", "1/02", "1/03", "1/10"},
			cov:   NewRegionCoverer(),
			want:  true,
		},
		{
			cells: []string{"0/22", "1/00", "1/01", "1/02", "1/03"},
			cov:   NewRegionCoverer(),
			want:  false,
		},

		{
			cells: []string{"1/1101", "1/1102", "1/1103", "1/1110", "1/1111", "1/1112",
				"1/1113", "1/1120", "1/1121", "1/1122", "1/1123", "1/1130",
				"1/1131", "1/1132", "1/1133", "1/1200"},
			cov:  &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 2, MaxCells: 20},
			want: true,
		},
		{
			cells: []string{"1/1100", "1/1101", "1/1102", "1/1103", "1/1110", "1/1111",
				"1/1112", "1/1113", "1/1120", "1/1121", "1/1122", "1/1123",
				"1/1130", "1/1131", "1/1132", "1/1133"},
			cov:  &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 2, MaxCells: 20},
			want: false,
		},
	}
	for _, test := range tests {
		cu := makeCellUnion(test.cells...)
		if got := test.cov.IsCanonical(cu); got != test.want {
			t.Errorf("IsCanonical(%v) = %t, want %t", cu, got, test.want)
		}
	}
}

func TestRegionCovererPriorityQueue(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	randomPriorities := make([]int, 128)
	for i := range randomPriorities {
		randomPriorities[i] = rng.Intn(64) - 32
	}

	cases := []struct {
		name       string
		priorities []int
	}{
		{name: "Single", priorities: []int{-5}},
		{name: "Ascending", priorities: []int{-10, -5, -1, 0, 1, 5, 10}},
		{name: "Descending", priorities: []int{10, 5, 1, 0, -1, -5, -10}},
		{name: "AllTies", priorities: []int{7, 7, 7, 7, 7}},
		{name: "Duplicates", priorities: []int{3, -2, 3, 5, -2, 0, 5, 3}},
		{name: "Random", priorities: randomPriorities},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var pq priorityQueue
			want := slices.Clone(tc.priorities)
			slices.SortFunc(want, func(a, b int) int { return b - a })

			for _, p := range tc.priorities {
				pq.push(&candidate{priority: p})
			}
			if len(pq) != len(tc.priorities) {
				t.Fatalf("len(pq) = %d, want %d", len(pq), len(tc.priorities))
			}

			got := make([]int, 0, len(tc.priorities))
			for len(pq) > 0 {
				got = append(got, pq.pop().priority)
			}
			if !slices.Equal(got, want) {
				t.Errorf("priorityQueue.pop() for %s = %v, want %v", tc.name, got, want)
			}
		})
	}
}

func TestRegionCovererPriorityQueueResetClearsPointers(t *testing.T) {
	var pq priorityQueue
	for _, p := range []int{1, 5, 3, 2, 4} {
		pq.push(&candidate{priority: p})
	}
	backing := pq[:cap(pq)]
	pq.reset()
	if len(pq) != 0 {
		t.Errorf("len(pq) after reset = %d, want 0", len(pq))
	}
	for i, elem := range backing {
		if elem != nil {
			t.Errorf("backing[%d] after reset = %v, want nil", i, elem)
		}
	}
}

func TestRegionCovererCellUnionNormalized(t *testing.T) {
	// Verify CellUnion and InteriorCellUnion always return normalized CellUnions
	// (even when MinLevel > 0 or LevelMod > 1), while Covering and InteriorCovering
	// return canonical denormalized coverings matching the normalized union.
	regions := []struct {
		name string
		reg  Region
	}{
		{name: "CapMountainView500km", reg: CapFromCenterAngle(PointFromLatLng(LatLngFromDegrees(37.422, -122.084)), kmToAngle(500))},
		{name: "CapSydney2000km", reg: CapFromCenterAngle(PointFromLatLng(LatLngFromDegrees(-33.8688, 151.2093)), kmToAngle(2000))},
		{name: "CellLevel8", reg: CellFromCellID(cellIDFromPoint(PointFromLatLng(LatLngFromDegrees(37.422, -122.084))).Parent(8))},
		{name: "RectBayArea", reg: RectFromLatLng(LatLngFromDegrees(37.0, -122.5)).AddPoint(LatLngFromDegrees(38.0, -121.5))},
		{name: "FullCap", reg: FullCap()},
		{name: "EmptyCap", reg: EmptyCap()},
	}
	coverers := []*RegionCoverer{
		{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 8},
		{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 1},
		{MinLevel: 4, MaxLevel: 12, LevelMod: 1, MaxCells: 16},
		{MinLevel: 2, MaxLevel: 14, LevelMod: 2, MaxCells: 16},
		{MinLevel: 3, MaxLevel: 15, LevelMod: 3, MaxCells: 32},
		{MinLevel: -1, MaxLevel: 40, LevelMod: 0, MaxCells: 8},
		{MinLevel: -1, MaxLevel: 40, LevelMod: 5, MaxCells: 12},
	}

	type testCase struct {
		name string
		reg  Region
		rc   *RegionCoverer
	}
	cases := make([]testCase, 0, len(regions)*len(coverers)+1)
	for _, r := range regions {
		for _, rc := range coverers {
			cases = append(cases, testCase{name: r.name, reg: r.reg, rc: rc})
		}
	}
	// Leaf-level boundary (MinLevel == MaxLevel == MaxLevel) on a leaf cell.
	cases = append(cases, testCase{
		name: "LeafCell",
		reg:  CellFromCellID(cellIDFromPoint(PointFromLatLng(LatLngFromDegrees(37.422, -122.084)))),
		rc:   &RegionCoverer{MinLevel: MaxLevel, MaxLevel: MaxLevel, LevelMod: 1, MaxCells: 8},
	})

	for _, tc := range cases {
		cu := tc.rc.CellUnion(tc.reg)
		if !cu.IsNormalized() {
			t.Errorf("%s %+v: CellUnion = %v, want normalized", tc.name, *tc.rc, cu)
		}
		cov := tc.rc.Covering(tc.reg)
		if !tc.rc.IsCanonical(cov) {
			t.Errorf("%s %+v: Covering = %v, want canonical", tc.name, *tc.rc, cov)
		}
		denorm := append(CellUnion(nil), cu...)
		denorm.Denormalize(clamp(tc.rc.MinLevel, 0, MaxLevel), clamp(tc.rc.LevelMod, 1, 3))
		if !cov.Equal(denorm) {
			t.Errorf("%s %+v: Covering = %v, want %v", tc.name, *tc.rc, cov, denorm)
		}

		icu := tc.rc.InteriorCellUnion(tc.reg)
		if !icu.IsNormalized() {
			t.Errorf("%s %+v: InteriorCellUnion = %v, want normalized", tc.name, *tc.rc, icu)
		}
		icov := tc.rc.InteriorCovering(tc.reg)
		if !tc.rc.IsCanonical(icov) {
			t.Errorf("%s %+v: InteriorCovering = %v, want canonical", tc.name, *tc.rc, icov)
		}
		idenorm := append(CellUnion(nil), icu...)
		idenorm.Denormalize(clamp(tc.rc.MinLevel, 0, MaxLevel), clamp(tc.rc.LevelMod, 1, 3))
		if !icov.Equal(idenorm) {
			t.Errorf("%s %+v: InteriorCovering = %v, want %v", tc.name, *tc.rc, icov, idenorm)
		}
	}
}

// To run these benchmarks with blaze/bazel use:
// blaze test -c opt --test_output=all --test_arg=--test.bench=BenchmarkRegion --test_arg=--test.benchmem util/geometry/go:s2_test

const numCoveringBMRegions = 1000

func coveringBMSampleCount(size int) int {
	return min(numCoveringBMRegions, max(8, 65536/size))
}

func BenchmarkRegionCovererCoveringCap(b *testing.B) {
	benchmarkRegionCovererCovering(b, func(n int) string {
		return fmt.Sprintf("level=%d", MaxLevel-n)
	},
		func(n int) []Region {
			area := AvgAreaMetric.Value(MaxLevel - n)
			regions := make([]Region, numCoveringBMRegions)
			for i := range regions {
				regions[i] = CapFromCenterArea(randomPoint(), area)
			}
			return regions
		})
}

func BenchmarkRegionCovererCoveringCell(b *testing.B) {
	benchmarkRegionCovererCovering(b, func(n int) string {
		return fmt.Sprintf("level=%d", MaxLevel-n)
	},
		func(n int) []Region {
			level := MaxLevel - n
			regions := make([]Region, numCoveringBMRegions)
			for i := range regions {
				regions[i] = CellFromCellID(randomCellIDForLevel(level))
			}
			return regions
		})
}

func BenchmarkRegionCovererCoveringLoop(b *testing.B) {
	benchmarkRegionCovererCovering(b, func(n int) string {
		return fmt.Sprintf("edges=%d", 1<<n)
	},
		func(n int) []Region {
			size := 1 << n
			regions := make([]Region, coveringBMSampleCount(size))
			for i := range regions {
				loop := RegularLoop(randomPoint(), kmToAngle(10.0), size)
				loop.index.Build()
				regions[i] = loop
			}
			return regions
		})
}

func BenchmarkRegionCovererCoveringCellUnion(b *testing.B) {
	benchmarkRegionCovererCovering(b, func(n int) string {
		return fmt.Sprintf("cells=%d", 1<<n)
	},
		func(n int) []Region {
			size := 1 << n
			regions := make([]Region, coveringBMSampleCount(size))
			for i := range regions {
				cu := make(CellUnion, size)
				for j := range cu {
					cu[j] = randomCellIDForLevel(MaxLevel)
				}
				cu.Normalize()
				regions[i] = &cu
			}
			return regions
		})
}

// TODO(roberts): Add more benchmarking that changes the values in the coverer (min/max level, # cells).

// benchmark Covering using the supplied func to generate a slice of random Regions of
// the given type to choose from for the benchmark.
//
// e.g. Loops with [4..2^n] edges, CellUnions of 2^n random Cells, random Cells and Caps.
func benchmarkRegionCovererCovering(b *testing.B, genLabel func(n int) string, genRegions func(n int) []Region) {
	rc := &RegionCoverer{MinLevel: 0, MaxLevel: 30, LevelMod: 1, MaxCells: 8}

	// Range over a variety of region complexities.
	for n := 2; n <= 16; n++ {
		b.Run(genLabel(n),
			func(b *testing.B) {
				regions := genRegions(n)
				l := len(regions)
				b.ReportAllocs()
				i := 0
				for b.Loop() {
					rc.Covering(regions[i%l])
					i++
				}
			})
	}
}

// TODO(roberts): Differences from C++
//  func TestRegionCovererAccuracy(t *testing.T) {
//  func TestRegionCovererFastCoveringHugeFixedLevelCovering(t *testing.T) {
//  func TestRegionCovererCanonicalizeCoveringUnsortedDuplicateCells(t *testing.T) {
//  func TestRegionCovererCanonicalizeCoveringMaxLevelExceeded(t *testing.T) {
//  func TestRegionCovererCanonicalizeCoveringWrongLevelMod(t *testing.T) {
//  func TestRegionCovererCanonicalizeCoveringReplacedByParent(t *testing.T) {
//  func TestRegionCovererCanonicalizeCoveringDenormalizedCellUnion(t *testing.T) {
//  func TestRegionCovererCanonicalizeCoveringMaxCellsMergesSmallest(t *testing.T) {
//  func TestRegionCovererCanonicalizeCoveringMaxCellsMergesRepeatedly(t *testing.T) {
