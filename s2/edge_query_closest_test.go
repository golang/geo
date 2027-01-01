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
	"math"
	"slices"
	"testing"

	"github.com/golang/geo/r3"
	"github.com/golang/geo/s1"
)

func TestClosestEdgeQueryNoEdges(t *testing.T) {
	index := &ShapeIndex{}
	query := NewClosestEdgeQuery(index, nil)
	target := NewMinDistanceToPointTarget(PointFromCoords(1, 0, 0))
	edge := query.findEdge(target, *query.opts)

	if edge.shapeID != -1 {
		t.Errorf("shapeID for empty index should be -1, got %v", edge.shapeID)
	}
	if edge.edgeID != -1 {
		t.Errorf("edgeID for empty index should be -1, got %v", edge.edgeID)
	}
	if got, want := edge.Distance(), s1.InfChordAngle(); got != want {
		t.Errorf("edge.Distance = %+v, want %+v", got, want)
	}

	if got, want := query.Distance(target), s1.InfChordAngle(); got != want {
		t.Errorf("query.Distance(%v) = %+v, want %+v", target, got, want)
	}
}

func TestClosestEdgeQueryBasicTest(t *testing.T) {
	index := makeShapeIndex("1:1 | 1:2 | 1:3 # #")
	opts := NewClosestEdgeQueryOptions().
		MaxResults(1).
		DistanceLimit(s1.ChordAngleFromAngle(s1.Angle(3) * s1.Degree)).
		MaxError(s1.ChordAngleFromAngle(s1.Angle(0.001) * s1.Degree))

	query := NewClosestEdgeQuery(index, opts)
	target := NewMinDistanceToPointTarget(parsePoint("2:2"))
	result := query.findEdge(target, *query.opts)

	if got, want := result.edgeID, int32(1); got != want {
		t.Errorf("query.findEdge(%v).edgeID = %v, want %v", target, got, want)
	}
	if got, want := query.Distance(target).Angle().Degrees(), 1.0; !float64Near(got, want, epsilon) {
		t.Errorf("query.Distance(%v) = %v, want %v", target, got, want)
	}
	if !query.IsDistanceLess(target, s1.ChordAngleFromAngle(s1.Angle(1.5)*s1.Degree)) {
		t.Errorf("query.IsDistanceLess(%v, 1.5) should be true but wasn't", target)
	}
}

type countingShape struct {
	Shape
	edgeCalls []int
}

func newCountingShape(s Shape) *countingShape {
	return &countingShape{
		Shape:     s,
		edgeCalls: make([]int, s.NumEdges()),
	}
}

func (c *countingShape) Edge(i int) Edge {
	c.edgeCalls[i]++
	return c.Shape.Edge(i)
}

func (c *countingShape) resetCalls() {
	clear(c.edgeCalls)
}

func assertMultiCellEdgeExists(t *testing.T, index *ShapeIndex, shapeID int32) {
	t.Helper()
	edgeCells := make(map[int]int)
	for it := index.Iterator(); !it.Done(); it.Next() {
		clipped := it.IndexCell().findByShapeID(shapeID)
		if clipped == nil {
			continue
		}
		for _, edgeID := range clipped.edges {
			edgeCells[edgeID]++
		}
	}
	for _, count := range edgeCells {
		if count > 1 {
			return
		}
	}
	t.Fatalf("expected at least one edge of shape %d to span multiple ShapeIndexCells, edge cell counts = %v", shapeID, edgeCells)
}

func assertDeduplicatedEdgeCalls(t *testing.T, label string, edgeCalls []int) {
	t.Helper()
	totalCalls := 0
	for edgeID, calls := range edgeCalls {
		totalCalls += calls
		if calls > 1 {
			t.Errorf("%s: Edge(%d) called %d times, want <= 1", label, edgeID, calls)
		}
	}
	if totalCalls == 0 {
		t.Errorf("%s: total Edge() calls = 0, want > 0", label)
	}
}

func TestClosestEdgeQueryAvoidDuplicates(t *testing.T) {
	// Build an index large enough to take the optimized (non-brute-force) path.
	index := NewShapeIndex()
	shape := newCountingShape(RegularLoop(parsePoint("0:0"), 5*s1.Degree, 64))
	shapeID := index.Add(shape)
	index.Build()
	assertMultiCellEdgeExists(t, index, shapeID)

	targetIdx := NewShapeIndex()
	targetIdx.Add(RegularLoop(parsePoint("0:10"), 1*s1.Degree, 16))

	const maxResults = 5
	maxError := s1.ChordAngleFromAngle(0.1 * s1.Degree)
	opts := NewClosestEdgeQueryOptions().
		MaxResults(maxResults).
		MaxError(maxError)
	query := NewClosestEdgeQuery(index, opts)
	target := NewMinDistanceToShapeIndexTarget(targetIdx)

	shape.resetCalls()
	results := query.FindEdges(target)
	if !query.avoidDuplicates {
		t.Fatalf("query.avoidDuplicates = false, want true")
	}
	assertDeduplicatedEdgeCalls(t, "first FindEdges", shape.edgeCalls)
	if len(results) != maxResults {
		t.Fatalf("FindEdges(MaxResults=%d, MaxError=%v) returned %d results, want %d", maxResults, maxError, len(results), maxResults)
	}

	seen := make(map[ShapeEdgeID]bool, len(results))
	for _, r := range results {
		id := ShapeEdgeID{r.ShapeID(), r.EdgeID()}
		if seen[id] {
			t.Errorf("FindEdges(MaxResults=%d, MaxError=%v) returned duplicate edge %v", maxResults, maxError, id)
		}
		seen[id] = true
	}

	bruteQuery := NewClosestEdgeQuery(index, NewClosestEdgeQueryOptions().MaxResults(maxResults).UseBruteForce(true))
	bruteResults := bruteQuery.FindEdges(NewMinDistanceToShapeIndexTarget(targetIdx))
	if len(bruteResults) != maxResults {
		t.Fatalf("brute-force FindEdges(MaxResults=%d) returned %d results, want %d", maxResults, len(bruteResults), maxResults)
	}
	tol := maxError.Angle().Radians() + 1e-12
	for i := range results {
		gotAngle := results[i].Distance().Angle().Radians()
		wantAngle := bruteResults[i].Distance().Angle().Radians()
		if math.Abs(gotAngle-wantAngle) > tol {
			t.Errorf("FindEdges(MaxResults=%d, MaxError=%v)[%d].Distance() = %v, want within %v of brute-force %v",
				maxResults, maxError, i, results[i].Distance(), maxError, bruteResults[i].Distance())
		}
	}

	// Reusing the same query instance must reset testedEdges and return identical results.
	shape.resetCalls()
	results2 := query.FindEdges(target)
	assertDeduplicatedEdgeCalls(t, "second FindEdges", shape.edgeCalls)
	if !slices.Equal(results, results2) {
		t.Errorf("second FindEdges(MaxResults=%d, MaxError=%v) = %v, want %v", maxResults, maxError, results2, results)
	}
}

func TestClosestEdgeQueryDistanceEqualToLimit(t *testing.T) {
	// Tests the behavior of IsDistanceLess, IsDistanceLessOrEqual, and
	// IsConservativeDistanceLessOrEqual (and the corresponding Options) when
	// the distance to the target exactly equals the chosen limit.
	p0 := parsePoint("23:12")
	p1 := parsePoint("47:11")
	index := NewShapeIndex()
	pv := PointVector([]Point{p0})
	index.Add(Shape(&pv))
	query := NewClosestEdgeQuery(index, nil)

	// Start with two identical points and a zero distance.
	target0 := NewMinDistanceToPointTarget(p0)
	dist0 := s1.ChordAngle(0)
	if query.IsDistanceLess(target0, dist0) {
		t.Errorf("query.IsDistanceLess(%v, %v) = true, want false", target0, dist0)
	}
	if !query.IsDistanceLess(target0, dist0.Successor()) {
		t.Errorf("query.IsDistanceLess(%v, %v) = false, want true", target0, dist0)
	}
	if !query.IsConservativeDistanceLessOrEqual(target0, dist0) {
		t.Errorf("query.IsConservativeDistanceLessOrEqual(%v, %v) = false, want true", target0, dist0)
	}

	// Now try two points separated by a non-zero distance.
	target1 := NewMinDistanceToPointTarget(p1)
	dist1 := ChordAngleBetweenPoints(p0, p1)
	if query.IsDistanceLess(target1, dist1) {
		t.Errorf("query.IsDistanceLess(%v, %v) = true, want false", target1, dist1)
	}
	if !query.IsDistanceLess(target1, dist1.Successor()) {
		t.Errorf("query.IsDistanceLess(%v, %v) = false, want true", target1, dist1)
	}
	if !query.IsConservativeDistanceLessOrEqual(target1, dist1) {
		t.Errorf("query.IsConservativeDistanceLessOrEqual(%v, %v) = false, want true", target1, dist1)
	}
}

func TestClosestEdgeQueryTrueDistanceLessThanChordAngleDistance(t *testing.T) {
	// Tests that IsConservativeDistanceLessOrEqual returns points where the
	// true distance is slightly less than the one computed by ChordAngle.
	//
	// The points below had the worst error from among 100,000 random pairs.
	p0 := Point{r3.Vector{X: 0.78516762584829192, Y: -0.50200400690845970, Z: -0.36263449417782678}}
	p1 := Point{r3.Vector{X: 0.78563011732429433, Y: -0.50187655940493503, Z: -0.36180828883938054}}
	pv := &PointVector{p0}

	index := NewShapeIndex()
	index.Add(pv)
	query := NewClosestEdgeQuery(index, nil)

	// The ChordAngle distance is ~4 ulps greater than the true distance.
	dist := ChordAngleBetweenPoints(p0, p1)
	limit := dist.Predecessor().Predecessor().Predecessor().Predecessor()
	if got, want := CompareDistance(p0, p1, limit), 0; got >= want {
		t.Errorf("CompareDistance(%v, %v, %v) = %v, want >= %v", p0, p1, limit, got, want)
	}

	// Verify that IsConservativeDistanceLessOrEqual() still returns "p1".
	target := NewMinDistanceToPointTarget(p1)
	if query.IsDistanceLess(target, limit) {
		t.Errorf("query.IsDistanceLess(%v, %v) = true, want false", target, dist)
	}
	if query.IsDistanceLess(target, limit.Successor()) {
		t.Errorf("query.IsDistanceLessOrEqual(%v, %v) = true, want false", target, dist)
	}
	if !query.IsConservativeDistanceLessOrEqual(target, limit) {
		t.Errorf("query.IsConservativeDistanceLessOrEqual(%v, %v) = false, want true", target, dist)
	}
}

func TestClosestEdgeQueryTargetPointInsideIndexedPolygon(t *testing.T) {
	// Tests a target point in the interior of an indexed polygon.
	// (The index also includes a polyline loop with no interior.)
	index := makeShapeIndex("# 0:0, 0:5, 5:5, 5:0 # 0:10, 0:15, 5:15, 5:10")
	opts := NewClosestEdgeQueryOptions().
		IncludeInteriors(true).
		DistanceLimit(s1.ChordAngleFromAngle(s1.Angle(1) * s1.Degree))
	query := NewClosestEdgeQuery(index, opts)

	target := NewMinDistanceToPointTarget(parsePoint("2:12"))

	results := query.FindEdges(target)
	if len(results) != 1 {
		t.Fatalf("len(results) = %v, want 1", len(results))
	}

	r0 := results[0]
	if r0.Distance() != 0 {
		t.Errorf("result[0].Distance = %v, want 0", r0.Distance())
	}
	if r0.shapeID != 1 {
		t.Errorf("result[0].shapeID = %v, want 1", r0.shapeID)
	}
	if r0.edgeID != -1 {
		t.Errorf("result[0].edgeID = %v, want -1", r0.edgeID)
	}
	if !r0.IsInterior() {
		t.Errorf("first edge should have been interior to the polygon")
	}
	if r0.IsEmpty() {
		t.Errorf("result should not have been empty")
	}
}

func TestClosestEdgeQueryTargetPolygonContainingIndexedPoints(t *testing.T) {
	// Two points are contained within a polyline loop (no interior) and two
	// points are contained within a polygon.
	index := makeShapeIndex("2:2 | 3:3 | 1:11 | 3:13 # #")
	opts := NewClosestEdgeQueryOptions().
		UseBruteForce(false).
		DistanceLimit(s1.ChordAngleFromAngle(s1.Angle(1) * s1.Degree))
	query := NewClosestEdgeQuery(index, opts)

	targetIndex := makeShapeIndex("# 0:0, 0:5, 5:5, 5:0 # 0:10, 0:15, 5:15, 5:10")
	target := NewMinDistanceToShapeIndexTarget(targetIndex)

	target.setIncludeInteriors(true)
	results := query.FindEdges(target)

	// All points should be returned since we did not specify MaxResults.
	if len(results) != 2 {
		t.Errorf("2 shapes should have matched. Got %d shapes", len(results))
	}

	r0 := results[0]
	if r0.Distance() != 0 {
		t.Errorf("result[0].Distance != 0, want 0")
	}
	if r0.shapeID != 0 {
		t.Errorf("result[0].shapeID = %v, want 0", r0.shapeID)
	}
	if r0.edgeID != 2 {
		t.Errorf("result[0].edgeID = %v, want 0", r0.edgeID) // 1:11
	}

	r1 := results[1]
	if r1.Distance() != 0 {
		t.Errorf("result[1].Distance != 0, want 0")
	}
	if r1.shapeID != 0 {
		t.Errorf("result[1].shapeID = %v, want 0", r1.shapeID)
	}
	if r1.edgeID != 3 {
		t.Errorf("result[1].edgeID = %v, want 3", r1.edgeID) // 3:13
	}
}

// BenchmarkEdgeQueryFindEdges encapulates the benchmarks into a more standard
// form to cut down on repeated copy and paste with all the combinations of
// benchmarks for EdgeQuery.
func BenchmarkEdgeQueryFindEdges(b *testing.B) {
	generators := []struct {
		name string
		gen  shapeIndexGeneratorFunc
	}{
		{"Fractal", fractalLoopShapeIndexGenerator},
		{"Regular", loopShapeIndexGenerator},
		{"PointCloud", pointCloudShapeIndexGenerator},
	}

	benchmarks := []struct {
		benchCase string
		opts      *edgeQueryBenchmarkOptions
	}{
		{
			// Test searching within the general vicinity of the indexed shapes.
			benchCase: "ClosestToPoint",
			opts: &edgeQueryBenchmarkOptions{
				includeInteriors:         false,
				targetType:               queryTypePoint,
				numTargetEdges:           0,
				chooseTargetFromIndex:    false,
				radiusKm:                 1000,
				maxDistanceFraction:      -1,
				maxErrorFraction:         -1,
				targetRadiusFraction:     0.0,
				centerSeparationFraction: -2.0,
			},
		},
		{
			// Test searching within the general vicinity of the
			// indexed shapes including interiors.
			benchCase: "ClosestToPointInterior",
			opts: &edgeQueryBenchmarkOptions{
				includeInteriors:         true,
				targetType:               queryTypePoint,
				numTargetEdges:           0,
				chooseTargetFromIndex:    false,
				radiusKm:                 1000,
				maxDistanceFraction:      -1,
				maxErrorFraction:         -1,
				targetRadiusFraction:     0.0,
				centerSeparationFraction: -2.0,
			},
		},
		{
			// Test searching with an error tolerance. Allowing 1%
			// error makes searches 6x faster in the case of regular
			// loops with a large number of vertices.
			benchCase: "ClosestToPointErrorPoint1Pct",
			opts: &edgeQueryBenchmarkOptions{
				includeInteriors:         false,
				targetType:               queryTypePoint,
				numTargetEdges:           0,
				chooseTargetFromIndex:    false,
				radiusKm:                 1000,
				maxDistanceFraction:      -1,
				maxErrorFraction:         0.1,
				targetRadiusFraction:     0.0,
				centerSeparationFraction: -2.0,
			},
		},
		{
			// Test searching with an error tolerance. Allowing 1%
			// error makes searches 6x faster in the case of regular
			// loops with a large number of vertices.
			benchCase: "ClosestToPointErrorPoint01Pct",
			opts: &edgeQueryBenchmarkOptions{
				includeInteriors:         false,
				targetType:               queryTypePoint,
				numTargetEdges:           0,
				chooseTargetFromIndex:    false,
				radiusKm:                 1000,
				maxDistanceFraction:      -1,
				maxErrorFraction:         0.01,
				targetRadiusFraction:     0.0,
				centerSeparationFraction: -2.0,
			},
		},
		{
			benchCase: "ClosestToEdge",
			opts: &edgeQueryBenchmarkOptions{
				includeInteriors:         false,
				targetType:               queryTypeEdge,
				numTargetEdges:           0,
				chooseTargetFromIndex:    false,
				radiusKm:                 1000,
				maxDistanceFraction:      -1,
				maxErrorFraction:         -1,
				targetRadiusFraction:     -1.0,
				centerSeparationFraction: -2.0,
			},
		},
		{
			benchCase: "ClosestToCell",
			opts: &edgeQueryBenchmarkOptions{
				includeInteriors:         false,
				targetType:               queryTypeCell,
				numTargetEdges:           0,
				chooseTargetFromIndex:    false,
				radiusKm:                 1000,
				maxDistanceFraction:      -1,
				maxErrorFraction:         -1,
				targetRadiusFraction:     -1.0,
				centerSeparationFraction: -2.0,
			},
		},
	}

	for _, bench := range benchmarks {
		b.Run("case="+bench.benchCase, func(b *testing.B) {
			for _, g := range generators {
				b.Run("gen="+g.name, func(b *testing.B) {
					opts := *bench.opts
					opts.indexGenerator = g.gen
					benchmarkEdgeQueryFindClosest(b, opts)
				})
			}
		})
	}
}

func TestClosestEdgeQueryShapeIndexTargetOptimizedMatchesBruteForce(t *testing.T) {
	// Regression test for https://github.com/golang/geo/issues/293: a query with a
	// MinDistanceToShapeIndexTarget and a DistanceLimit failed to return
	// shapes within the limit when using the optimized search, even though
	// the brute-force search returns them.
	//
	// The indexed geometry is a small quad ("B") whose nearest edge is ~11 m
	// from the target quad ("A"), plus six far-away filler quads (~111+ km,
	// never within the limit). The fillers exist only to raise the index edge
	// count past the target's brute-force threshold so that the default query
	// actually exercises the optimized search path; without them both runs
	// silently use brute force and the test proves nothing.
	//
	// Latitude spans of 0.0001 degrees are ~11.1 m.
	index := makeShapeIndex("# # " +
		"1.0002:1, 1.0002:1.0001, 1.0003:1.0001, 1.0003:1; " + // quad B: ~11 m north of A
		"2:0, 2:0.0001, 2.0001:0.0001, 2.0001:0; " + // fillers, ~111 km apart
		"3:0, 3:0.0001, 3.0001:0.0001, 3.0001:0; " +
		"4:0, 4:0.0001, 4.0001:0.0001, 4.0001:0; " +
		"5:0, 5:0.0001, 5.0001:0.0001, 5.0001:0; " +
		"6:0, 6:0.0001, 6.0001:0.0001, 6.0001:0; " +
		"7:0, 7:0.0001, 7.0001:0.0001, 7.0001:0")

	// The target: quad A spanning lat [1, 1.0001], lng [1, 1.0001].
	targetIndex := makeShapeIndex("# # 1:1, 1:1.0001, 1.0001:1.0001, 1.0001:1")
	limit := s1.ChordAngleFromAngle(kmToAngle(0.02)) // 20 meters

	resultShapeIDs := func(useBruteForce bool) map[int32]bool {
		opts := NewClosestEdgeQueryOptions().
			DistanceLimit(limit).
			IncludeInteriors(true).
			UseBruteForce(useBruteForce)
		query := NewClosestEdgeQuery(index, opts)
		target := NewMinDistanceToShapeIndexTarget(targetIndex)
		ids := make(map[int32]bool)
		for _, r := range query.FindEdges(target) {
			ids[r.shapeID] = true
		}
		return ids
	}

	bruteForce := resultShapeIDs(true)
	optimized := resultShapeIDs(false)

	// Shape 0 (quad B) is ~11 m from the target, within the 20 m limit.
	const targetShapeID = 0

	// If even brute force misses targetShapeID the fixture itself is broken.
	if !bruteForce[targetShapeID] {
		t.Fatalf("brute-force search did not return shape %d (~11 m from target, limit 20 m); fixture is broken", targetShapeID)
	}

	for id := range bruteForce {
		if !optimized[id] {
			t.Errorf("optimized search omitted shape %d, which brute-force search returned", id)
		}
	}
	for id := range optimized {
		if !bruteForce[id] {
			t.Errorf("optimized search returned shape %d, which brute-force search did not", id)
		}
	}
}

// TODO(roberts): Remaining tests to implement.
//
// TestClosestEdgeQueryTestReuseOfQuery) {
// TestClosestEdgeQueryTargetPointInsideIndexedPolygon) {
// TestClosestEdgeQueryTargetPointOutsideIndexedPolygon) {
// TestClosestEdgeQueryTargetPolygonContainingIndexedPoints) {
// TestClosestEdgeQueryEmptyTargetOptimized) {
// TestClosestEdgeQueryEmptyPolygonTarget) {
// TestClosestEdgeQueryFullLaxPolygonTarget) {
// TestClosestEdgeQueryFullS2PolygonTarget) {
// TestClosestEdgeQueryIsConservativeDistanceLessOrEqual) {
// TestClosestEdgeQueryCircleEdges) {
// TestClosestEdgeQueryFractalEdges) {
// TestClosestEdgeQueryPointCloudEdges) {
// TestClosestEdgeQueryConservativeCellDistanceIsUsed) {
//
// Add the remaining Benchmarking cases for each generator type.
// FindClosestMaxDistPow10
// FindClosestNearVertex
// FindClosestNearVertexMaxDistPow10
// FindClosestToEdgeInterior
// FindClosestToEdgeNearEdge
// FindClosestToCellInterior
// FindClosestToCellInIndex
// FindClosestToSmallAbuttingIndex
// FindClosestFromSmallAbuttingIndex
// FindClosestToSameSizeAbuttingIndex
// FindClosestToSameSizeContainedIndex
// FindClosestToSameSizeContainingIndex
// FindClosestToSameSizeDistantIndex
// IsDistanceLessSameSizeDistantIndexFalse
// IsDistanceLessSameSizeDistantIndexTrue
// FindClosestToSmallIndexEdgeSample
