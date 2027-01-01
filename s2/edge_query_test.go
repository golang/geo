// Copyright 2019 Google Inc. All rights reserved.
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
	"flag"

	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"github.com/golang/geo/s1"
)

var (
	// The edge query benchmarks scale up the number of edges each time in the
	// benchmarking loop. This flag allows for changing up or down the number
	// of scalings that occur in benchmarking.  The default value gets to
	// ~50k edges in the test, and completes in a reasonable amount of time.
	// Sometimes though there is a need to push the limits on the benchmarks
	// without wanting to do a complete redeploy to change the counter, and
	// this flag allows that to happen.
	//
	// To set in testing add "--benchmark_edge_query_range=5" to your test command.
	// When using blaze/bazel add "--test_arg=--benchmark_edge_query_range=5"
	benchmarkEdgeQueryRange = flag.Int("benchmark_edge_query_range", 7,
		"Set the upper limit on times to scale up the edge query "+
			"edge counts in benchmark runs.")
)

// Note that most of the actual testing is done in s2edge_query_{closest|furthest}_test.

func TestEdgeQueryMaxDistance(t *testing.T) {
	index := makeShapeIndex("0:0 | 1:0 | 2:0 | 3:0 # #")
	query := NewFurthestEdgeQuery(index, nil)
	target := NewMaxDistanceToPointTarget(parsePoint("4:0"))
	results := query.findEdges(target, *NewFurthestEdgeQueryOptions().MaxResults(1).common)

	if len(results) != 1 {
		t.Errorf("len(results) = %v, want 1: %+v", len(results), results)
		return
	}

	if results[0].shapeID != 0 {
		t.Errorf("shapeID should be 0 got %v", results[0].shapeID)

	}

	if results[0].edgeID != 0 {
		t.Errorf("edgeID should be 0, got %v", results[0].edgeID)

	}

	if got, want := results[0].Distance().Angle().Degrees(), 4.0; !float64Near(got, want, 1e-13) {
		t.Errorf("results[0].Distance = %v, want ~%v", got, want)
	}
}

func TestEdgeQueryLazyTestedEdgesAndReuse(t *testing.T) {
	// Build an index large enough to exercise the optimized queue/processEdges
	// path (> maxBruteForceIndexSize).
	idx := NewShapeIndex()
	loop := RegularLoop(parsePoint("10:20"), 5*s1.Degree, 256)
	idx.Add(loop)
	idx.Build()

	closest := NewClosestEdgeQuery(idx, nil)
	if closest.testedEdges != nil {
		t.Errorf("NewClosestEdgeQuery().testedEdges = %v, want nil", closest.testedEdges)
	}
	furthest := NewFurthestEdgeQuery(idx, nil)
	if furthest.testedEdges != nil {
		t.Errorf("NewFurthestEdgeQuery().testedEdges = %v, want nil", furthest.testedEdges)
	}

	// Reusing the same EdgeQuery with maxError == 0 exercises the optimized heap
	// and processEdges paths across multiple targets without allocating testedEdges.
	targets := []Point{parsePoint("10:20"), parsePoint("12:22"), parsePoint("-30:60")}
	for _, pt := range targets {
		target := NewMinDistanceToPointTarget(pt)
		res := closest.FindEdges(target)
		if len(res) == 0 {
			t.Errorf("closest.FindEdges(%v) returned 0 results, want > 0", pt)
		}
		if closest.testedEdges != nil {
			t.Errorf("closest.testedEdges after FindEdges(%v) = %v, want nil", pt, closest.testedEdges)
		}
		if closest.queue.size() != 0 {
			t.Errorf("closest.queue.size() after FindEdges(%v) = %d, want 0", pt, closest.queue.size())
		}
		for i, slot := range closest.queue.queue[:cap(closest.queue.queue)] {
			if slot != (queryQueueEntry{}) {
				t.Errorf("closest.queue backing[%d] after FindEdges(%v) = %+v, want zero", i, pt, slot)
			}
		}

		maxRes := furthest.FindEdges(NewMaxDistanceToPointTarget(pt))
		if len(maxRes) == 0 {
			t.Errorf("furthest.FindEdges(%v) returned 0 results, want > 0", pt)
		}
		if furthest.testedEdges != nil {
			t.Errorf("furthest.testedEdges after FindEdges(%v) = %v, want nil", pt, furthest.testedEdges)
		}
	}

	// When avoidDuplicates is enabled (target uses maxError and maxResults > 1),
	// testedEdges is allocated lazily on the first query and cleared on reuse.
	dupOpts := NewClosestEdgeQueryOptions().MaxResults(4).MaxError(s1.ChordAngleFromAngle(0.1 * s1.Degree))
	qDup := NewClosestEdgeQuery(idx, dupOpts)
	targetIdx := makeShapeIndex("10:20 | 11:21 # #")
	_ = qDup.FindEdges(NewMinDistanceToShapeIndexTarget(targetIdx))
	if qDup.testedEdges == nil {
		t.Fatalf("qDup.testedEdges = nil after avoidDuplicates query, want non-nil map")
	}
	sentinel := ShapeEdgeID{ShapeID: 99, EdgeID: 99}
	qDup.testedEdges[sentinel] = 1
	_ = qDup.FindEdges(NewMinDistanceToShapeIndexTarget(targetIdx))
	if _, ok := qDup.testedEdges[sentinel]; ok {
		t.Errorf("qDup.testedEdges retained sentinel %+v after reuse, want cleared", sentinel)
	}

	// DistanceLimit == 0 and no-match queries must return a non-nil empty slice
	// (preserving baseline make([]EdgeQueryResult, 0) semantics).
	zeroOpts := NewClosestEdgeQueryOptions().DistanceLimit(0)
	qZero := NewClosestEdgeQuery(idx, zeroOpts)
	emptyRes := qZero.FindEdges(NewMinDistanceToPointTarget(parsePoint("10:20")))
	if emptyRes == nil || len(emptyRes) != 0 {
		t.Errorf("qZero.FindEdges(distanceLimit=0) = %#v, want non-nil empty slice", emptyRes)
	}

	farOpts := NewClosestEdgeQueryOptions().DistanceLimit(s1.ChordAngleFromAngle(1 * s1.Degree))
	qFar := NewClosestEdgeQuery(idx, farOpts)
	noMatchRes := qFar.FindEdges(NewMinDistanceToPointTarget(parsePoint("-60:-120")))
	if noMatchRes == nil || len(noMatchRes) != 0 {
		t.Errorf("qFar.FindEdges(no match) = %#v, want non-nil empty slice", noMatchRes)
	}
}

func TestEdgeQuerySortAndUnique(t *testing.T) {
	tests := []struct {
		have []EdgeQueryResult
		want []EdgeQueryResult
	}{
		{
			// one result gets doesn't change
			have: []EdgeQueryResult{
				{distance: minDistance(0.0790858), shapeID: 0, edgeID: 0},
			},
			want: []EdgeQueryResult{
				{distance: minDistance(0.0790858), shapeID: 0, edgeID: 0},
			},
		},
		{
			// tied result in same shape should be ordered by edge id.
			have: []EdgeQueryResult{
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 4},
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 2},
			},
			want: []EdgeQueryResult{
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 2},
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 4},
			},
		},
		{
			// more than one result in same shape.
			have: []EdgeQueryResult{
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 1},
				{distance: minDistance(0.0508695), shapeID: 0, edgeID: 11},
				{distance: minDistance(0.1181251), shapeID: 0, edgeID: 43},
			},
			want: []EdgeQueryResult{
				{distance: minDistance(0.0508695), shapeID: 0, edgeID: 11},
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 1},
				{distance: minDistance(0.1181251), shapeID: 0, edgeID: 43},
			},
		},
		{
			// more than one shape has the equal distance edge,
			// order should be by shape by edge.
			have: []EdgeQueryResult{
				{distance: minDistance(0.0639643), shapeID: 4, edgeID: 2},
				{distance: minDistance(0.0639643), shapeID: 3, edgeID: 8},
				{distance: minDistance(0.0508695), shapeID: 0, edgeID: 11},
				{distance: minDistance(0.1181251), shapeID: 0, edgeID: 43},
			},
			want: []EdgeQueryResult{
				{distance: minDistance(0.0508695), shapeID: 0, edgeID: 11},
				{distance: minDistance(0.0639643), shapeID: 3, edgeID: 8},
				{distance: minDistance(0.0639643), shapeID: 4, edgeID: 2},
				{distance: minDistance(0.1181251), shapeID: 0, edgeID: 43},
			},
		},
		{
			// larger set of results.
			have: []EdgeQueryResult{
				{distance: minDistance(0.0790858), shapeID: 0, edgeID: 0},
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 1},
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 2},
				{distance: minDistance(0.0677918), shapeID: 0, edgeID: 3},
				{distance: minDistance(0.0542300), shapeID: 0, edgeID: 4},
				{distance: minDistance(0.0455950), shapeID: 0, edgeID: 5},
				{distance: minDistance(0.0423160), shapeID: 0, edgeID: 6},
				{distance: minDistance(0.0320540), shapeID: 0, edgeID: 7},
				{distance: minDistance(0.0320540), shapeID: 0, edgeID: 8},
				{distance: minDistance(0.0404029), shapeID: 0, edgeID: 9},
				{distance: minDistance(0.0405702), shapeID: 0, edgeID: 10},
				{distance: minDistance(0.0508695), shapeID: 0, edgeID: 11},
				{distance: minDistance(0.0627421), shapeID: 0, edgeID: 12},
				{distance: minDistance(0.0539154), shapeID: 0, edgeID: 13},
				{distance: minDistance(0.1181251), shapeID: 0, edgeID: 43},
				{distance: minDistance(0.1061612), shapeID: 0, edgeID: 44},
				{distance: minDistance(0.1061612), shapeID: 0, edgeID: 45},
				{distance: minDistance(0.0957947), shapeID: 0, edgeID: 46},
			},
			want: []EdgeQueryResult{
				{distance: minDistance(0.0320540), shapeID: 0, edgeID: 7},
				{distance: minDistance(0.0320540), shapeID: 0, edgeID: 8},
				{distance: minDistance(0.0404029), shapeID: 0, edgeID: 9},
				{distance: minDistance(0.0405702), shapeID: 0, edgeID: 10},
				{distance: minDistance(0.0423160), shapeID: 0, edgeID: 6},
				{distance: minDistance(0.0455950), shapeID: 0, edgeID: 5},
				{distance: minDistance(0.0508695), shapeID: 0, edgeID: 11},
				{distance: minDistance(0.0539154), shapeID: 0, edgeID: 13},
				{distance: minDistance(0.0542300), shapeID: 0, edgeID: 4},
				{distance: minDistance(0.0627421), shapeID: 0, edgeID: 12},
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 1},
				{distance: minDistance(0.0639643), shapeID: 0, edgeID: 2},
				{distance: minDistance(0.0677918), shapeID: 0, edgeID: 3},
				{distance: minDistance(0.0790858), shapeID: 0, edgeID: 0},
				{distance: minDistance(0.0957947), shapeID: 0, edgeID: 46},
				{distance: minDistance(0.1061612), shapeID: 0, edgeID: 44},
				{distance: minDistance(0.1061612), shapeID: 0, edgeID: 45},
				{distance: minDistance(0.1181251), shapeID: 0, edgeID: 43},
			},
		},
	}

	for _, test := range tests {
		have := append([]EdgeQueryResult{}, test.have...)
		got := sortAndUniqueResults(have)
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("sortAndUniqueResults(%v) =\n %v, \nwant %v", test.have, got, test.want)
		}
	}
}

func TestEdgeQueryMultiFace(t *testing.T) {
	// Avoid LatLngFromDegrees repetition.
	type loc struct {
		lat, lng float64
	}
	tests := []struct {
		name string
		locs []loc
	}{
		{
			// 0 intermediate faces: first and last handled directly
			"faces 0,4",
			[]loc{{20, 20}, {40, -100}},
		},

		{
			"faces 0,4 (3+1 shapes)",
			[]loc{{20, 20}, {25, 25}, {15, 15}, {40, -100}},
		},

		{
			// 1 intermediate face with 1 shape each
			"faces 0,1,4",
			[]loc{{20, 20}, {40, 90}, {40, -100}},
		},

		{
			// 1 intermediate face but multiple shapes on first face
			"faces 0,1,4 (3+1+1 shapes)",
			[]loc{{20, 20}, {25, 25}, {15, 15}, {40, 90}, {40, -100}},
		},

		{
			// 2 intermediate faces
			"faces 0,1,3,4",
			[]loc{{20, 20}, {40, 90}, {0, 170}, {40, -100}},
		},

		{
			// All 6 faces: extreme case with 4 intermediate faces
			"all 6 faces",
			[]loc{
				{20, 20}, {40, 90}, {90, 0}, {0, 170}, {40, -100}, {-90, 0},
			},
		},

		{
			// Non-zero starting face with 1 intermediate
			"faces 1,3,4",
			[]loc{{40, 90}, {0, 170}, {40, -100}},
		},

		{
			// Non-zero starting face with 2 intermediate faces
			"faces 1,2,3,4",
			[]loc{{40, 90}, {90, 0}, {0, 170}, {40, -100}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			index := NewShapeIndex()
			for _, loc := range test.locs {
				center := PointFromLatLng(LatLngFromDegrees(loc.lat, loc.lng))
				loop := RegularLoop(center, s1.Degree, 8)
				index.Add(PolygonFromLoops([]*Loop{loop}))
			}

			queryPoint := PointFromLatLng(LatLngFromDegrees(0, 10))
			opts := NewClosestEdgeQueryOptions()
			edges := NewClosestEdgeQuery(index, opts).FindEdges(
				NewMinDistanceToPointTarget(queryPoint),
			)

			ids := make(map[int32]bool)
			for _, r := range edges {
				ids[r.ShapeID()] = true
			}

			// We should always find all points.
			if len(ids) != len(test.locs) {
				t.Errorf(
					"%s: got %d shapes, wanted %d",
					test.name,
					len(ids),
					len(test.locs),
				)
				for i := range int32(len(test.locs)) {
					if !ids[i] {
						t.Errorf("missing %d", i)
					}
					delete(ids, i)
				}
				for i := range ids {
					t.Errorf("extra %d", i)
				}
			}
		})
	}
}

func TestEdgeQueryCallsAreIndependent(t *testing.T) {
	degrees := func(d float64) s1.ChordAngle {
		return s1.ChordAngleFromAngle(s1.Angle(d) * s1.Degree)
	}

	// The first edge that each query looks at isn't the one it should report, so
	// that a query that stops too early gets the wrong distance.
	const points = "0:0 | 0:1 | 0:2 # #"
	bruteForceIndex := makeShapeIndex(points)

	// The loop is never the closest or the furthest shape. It only adds enough
	// edges for the optimized search to be used.
	optimizedIndex := makeShapeIndex(points)
	optimizedIndex.Add(RegularLoop(parsePoint("0:-5"), 2*s1.Degree, 40))

	minIndexTarget := func() distanceTarget {
		return NewMinDistanceToShapeIndexTarget(makeShapeIndex("0:10 | 0:9 # #"))
	}
	maxIndexTarget := func() distanceTarget {
		return NewMaxDistanceToShapeIndexTarget(makeShapeIndex("0:-10 | 0:-11 # #"))
	}

	tests := []struct {
		desc      string
		newQuery  func(*ShapeIndex, *EdgeQueryOptions) *EdgeQuery
		newOpts   func() *EdgeQueryOptions
		newTarget func() distanceTarget
		compare   func(*EdgeQuery, distanceTarget, s1.ChordAngle) bool
		want      float64
	}{
		{
			desc:      "closest to a point",
			newQuery:  NewClosestEdgeQuery,
			newOpts:   NewClosestEdgeQueryOptions,
			newTarget: func() distanceTarget { return NewMinDistanceToPointTarget(parsePoint("0:10")) },
			compare:   (*EdgeQuery).IsDistanceLess,
			want:      8,
		},
		{
			desc:      "closest to a shape index",
			newQuery:  NewClosestEdgeQuery,
			newOpts:   NewClosestEdgeQueryOptions,
			newTarget: minIndexTarget,
			compare:   (*EdgeQuery).IsDistanceLess,
			want:      7,
		},
		{
			// The error is smaller than the distance between any two points, so it
			// doesn't change the result.
			desc:     "closest to a shape index with MaxError",
			newQuery: NewClosestEdgeQuery,
			newOpts: func() *EdgeQueryOptions {
				return NewClosestEdgeQueryOptions().MaxResults(1).MaxError(degrees(0.5))
			},
			newTarget: minIndexTarget,
			compare:   (*EdgeQuery).IsDistanceLess,
			want:      7,
		},
		{
			desc:      "furthest from a point",
			newQuery:  NewFurthestEdgeQuery,
			newOpts:   NewFurthestEdgeQueryOptions,
			newTarget: func() distanceTarget { return NewMaxDistanceToPointTarget(parsePoint("0:-10")) },
			compare:   (*EdgeQuery).IsDistanceGreater,
			want:      12,
		},
		{
			desc:      "furthest from a shape index",
			newQuery:  NewFurthestEdgeQuery,
			newOpts:   NewFurthestEdgeQueryOptions,
			newTarget: maxIndexTarget,
			compare:   (*EdgeQuery).IsDistanceGreater,
			want:      13,
		},
		{
			desc:     "furthest from a shape index with MaxError",
			newQuery: NewFurthestEdgeQuery,
			newOpts: func() *EdgeQueryOptions {
				return NewFurthestEdgeQueryOptions().MaxResults(1).MaxError(degrees(0.5))
			},
			newTarget: maxIndexTarget,
			compare:   (*EdgeQuery).IsDistanceGreater,
			want:      13,
		},
	}

	for _, test := range tests {
		wantOpts := *test.newOpts().common
		firstCalls := []struct {
			desc string
			call func(query *EdgeQuery, target distanceTarget)
		}{
			{"FindEdges", func(query *EdgeQuery, target distanceTarget) { query.FindEdges(target) }},
			{"Distance", func(query *EdgeQuery, target distanceTarget) { query.Distance(target) }},
			{"compare with 5", func(query *EdgeQuery, target distanceTarget) { test.compare(query, target, degrees(5)) }},
			{"compare with 20", func(query *EdgeQuery, target distanceTarget) { test.compare(query, target, degrees(20)) }},
		}
		for _, index := range []*ShapeIndex{bruteForceIndex, optimizedIndex} {
			for _, first := range firstCalls {
				// setUp makes the first call and returns the query and the target
				// that it used.
				setUp := func(t *testing.T) (*EdgeQuery, distanceTarget) {
					t.Helper()
					opts := test.newOpts()
					query, target := test.newQuery(index, opts), test.newTarget()
					first.call(query, target)
					if got := *opts.common; got != wantOpts {
						t.Errorf("options = %+v, want %+v", got, wantOpts)
					}
					return query, target
				}

				name := fmt.Sprintf("%s/%d edges/after %s", test.desc, index.NumEdges(), first.desc)
				t.Run(name+"/Distance", func(t *testing.T) {
					query, target := setUp(t)
					if got := query.Distance(target).Angle().Degrees(); !float64Near(got, test.want, 1e-13) {
						t.Errorf("Distance = %v, want %v", got, test.want)
					}
				})
				t.Run(name+"/FindEdges", func(t *testing.T) {
					query, target := setUp(t)
					results := query.FindEdges(target)
					if got, want := len(results), min(wantOpts.maxResults, index.NumEdges()); got != want {
						t.Fatalf("FindEdges found %d edges, want %d", got, want)
					}
					if got := results[0].Distance().Angle().Degrees(); !float64Near(got, test.want, 1e-13) {
						t.Errorf("distance of the first edge = %v, want %v", got, test.want)
					}
				})
			}
		}
	}
}

// For various tests and benchmarks on the edge query code, there are a number of
// ShapeIndex generators that can be used.
type shapeIndexGeneratorFunc func(c Cap, numEdges int, index *ShapeIndex)

// loopShapeIndexGenerator generates a regular loop that approximately fills
// the given Cap.
//
// Regular loops are nearly the worst case for distance calculations, since
// many edges are nearly equidistant from any query point that is not
// immediately adjacent to the loop.
func loopShapeIndexGenerator(c Cap, numEdges int, index *ShapeIndex) {
	index.Add(RegularLoop(c.Center(), c.Radius(), numEdges))
}

// fractalLoopShapeIndexGenerator generates a fractal loop that approximately
// fills the given Cap.
func fractalLoopShapeIndexGenerator(c Cap, numEdges int, index *ShapeIndex) {
	fractal := newFractal()
	fractal.setLevelForApproxMaxEdges(numEdges)
	index.Add(fractal.makeLoop(randomFrameAtPoint(c.Center()), c.Radius()))
}

// pointCloudShapeIndexGenerator generates a cloud of points that approximately
// fills the given Cap.
func pointCloudShapeIndexGenerator(c Cap, numPoints int, index *ShapeIndex) {
	var points PointVector
	for range numPoints {
		points = append(points, samplePointFromCap(c))
	}
	index.Add(&points)
}

type queryTargetType int

const (
	queryTypePoint queryTargetType = iota
	queryTypeEdge
	queryTypeCell
	queryTypeIndex
)

const edgeQueryTestNumIndexes = 50
const edgeQueryTestNumEdges = 100
const edgeQueryTestNumQueries = 200

// The approximate radius of Cap from which query edges are chosen.
var testCapRadius = kmToAngle(10)

/*
// testEdgeQueryWithGenerator is used to perform high volume random testing on EdqeQuery
// using a variety of index generation methods and varying sizes.
//
// The running time of this test is proportional to
//    (numIndexes + numQueries) * numEdges.
// Every query is checked using the brute force algorithm.
func testEdgeQueryWithGenerator(t *testing.T,
	newQueryFunc func(si *ShapeIndex, opts *EdgeQueryOptions) *EdgeQuery,
	newOptsFunc func() *EdgeQueryOptions,
	gen shapeIndexGeneratorFunc,
	numIndexes, numEdges, numQueries int) {

	// Build a set of ShapeIndexes containing the desired geometry.
	var indexCaps []Cap
	var indexes []*ShapeIndex
	for i := 0; i < numIndexes; i++ {
	        r := rand.New(rand.NewSource(i))
		indexCaps = append(indexCaps, CapFromCenterAngle(randomPoint(r), testCapRadius))
		indexes = append(indexes, NewShapeIndex())
		gen(indexCaps[i], numEdges, indexes[i])
	}

	for i := 0; i < numQueries; i++ {
	        r := rand.New(rand.NewSource(i))
		iIndex := randomUniformInt(numIndexes)
		indexCap := indexCaps[iIndex]

		// Choose query points from an area approximately 4x larger than the
		// geometry being tested.
		queryRadius := 2 * indexCap.Radius()
		// Exercise the opposite-hemisphere code 1/5 of the time.
		antipodal := 1.0
		if oneIn(5) {
			antipodal = -1
		}
		//queryCap := CapFromCenterAngle(indexCap.Center(), queryRadius)
		queryCap := CapFromCenterAngle(Point{indexCap.Center().Mul(antipodal)}, queryRadius)

		opts := newOptsFunc()

		// Occasionally we don't set any limit on the number of result edges.
		// (This may return all edges if we also don't set a distance limit.)
		if oneIn(5) {
			opts.MaxResults(1 + randomUniformInt(10, r))
		}

		// We set a distance limit 1/3 of the time.
		if oneIn(3) {
			opts.DistanceLimit(s1.ChordAngleFromAngle(s1.Angle(randomFloat64(r)) * queryRadius))
		}
		if oneIn(2) {
			// Choose a maximum error whose logarithm is uniformly distributed over
			// a reasonable range, except that it is sometimes zero.
			opts.MaxError(s1.ChordAngleFromAngle(s1.Angle(math.Pow(1e-4, randomFloat64(r)) * queryRadius.Radians())))
		}
		opts.IncludeInteriors(oneIn(2))

		query := newQueryFunc(indexes[iIndex], opts)

		switch randomUniformInt(4, r) {
		case 0:
			// Find the edges furthest from a given point.
			point := samplePointFromCap(queryCap)
			target := NewMaxDistanceToPointTarget(point)
			testFindEdges(target, query)
		case 1:
			// Find the edges furthest from a given edge.
			a := samplePointFromCap(queryCap)
			b := samplePointFromCap(
				CapFromCenterAngle(a, s1.Angle(math.Pow(1e-4, randomFloat64(r)))*queryRadius))
			target := NewMaxDistanceToEdgeTarget(Edge{a, b})
			testFindEdges(target, query)

		case 2:
			// Find the edges furthest from a given cell.
			minLevel := MaxDiagMetric.MinLevel(queryRadius.Radians())
			level := minLevel + randomUniformInt(MaxLevel-minLevel+1, r)
			a := samplePointFromCap(queryCap)
			cell := CellFromCellID(cellIDFromPoint(a).Parent(level))
			target := NewMaxDistanceToCellTarget(cell)
			testFindEdges(target, query)

		case 3:
			// Use another one of the pre-built indexes as the target.
			jIndex := randomUniformInt(numIndexes, r)
			target := NewMaxDistanceToShapeIndexTarget(indexes[jIndex])
			target.setIncludeInteriors(oneIn(2))
			testFindEdges(target, query)
		}
	}
}

*/

// benchmarkEdgeQueryFindClosest calls FindEdges the given number of times on
// a ShapeIndex with approximately numIndexEdges edges generated by the given
// generator. The geometry is generated within a Cap of the radius given.
//
// Each query uses a target of the given targetType.
//
//   - If maxDistanceFraction > 0, then DistanceLimit is set to the given
//     fraction of the index radius.
//
//   - If maxErrorFraction > 0, then MaxError is set to the given
//     fraction of the index radius.
//
// TODO(rsned): If there is a need to benchmark Furthest as well, this will need
// some changes to not use just the Closest variants of parts.
// Furthest isn't doing anything different under the covers than Closest, so there
// isn't really a huge need for benchmarking both.
func benchmarkEdgeQueryFindClosest(b *testing.B, bmOpts edgeQueryBenchmarkOptions) {
	index := NewShapeIndex()
	opts := NewClosestEdgeQueryOptions().MaxResults(1).IncludeInteriors(bmOpts.includeInteriors)

	radius := kmToAngle(bmOpts.radiusKm)
	if bmOpts.maxDistanceFraction > 0 {
		opts.DistanceLimit(s1.ChordAngleFromAngle(s1.Angle(bmOpts.maxDistanceFraction) * radius))
	}
	if bmOpts.maxErrorFraction > 0 {
		opts.MaxError(s1.ChordAngleFromAngle(s1.Angle(bmOpts.maxErrorFraction) * radius))
	}

	opts.UseBruteForce(*benchmarkBruteForce)
	query := NewClosestEdgeQuery(index, opts)

	// To follow the sizing on the C++ tests to ease comparisons, the number of
	// edges in the index range on 3 * 4^n (up to ~48k by default).
	bmOpts.numIndexEdges = 3
	for n := 1; n <= *benchmarkEdgeQueryRange; n++ {
		bmOpts.numIndexEdges *= 4
		b.Run(fmt.Sprintf("edges=%d", bmOpts.numIndexEdges),
			func(b *testing.B) {
				// TODO(rsned): Return value 2 here is the slice of target
				// ShapeIndexes. Incorporate it once ShapeIndexTargets
				// are able to be used in tests.
				targets, _ := generateEdgeQueryWithTargets(&bmOpts, query, index)
				b.ReportAllocs()
				i := 0
				for b.Loop() {
					// TODO(rsned): In the reference C++ benchmark
					// they use the tooling to split the benchmark
					// run iterations up into kNumIndexSamples (8)
					// times and pause to generate a new geometry
					// and targets to do so.  If the current set
					// of Go benchmark results are not sufficient, see
					// about incorporating that same behavior.
					query.FindEdges(targets[i%len(targets)])
					i++
				}
			})
	}
}

// edgeQueryBenchmarkOptions holds the various parameters than can be adjusted by the
// benchmarking runners.
type edgeQueryBenchmarkOptions struct {
	iters                    int
	indexGenerator           shapeIndexGeneratorFunc
	numIndexEdges            int
	includeInteriors         bool
	targetType               queryTargetType
	numTargetEdges           int
	chooseTargetFromIndex    bool
	radiusKm                 float64
	maxDistanceFraction      float64
	maxErrorFraction         float64
	targetRadiusFraction     float64
	centerSeparationFraction float64
	randomSeed               int64
}

// generateEdgeQueryWithTargets generates and adds geometry to a ShapeIndex for
// use in an edge query.
//
// Approximately numIndexEdges will be generated by the requested generator and
// inserted. The geometry is generated within a Cap of the radius specified
// by radiusKm (the index radius). Parameters with fraction in their
// names are expressed as a fraction of this radius.
//
// Also generates a set of target geometries for the query, based on the
// targetType and the input parameters. If targetType is INDEX, then:
//
//	(i) the target will have approximately numTargetEdges edges.
//	(ii) includeInteriors will be set on the target index.
//
//	- If chooseTargetFromIndex is true, then the target will be chosen
//	  from the geometry in the index itself, otherwise it will be chosen
//	  randomly according to the parameters below:
//
//	- If targetRadiusFraction > 0, the target radius will be approximately
//	  the given fraction of the index radius; if targetRadiusFraction < 0,
//	  it will be chosen randomly up to corresponding positive fraction.
//
//	- If centerSeparationFraction > 0, then the centers of index and target
//	  bounding caps will be separated by the given fraction of the index
//	  radius; if centerSeparationFraction < 0, they will be separated by up
//	  to the corresponding positive fraction.
//
//	- The randomSeed is used to initialize an internal seed, which is
//	  incremented at the start of each call to generateEdgeQueryWithTargets.
//	  This is for debugging purposes.
func generateEdgeQueryWithTargets(opts *edgeQueryBenchmarkOptions, query *EdgeQuery, queryIndex *ShapeIndex) (targets []distanceTarget, targetIndexes []*ShapeIndex) {

	// To save time, we generate at most this many distinct targets per index.
	const maxTargetsPerIndex = 100

	// Set a specific seed to allow repeatability
	// Replace with r := rand.New(rand.NewSource(opts.randomSeed)) and pass through.
	r := rand.New(rand.NewSource(opts.randomSeed))
	opts.randomSeed++
	indexCap := CapFromCenterAngle(randomPoint(r), kmToAngle(opts.radiusKm))

	query.Reset()
	queryIndex.Reset()
	opts.indexGenerator(indexCap, opts.numIndexEdges, queryIndex)
	queryIndex.Build()

	targets = make([]distanceTarget, 0)
	targetIndexes = make([]*ShapeIndex, 0)

	numTargets := maxTargetsPerIndex
	if opts.targetType == queryTypeIndex {
		// Limit the total number of target edges to reduce the benchmark running times.
		numTargets = min(numTargets, 500000/opts.numTargetEdges)
	}

	for i := 0; i < numTargets; i++ {
		targetDist := fractionToRadius(opts.centerSeparationFraction, opts.radiusKm)
		targetCap := CapFromCenterAngle(
			sampleBoundaryFromCap(CapFromCenterAngle(indexCap.Center(), targetDist)),
			fractionToRadius(opts.targetRadiusFraction, opts.radiusKm))

		switch opts.targetType {
		case queryTypePoint:
			var pt Point
			if opts.chooseTargetFromIndex {
				pt = sampleEdgeFromIndex(queryIndex).V0
			} else {
				pt = targetCap.Center()
			}
			targets = append(targets, NewMinDistanceToPointTarget(pt))

		case queryTypeEdge:
			var edge Edge
			if opts.chooseTargetFromIndex {
				edge = sampleEdgeFromIndex(queryIndex)
			} else {
				edge.V0 = sampleBoundaryFromCap(targetCap)
				edge.V1 = sampleBoundaryFromCap(targetCap)
			}
			targets = append(targets, NewMinDistanceToEdgeTarget(edge))
		case queryTypeCell:
			var cellID CellID
			if opts.chooseTargetFromIndex {
				cellID = sampleCellFromIndex(queryIndex)
			} else {
				cellID = cellIDFromPoint(targetCap.Center()).Parent(
					MaxDiagMetric.ClosestLevel(targetCap.Radius().Radians()))
			}
			targets = append(targets, NewMinDistanceToCellTarget(CellFromCellID(cellID)))
		case queryTypeIndex:
			targetIndex := NewShapeIndex()
			if opts.chooseTargetFromIndex {
				var shape edgeVectorShape
				for i := 0; i < opts.numTargetEdges; i++ {
					edge := sampleEdgeFromIndex(queryIndex)
					shape.Add(edge.V0, edge.V1)
				}
				targetIndex.Add(&shape)
			} else {
				opts.indexGenerator(targetCap, opts.numTargetEdges, targetIndex)
			}
			target := NewMinDistanceToShapeIndexTarget(targetIndex)
			target.setIncludeInteriors(opts.includeInteriors)
			targets = append(targets, target)
			targetIndexes = append(targetIndexes, targetIndex)
		default:
			panic(fmt.Sprintf("unknown query target type %v", opts.targetType))
		}
	}

	return targets, targetIndexes
}

func sampleBoundaryFromCap(c Cap) Point {
	return InterpolateAtDistance(c.Radius(), c.Center(), randomPoint())
}

func sampleEdgeFromIndex(index *ShapeIndex) Edge {
	e := randomUniformInt(index.NumEdges())

	for _, shape := range index.shapes {
		if e < shape.NumEdges() {
			return shape.Edge(e)
		}
		e -= shape.NumEdges()
	}
	// This should only happen if the index has no edges at all.
	panic("index with no edges")
}

func sampleCellFromIndex(index *ShapeIndex) CellID {
	iter := index.Iterator()
	for range randomUniformInt(len(index.cells)) {
		iter.Next()
	}
	return iter.CellID()
}

func fractionToRadius(fraction, radiusKm float64) s1.Angle {
	if fraction < 0 {
		fraction = -randomFloat64() * fraction
	}
	return s1.Angle(fraction) * kmToAngle(radiusKm)
}
