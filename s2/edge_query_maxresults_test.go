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
	"math/rand"
	"testing"

	"github.com/golang/geo/s1"
)

func checkEdgeQueryResults(got, want []EdgeQueryResult) error {
	if len(got) != len(want) {
		return fmt.Errorf("len = %d, want %d", len(got), len(want))
	}
	if len(got) == 0 {
		return nil
	}
	seen := make(map[ShapeEdgeID]struct{}, len(got))
	boundaryDist := want[len(want)-1].Distance()
	for i := range got {
		if i > 0 && !got[i-1].Less(got[i]) {
			return fmt.Errorf("results not strictly sorted at index %d: %+v >= %+v", i, got[i-1], got[i])
		}
		id := ShapeEdgeID{got[i].ShapeID(), got[i].EdgeID()}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("duplicate result %+v", id)
		}
		seen[id] = struct{}{}
		if got[i].Distance() != want[i].Distance() {
			return fmt.Errorf("result[%d].Distance() = %v, want %v (got %+v, want %+v)",
				i, got[i].Distance(), want[i].Distance(), got[i], want[i])
		}
		if got[i].Distance() != boundaryDist && got[i] != want[i] {
			return fmt.Errorf("result[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	return nil
}

func checkEdgeQueryMaxErrorBound(got, truthAll []EdgeQueryResult, maxResults int, maxError s1.ChordAngle, target distanceTarget) error {
	wantLen := min(maxResults, len(truthAll))
	if len(got) != wantLen {
		return fmt.Errorf("len = %d, want %d", len(got), wantLen)
	}
	if len(got) == 0 {
		return nil
	}
	truthByID := make(map[ShapeEdgeID]EdgeQueryResult, len(truthAll))
	for _, r := range truthAll {
		truthByID[ShapeEdgeID{r.ShapeID(), r.EdgeID()}] = r
	}
	gotIDs := make(map[ShapeEdgeID]struct{}, len(got))
	for i, r := range got {
		if i > 0 && !got[i-1].Less(r) {
			return fmt.Errorf("results not strictly sorted at index %d: %+v >= %+v", i, got[i-1], r)
		}
		id := ShapeEdgeID{r.ShapeID(), r.EdgeID()}
		if _, dup := gotIDs[id]; dup {
			return fmt.Errorf("duplicate result %+v", id)
		}
		gotIDs[id] = struct{}{}
		truth, ok := truthByID[id]
		if !ok {
			return fmt.Errorf("result[%d] = %+v not present in brute-force truth", i, r)
		}
		if r.Distance() != truth.Distance() {
			return fmt.Errorf("result[%d].Distance() = %v, want %v", i, r.Distance(), truth.Distance())
		}
	}

	// Any edge strictly better than the worst returned result by more than
	// maxError must have been included in got.
	delta := target.distance().fromChordAngle(maxError)
	threshold := got[len(got)-1].distance.sub(delta)
	for i, truth := range truthAll {
		if truth.distance.less(threshold) {
			id := ShapeEdgeID{truth.ShapeID(), truth.EdgeID()}
			if _, ok := gotIDs[id]; !ok {
				return fmt.Errorf("missed edge truth[%d] = %+v strictly better than threshold %+v (worst got=%+v, maxError=%v)",
					i, truth, threshold, got[len(got)-1], maxError)
			}
		}
	}
	return nil
}

func makeMaxResultsFractalIndex(approxEdges int, center Point, radius s1.Angle, rng *rand.Rand) *ShapeIndex {
	index := NewShapeIndex()
	f := newFractal()
	f.setLevelForApproxMaxEdges(approxEdges)
	index.Add(f.makeLoop(randomFrameAtPoint(center, rng), radius))
	index.Build()
	return index
}

func TestEdgeQueryMaxResultsMatchesBruteForce(t *testing.T) {
	// Build a multi-shape index with a fractal loop (~768 edges) plus overlapping
	// concentric polygons so both interior hits and multi-cell spanning edges are exercised.
	center := PointFromLatLng(LatLngFromDegrees(10, 20))
	radius := 5 * s1.Degree
	rng := rand.New(rand.NewSource(42))

	index := NewShapeIndex()
	f := newFractal()
	f.setLevelForApproxMaxEdges(768)
	index.Add(f.makeLoop(randomFrameAtPoint(center, rng), radius))
	for i := range 6 {
		r := s1.Angle(float64(i+1)) * s1.Degree
		index.Add(PolygonFromLoops([]*Loop{RegularLoop(center, r, 32)}))
	}
	index.Build()

	pts := make([]Point, 10)
	pts[0] = center // Contained in all 6 polygons.
	for i := 1; i < len(pts); i++ {
		pts[i] = samplePointFromCap(CapFromCenterAngle(center, 2*radius), rng)
	}

	kValues := []int{
		math.MinInt, -1, 0,
		1, 2, 5, 10,
		topKSliceThreshold - 1, topKSliceThreshold, topKSliceThreshold + 1,
		100, 200, 1500,
		maxQueryResults - 1, maxQueryResults, math.MaxInt,
	}
	if math.MaxInt > maxQueryResults {
		kValues = append(kValues, maxQueryResults+1)
	}

	for _, includeInteriors := range []bool{false, true} {
		for _, k := range kValues {
			optQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).IncludeInteriors(includeInteriors))
			bfQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).IncludeInteriors(includeInteriors).UseBruteForce(true))
			for ti, p := range pts {
				target := NewMinDistanceToPointTarget(p)
				if err := checkEdgeQueryResults(optQ.FindEdges(target), bfQ.FindEdges(target)); err != nil {
					t.Errorf("Closest.FindEdges(interiors=%v, k=%d, target=%d): %v", includeInteriors, k, ti, err)
				}
			}

			fOptQ := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k).IncludeInteriors(includeInteriors))
			fBfQ := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k).IncludeInteriors(includeInteriors).UseBruteForce(true))
			for ti, p := range pts[:4] {
				target := NewMaxDistanceToPointTarget(p)
				if err := checkEdgeQueryResults(fOptQ.FindEdges(target), fBfQ.FindEdges(target)); err != nil {
					t.Errorf("Furthest.FindEdges(interiors=%v, k=%d, target=%d): %v", includeInteriors, k, ti, err)
				}
			}
		}
	}
}

func TestEdgeQueryMaxResultsTargets(t *testing.T) {
	center := PointFromLatLng(LatLngFromDegrees(10, 20))
	radius := 5 * s1.Degree
	rng := rand.New(rand.NewSource(7))
	index := makeMaxResultsFractalIndex(256, center, radius, rng)

	edge := Edge{
		V0: PointFromLatLng(LatLngFromDegrees(11, 21)),
		V1: PointFromLatLng(LatLngFromDegrees(13, 24)),
	}
	cell := CellFromCellID(cellIDFromPoint(PointFromLatLng(LatLngFromDegrees(9, 19))).Parent(6))

	for _, k := range []int{1, 5, topKSliceThreshold, 80} {
		minTargets := []struct {
			name   string
			target distanceTarget
		}{
			{name: "EdgeTarget", target: NewMinDistanceToEdgeTarget(edge)},
			{name: "CellTarget", target: NewMinDistanceToCellTarget(cell)},
		}
		for _, tc := range minTargets {
			optQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k))
			bfQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).UseBruteForce(true))
			if err := checkEdgeQueryResults(optQ.FindEdges(tc.target), bfQ.FindEdges(tc.target)); err != nil {
				t.Errorf("Closest.FindEdges(%s, k=%d): %v", tc.name, k, err)
			}
		}

		maxTargets := []struct {
			name   string
			target distanceTarget
		}{
			{name: "EdgeTarget", target: NewMaxDistanceToEdgeTarget(edge)},
			{name: "CellTarget", target: NewMaxDistanceToCellTarget(cell)},
		}
		for _, tc := range maxTargets {
			optQ := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k))
			bfQ := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k).UseBruteForce(true))
			if err := checkEdgeQueryResults(optQ.FindEdges(tc.target), bfQ.FindEdges(tc.target)); err != nil {
				t.Errorf("Furthest.FindEdges(%s, k=%d): %v", tc.name, k, err)
			}
		}
	}
}

func TestEdgeQueryMaxResultsMaxErrorOptimized(t *testing.T) {
	// Use > 30 edges so the optimized index search path (not brute-force) runs.
	center := PointFromLatLng(LatLngFromDegrees(10, 20))
	radius := 5 * s1.Degree
	rng := rand.New(rand.NewSource(123))
	index := makeMaxResultsFractalIndex(256, center, radius, rng)

	maxErr := s1.ChordAngleFromAngle(0.5 * s1.Degree)
	queryPt := PointFromLatLng(LatLngFromDegrees(12, 22))
	queryEdge := Edge{
		V0: PointFromLatLng(LatLngFromDegrees(11, 21)),
		V1: PointFromLatLng(LatLngFromDegrees(13, 23)),
	}
	queryCell := CellFromCellID(cellIDFromPoint(queryPt).Parent(7))

	for _, k := range []int{5, 80} {
		minTargets := []struct {
			name   string
			target distanceTarget
		}{
			{name: "PointTarget", target: NewMinDistanceToPointTarget(queryPt)},
			{name: "EdgeTarget", target: NewMinDistanceToEdgeTarget(queryEdge)},
			{name: "CellTarget", target: NewMinDistanceToCellTarget(queryCell)},
		}
		for _, tc := range minTargets {
			optQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).MaxError(maxErr))
			truthQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().UseBruteForce(true))
			got := optQ.FindEdges(tc.target)
			truthAll := truthQ.FindEdges(tc.target)
			if err := checkEdgeQueryMaxErrorBound(got, truthAll, k, maxErr, tc.target); err != nil {
				t.Errorf("Closest.FindEdges(%s, k=%d, maxError=%v): %v", tc.name, k, maxErr, err)
			}
		}

		maxTargets := []struct {
			name   string
			target distanceTarget
		}{
			{name: "PointTarget", target: NewMaxDistanceToPointTarget(queryPt)},
			{name: "EdgeTarget", target: NewMaxDistanceToEdgeTarget(queryEdge)},
			{name: "CellTarget", target: NewMaxDistanceToCellTarget(queryCell)},
		}
		for _, tc := range maxTargets {
			optQ := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k).MaxError(maxErr))
			truthQ := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().UseBruteForce(true))
			got := optQ.FindEdges(tc.target)
			truthAll := truthQ.FindEdges(tc.target)
			if err := checkEdgeQueryMaxErrorBound(got, truthAll, k, maxErr, tc.target); err != nil {
				t.Errorf("Furthest.FindEdges(%s, k=%d, maxError=%v): %v", tc.name, k, maxErr, err)
			}
		}
	}
}

func TestEdgeQueryMaxResultsDistanceLimitOptimized(t *testing.T) {
	// Use > 30 edges so the optimized index path is exercised for both
	// limit-tighter and K-tighter regimes.
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	index := NewShapeIndex()
	for i := 1; i <= 10; i++ {
		index.Add(RegularLoop(center, s1.Angle(float64(i))*s1.Degree, 16))
	}
	index.Build()

	minTarget := NewMinDistanceToPointTarget(center)
	maxTarget := NewMaxDistanceToPointTarget(center)
	newClosest := func(k int, limit s1.ChordAngle, bf bool) *EdgeQuery {
		return NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).DistanceLimit(limit).IncludeInteriors(false).UseBruteForce(bf))
	}
	newFurthest := func(k int, limit s1.ChordAngle, bf bool) *EdgeQuery {
		return NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k).DistanceLimit(limit).IncludeInteriors(false).UseBruteForce(bf))
	}

	cases := []struct {
		name      string
		kind      string
		k         int
		limitDeg  float64
		wantCount int
		newQuery  func(k int, limit s1.ChordAngle, bf bool) *EdgeQuery
		target    distanceTarget
	}{
		{name: "closest_limit_tighter_slice", kind: "Closest", k: 40, limitDeg: 1.5, wantCount: 16, newQuery: newClosest, target: minTarget},
		{name: "closest_k_tighter_slice", kind: "Closest", k: 10, limitDeg: 5.5, wantCount: 10, newQuery: newClosest, target: minTarget},
		{name: "closest_limit_tighter_heap", kind: "Closest", k: 100, limitDeg: 4.5, wantCount: 64, newQuery: newClosest, target: minTarget},
		{name: "closest_k_tighter_heap", kind: "Closest", k: 70, limitDeg: 8.5, wantCount: 70, newQuery: newClosest, target: minTarget},
		{name: "furthest_limit_tighter_slice", kind: "Furthest", k: 40, limitDeg: 9.5, wantCount: 16, newQuery: newFurthest, target: maxTarget},
		{name: "furthest_k_tighter_slice", kind: "Furthest", k: 10, limitDeg: 5.5, wantCount: 10, newQuery: newFurthest, target: maxTarget},
		{name: "furthest_limit_tighter_heap", kind: "Furthest", k: 100, limitDeg: 6.5, wantCount: 64, newQuery: newFurthest, target: maxTarget},
		{name: "furthest_k_tighter_heap", kind: "Furthest", k: 70, limitDeg: 2.5, wantCount: 70, newQuery: newFurthest, target: maxTarget},
	}

	for _, tc := range cases {
		limit := s1.ChordAngleFromAngle(s1.Angle(tc.limitDeg) * s1.Degree)
		optQ := tc.newQuery(tc.k, limit, false)
		bfQ := tc.newQuery(tc.k, limit, true)
		got := optQ.FindEdges(tc.target)
		want := bfQ.FindEdges(tc.target)
		if len(got) != tc.wantCount {
			t.Errorf("%s (%s.FindEdges(k=%d, limit=%v°)): len = %d, want %d", tc.name, tc.kind, tc.k, tc.limitDeg, len(got), tc.wantCount)
		}
		if err := checkEdgeQueryResults(got, want); err != nil {
			t.Errorf("%s (%s.FindEdges(k=%d, limit=%v°)): %v", tc.name, tc.kind, tc.k, tc.limitDeg, err)
		}
	}
}

func TestEdgeQueryMaxResultsExactTiesAtBoundary(t *testing.T) {
	// All 128 edges of a regular loop centered at center are equidistant from
	// center, so every bounded K < 128 cuts across an exact tie at rank K.
	center := PointFromLatLng(LatLngFromDegrees(0, 0))
	index := NewShapeIndex()
	index.Add(RegularLoop(center, 5*s1.Degree, 128))
	index.Build()

	minTarget := NewMinDistanceToPointTarget(center)
	maxTarget := NewMaxDistanceToPointTarget(center)

	for _, k := range []int{1, 5, topKSliceThreshold, 80, 127, 128} {
		optQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).IncludeInteriors(false))
		bfQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).IncludeInteriors(false).UseBruteForce(true))
		if err := checkEdgeQueryResults(optQ.FindEdges(minTarget), bfQ.FindEdges(minTarget)); err != nil {
			t.Errorf("Closest.FindEdges(exact-tie, k=%d): %v", k, err)
		}

		fOptQ := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k).IncludeInteriors(false))
		fBfQ := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k).IncludeInteriors(false).UseBruteForce(true))
		if err := checkEdgeQueryResults(fOptQ.FindEdges(maxTarget), fBfQ.FindEdges(maxTarget)); err != nil {
			t.Errorf("Furthest.FindEdges(exact-tie, k=%d): %v", k, err)
		}
	}
}

func makeOrderedPointVectorIndex() *ShapeIndex {
	// Use > 30 points so bf=false exercises findEdgesOptimized(), and place both
	// the closest point (0:0, edgeID=0) and furthest point (0:39, edgeID=1)
	// before strictly worse intermediate points (0:1..0:38) so both Closest and
	// Furthest evaluate worse candidates after the optimum.
	pts := make(PointVector, 0, 40)
	pts = append(pts,
		PointFromLatLng(LatLngFromDegrees(0, 0)),
		PointFromLatLng(LatLngFromDegrees(0, 39)),
	)
	for lng := 1; lng <= 38; lng++ {
		pts = append(pts, PointFromLatLng(LatLngFromDegrees(0, float64(lng))))
	}
	index := NewShapeIndex()
	index.Add(&pts)
	index.Build()
	return index
}

func TestEdgeQueryMaxResultsNonPositive(t *testing.T) {
	index := makeOrderedPointVectorIndex()
	minTarget := NewMinDistanceToPointTarget(parsePoint("0:0"))
	maxTarget := NewMaxDistanceToPointTarget(parsePoint("0:0"))

	// MaxResults <= 0 returns empty cleanly across closest/furthest and
	// optimized/brute-force paths.
	for _, k := range []int{math.MinInt, -100, -1, 0} {
		for _, bf := range []bool{false, true} {
			cq := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).UseBruteForce(bf))
			if got := cq.FindEdges(minTarget); len(got) != 0 {
				t.Errorf("Closest.FindEdges(bf=%v, k=%d): len = %d, want 0", bf, k, len(got))
			}
			fq := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k).UseBruteForce(bf))
			if got := fq.FindEdges(maxTarget); len(got) != 0 {
				t.Errorf("Furthest.FindEdges(bf=%v, k=%d): len = %d, want 0", bf, k, len(got))
			}
		}
	}
}

func TestEdgeQueryMaxResultsNegativeMaxError(t *testing.T) {
	index := makeOrderedPointVectorIndex()
	minTarget := NewMinDistanceToPointTarget(parsePoint("0:0"))
	maxTarget := NewMaxDistanceToPointTarget(parsePoint("0:0"))

	// Regression test: MaxError(NegativeChordAngle) with MaxResults(1) must not
	// overwrite the best result with a worse candidate on either the optimized
	// or brute-force path.
	for _, bf := range []bool{false, true} {
		cq := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(1).MaxError(s1.NegativeChordAngle).UseBruteForce(bf))
		got := cq.FindEdges(minTarget)
		if len(got) != 1 || got[0].EdgeID() != 0 {
			t.Errorf("Closest.FindEdges(bf=%v, k=1, maxError=NegativeChordAngle) = %+v, want single edgeID=0", bf, got)
		}

		fq := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(1).MaxError(s1.NegativeChordAngle).UseBruteForce(bf))
		fgot := fq.FindEdges(maxTarget)
		if len(fgot) != 1 || fgot[0].EdgeID() != 1 {
			t.Errorf("Furthest.FindEdges(bf=%v, k=1, maxError=NegativeChordAngle) = %+v, want single edgeID=1", bf, fgot)
		}
	}
}

func TestEdgeQueryMaxResultsReturnedSliceNotAliased(t *testing.T) {
	index := NewShapeIndex()
	index.Add(RegularLoop(parsePoint("0:0"), 5*s1.Degree, 128))
	index.Build()

	t1 := NewMinDistanceToPointTarget(parsePoint("0:0"))
	t2 := NewMinDistanceToPointTarget(parsePoint("20:20"))

	for _, k := range []int{1, 3, 80} {
		q := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k))
		bfQ := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k).UseBruteForce(true))

		first := q.FindEdges(t1)
		snapshot := append([]EdgeQueryResult(nil), first...)

		second := q.FindEdges(t2)
		wantSecond := bfQ.FindEdges(t2)
		if err := checkEdgeQueryResults(second, wantSecond); err != nil {
			t.Errorf("Closest.FindEdges(k=%d) second call: %v", k, err)
		}
		for i := range snapshot {
			if first[i] != snapshot[i] {
				t.Errorf("Closest.FindEdges(k=%d): subsequent call mutated first[%d] = %+v, want %+v", k, i, first[i], snapshot[i])
			}
		}
	}
}

func BenchmarkClosestEdgeQueryMaxResults(b *testing.B) {
	center := PointFromLatLng(LatLngFromDegrees(10, 20))
	radius := 5 * s1.Degree
	rng := rand.New(rand.NewSource(99))
	index := makeMaxResultsFractalIndex(3072, center, radius, rng)

	targets := make([]distanceTarget, 64)
	for i := range targets {
		pt := samplePointFromCap(CapFromCenterAngle(center, 1.5*radius), rng)
		targets[i] = NewMinDistanceToPointTarget(pt)
	}

	for _, k := range []int{1, 5, 10, 100} {
		b.Run(fmt.Sprintf("k=%d", k), func(b *testing.B) {
			q := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(k))
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				res := q.FindEdges(targets[i&(len(targets)-1)])
				if len(res) == 0 {
					b.Fatal("empty result")
				}
				i++
			}
		})
	}
}

func BenchmarkFurthestEdgeQueryMaxResults(b *testing.B) {
	center := PointFromLatLng(LatLngFromDegrees(10, 20))
	radius := 5 * s1.Degree
	rng := rand.New(rand.NewSource(99))
	index := makeMaxResultsFractalIndex(3072, center, radius, rng)

	targets := make([]distanceTarget, 64)
	for i := range targets {
		pt := samplePointFromCap(CapFromCenterAngle(center, 1.5*radius), rng)
		targets[i] = NewMaxDistanceToPointTarget(pt)
	}

	for _, k := range []int{5, 100} {
		b.Run(fmt.Sprintf("k=%d", k), func(b *testing.B) {
			q := NewFurthestEdgeQuery(index, NewFurthestEdgeQueryOptions().MaxResults(k))
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				res := q.FindEdges(targets[i&(len(targets)-1)])
				if len(res) == 0 {
					b.Fatal("empty result")
				}
				i++
			}
		})
	}
}
