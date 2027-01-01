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
	"testing"

	"github.com/golang/geo/s1"
)

func TestHausdorffDistanceQueryResultAccessors(t *testing.T) {
	p1 := PointFromLatLng(LatLngFromDegrees(3, 4))
	p2 := PointFromLatLng(LatLngFromDegrees(5, 6))
	dSmall := s1.ChordAngleFromAngle(5 * s1.Degree)
	dLarge := s1.ChordAngleFromAngle(7 * s1.Degree)

	// d1 < d2: undirected Distance picks d2.
	drSmall := DirectedHausdorffResult{distance: dSmall, targetPoint: p1}
	drLarge := DirectedHausdorffResult{distance: dLarge, targetPoint: p2}
	r1 := HausdorffResult{targetToSource: drSmall, sourceToTarget: drLarge}

	if drSmall.Distance() != dSmall || drSmall.TargetPoint() != p1 {
		t.Errorf("drSmall = (%v, %v), want (%v, %v)", drSmall.Distance(), drSmall.TargetPoint(), dSmall, p1)
	}
	if r1.TargetToSource() != drSmall {
		t.Errorf("r1.TargetToSource() = %+v, want %+v", r1.TargetToSource(), drSmall)
	}
	if r1.SourceToTarget() != drLarge {
		t.Errorf("r1.SourceToTarget() = %+v, want %+v", r1.SourceToTarget(), drLarge)
	}
	if got := r1.Distance(); got != dLarge {
		t.Errorf("r1.Distance() [d1 < d2] = %v, want %v", got, dLarge)
	}

	// d1 > d2: undirected Distance picks d1.
	r2 := HausdorffResult{targetToSource: drLarge, sourceToTarget: drSmall}
	if got := r2.Distance(); got != dLarge {
		t.Errorf("r2.Distance() [d1 > d2] = %v, want %v", got, dLarge)
	}
}

func TestHausdorffDistanceQueryZeroValuesAndOptionImmutability(t *testing.T) {
	a := NewShapeIndex()
	a.Add(makePolygon("1:1, 1:2, 3.5:1.5", true))
	b := NewShapeIndex()
	b.Add(makePolygon("0:0, 0:3, 3:3, 3:0", true))

	const eps = 3.0e-3
	// Both zero-value HausdorffDistanceQuery and zero-value Options default to
	// IncludeInteriors = true (~0.5 deg distance instead of ~1.0 deg).
	var zeroQ HausdorffDistanceQuery
	if res, ok := zeroQ.DirectedResult(a, b); !ok || math.Abs(res.Distance().Angle().Degrees()-0.5) > eps {
		t.Errorf("zero HausdorffDistanceQuery.DirectedResult(a, b) = (%v deg, %v), want (~0.5 deg, true)",
			res.Distance().Angle().Degrees(), ok)
	}

	qZeroOpts := NewHausdorffDistanceQuery(&HausdorffDistanceQueryOptions{})
	if res, ok := qZeroOpts.DirectedResult(a, b); !ok || math.Abs(res.Distance().Angle().Degrees()-0.5) > eps {
		t.Errorf("NewHausdorffDistanceQuery(&Options{}).DirectedResult(a, b) = (%v deg, %v), want (~0.5 deg, true)",
			res.Distance().Angle().Degrees(), ok)
	}

	// Mutating opts after NewHausdorffDistanceQuery must not affect the query.
	opts := NewHausdorffDistanceQueryOptions().IncludeInteriors(true)
	qCopied := NewHausdorffDistanceQuery(opts)
	opts.IncludeInteriors(false)
	if res, ok := qCopied.DirectedResult(a, b); !ok || math.Abs(res.Distance().Angle().Degrees()-0.5) > eps {
		t.Errorf("query after caller mutated opts = (%v deg, %v), want (~0.5 deg, true)",
			res.Distance().Angle().Degrees(), ok)
	}
}

func TestHausdorffDistanceQueryNilAndEmptyIndexes(t *testing.T) {
	a := NewShapeIndex()
	a.Add(LaxPolylineFromPoints(parsePoints("0:0, 0:1")))
	emptyIdx := NewShapeIndex()

	// Index with Len() == 1 containing only an empty shape triggers maxDist < 0.
	emptyShapeIdx := NewShapeIndex()
	emptyShapeIdx.Add(LaxPolylineFromPoints(nil))

	q := NewHausdorffDistanceQuery(nil)
	pairs := []struct {
		name           string
		target, source *ShapeIndex
	}{
		{"nil, a", nil, a},
		{"a, nil", a, nil},
		{"nil, nil", nil, nil},
		{"empty, a", emptyIdx, a},
		{"a, empty", a, emptyIdx},
		{"emptyShape, a", emptyShapeIdx, a},
		{"a, emptyShape", a, emptyShapeIdx},
	}
	for _, tc := range pairs {
		if res, ok := q.DirectedResult(tc.target, tc.source); ok {
			t.Errorf("DirectedResult(%s) = (%+v, true), want false", tc.name, res)
		}
		if got := q.DirectedDistance(tc.target, tc.source); !got.IsInfinity() {
			t.Errorf("DirectedDistance(%s) = %v, want InfChordAngle", tc.name, got)
		}
		if got := q.IsDirectedDistanceLess(tc.target, tc.source, s1.StraightChordAngle); got {
			t.Errorf("IsDirectedDistanceLess(%s, Straight) = true, want false", tc.name)
		}
		if res, ok := q.Result(tc.target, tc.source); ok {
			t.Errorf("Result(%s) = (%+v, true), want false", tc.name, res)
		}
		if got := q.Distance(tc.target, tc.source); !got.IsInfinity() {
			t.Errorf("Distance(%s) = %v, want InfChordAngle", tc.name, got)
		}
		if got := q.IsDistanceLess(tc.target, tc.source, s1.StraightChordAngle); got {
			t.Errorf("IsDistanceLess(%s, Straight) = true, want false", tc.name)
		}
	}
}

func TestHausdorffDistanceQuerySimplePolylines(t *testing.T) {
	a0 := parsePoints("0:0, 0:1, 0:1.5")
	a1 := parsePoints("0:2, 0:1.5, -10:1")
	b0 := parsePoints("1:0, 1:1, 3:2")

	a := NewShapeIndex()
	a.Add(LaxPolylineFromPoints(a0))
	a.Add(LaxPolylineFromPoints(a1))

	b := NewShapeIndex()
	b.Add(LaxPolylineFromPoints(b0))

	// Directed a->b achieved at a1[2] and b0[1]; directed b->a at b0[2] and a1[0].
	wantAToB := ChordAngleBetweenPoints(a1[2], b0[1])
	wantBToA := ChordAngleBetweenPoints(b0[2], a1[0])

	q := NewHausdorffDistanceQuery(nil)

	if q.IsDirectedDistanceLess(a, b, s1.NegativeChordAngle) {
		t.Errorf("IsDirectedDistanceLess(a, b, NegativeChordAngle) = true, want false")
	}

	// Verify removed shape slots (nil entries in ShapeIndex.shapes) are skipped cleanly.
	withRemoved := NewShapeIndex()
	removed := LaxPolylineFromPoints(parsePoints("50:50, 51:51"))
	withRemoved.Add(removed)
	withRemoved.Add(LaxPolylineFromPoints(a0))
	withRemoved.Add(LaxPolylineFromPoints(a1))
	withRemoved.Remove(removed)
	if got := q.DirectedDistance(withRemoved, b); !float64Eq(got.Angle().Degrees(), wantAToB.Angle().Degrees()) {
		t.Errorf("DirectedDistance(withRemoved, b) = %v deg, want %v deg", got.Angle().Degrees(), wantAToB.Angle().Degrees())
	}

	dirAB, ok := q.DirectedResult(a, b)
	if !ok {
		t.Fatalf("DirectedResult(a, b) ok = false, want true")
	}
	dirBA, ok := q.DirectedResult(b, a)
	if !ok {
		t.Fatalf("DirectedResult(b, a) ok = false, want true")
	}
	distAB := q.DirectedDistance(a, b)

	if !float64Eq(dirAB.Distance().Angle().Degrees(), wantAToB.Angle().Degrees()) {
		t.Errorf("DirectedResult(a, b).Distance() = %v deg, want %v deg", dirAB.Distance().Angle().Degrees(), wantAToB.Angle().Degrees())
	}
	if !float64Eq(distAB.Angle().Degrees(), wantAToB.Angle().Degrees()) {
		t.Errorf("DirectedDistance(a, b) = %v deg, want %v deg", distAB.Angle().Degrees(), wantAToB.Angle().Degrees())
	}
	if !float64Eq(dirBA.Distance().Angle().Degrees(), wantBToA.Angle().Degrees()) {
		t.Errorf("DirectedResult(b, a).Distance() = %v deg, want %v deg", dirBA.Distance().Angle().Degrees(), wantBToA.Angle().Degrees())
	}

	// Exact inclusive <= boundary checks for IsDirectedDistanceLess.
	if !q.IsDirectedDistanceLess(a, b, distAB) {
		t.Errorf("IsDirectedDistanceLess(a, b, distAB) = false, want true (inclusive <=)")
	}
	if q.IsDirectedDistanceLess(a, b, distAB.Predecessor()) {
		t.Errorf("IsDirectedDistanceLess(a, b, distAB.Predecessor()) = true, want false")
	}
	if !q.IsDirectedDistanceLess(a, b, distAB.Add(s1.ChordAngleFromAngle(1*s1.Degree))) {
		t.Errorf("IsDirectedDistanceLess(a, b, distAB+1deg) = false, want true")
	}
	if q.IsDirectedDistanceLess(a, b, distAB.Sub(s1.ChordAngleFromAngle(1*s1.Degree))) {
		t.Errorf("IsDirectedDistanceLess(a, b, distAB-1deg) = true, want false")
	}

	// Undirected checks.
	ab, ok := q.Result(a, b)
	if !ok {
		t.Fatalf("Result(a, b) ok = false, want true")
	}
	ba, ok := q.Result(b, a)
	if !ok {
		t.Fatalf("Result(b, a) ok = false, want true")
	}
	bb, ok := q.Result(b, b)
	if !ok {
		t.Fatalf("Result(b, b) ok = false, want true")
	}
	if !float64Eq(ab.Distance().Angle().Degrees(), ba.Distance().Angle().Degrees()) {
		t.Errorf("Result(a, b).Distance() = %v, Result(b, a).Distance() = %v, want equal", ab.Distance(), ba.Distance())
	}
	if bb.Distance() != 0 {
		t.Errorf("Result(b, b).Distance() = %v, want 0", bb.Distance())
	}
	if got := q.Distance(b, a); got != ba.Distance() {
		t.Errorf("Distance(b, a) = %v, want %v", got, ba.Distance())
	}

	// Exact inclusive <= boundary checks for IsDistanceLess.
	if !q.IsDistanceLess(a, b, ab.Distance()) {
		t.Errorf("IsDistanceLess(a, b, dist) = false, want true (inclusive <=)")
	}
	if q.IsDistanceLess(a, b, ab.Distance().Predecessor()) {
		t.Errorf("IsDistanceLess(a, b, dist.Predecessor()) = true, want false")
	}

	larger := max(dirAB.Distance().Angle().Radians(), dirBA.Distance().Angle().Radians())
	smaller := min(dirAB.Distance().Angle().Radians(), dirBA.Distance().Angle().Radians())
	avg := 0.5 * (larger + smaller)

	if !q.IsDistanceLess(a, b, s1.ChordAngleFromAngle(s1.Angle(larger+0.001))) {
		t.Errorf("IsDistanceLess(a, b, larger+0.001) = false, want true")
	}
	if q.IsDistanceLess(a, b, s1.ChordAngleFromAngle(s1.Angle(avg))) {
		t.Errorf("IsDistanceLess(a, b, avg) = true, want false")
	}
	if q.IsDistanceLess(a, b, s1.ChordAngleFromAngle(s1.Angle(smaller-0.001))) {
		t.Errorf("IsDistanceLess(a, b, smaller-0.001) = true, want false")
	}
	if !q.IsDistanceLess(b, b, 0) {
		t.Errorf("IsDistanceLess(b, b, 0) = false, want true")
	}
}

func TestHausdorffDistanceQueryPointVectorShape(t *testing.T) {
	aPts := parsePoints("2:0, 0:1, 1:2, 0:3, 0:4")
	bPts := parsePoints("-1:2, -0.5:0.5, -0.5:3.5")

	a := NewShapeIndex()
	a.Add(LaxPolylineFromPoints(aPts))

	b := NewShapeIndex()
	pv := PointVector(bPts)
	b.Add(&pv)

	q := NewHausdorffDistanceQuery(nil)

	wantAToB := ChordAngleBetweenPoints(aPts[0], bPts[1])
	wantBToA := ChordAngleBetweenPoints(bPts[0], aPts[3])
	wantAB := max(wantAToB, wantBToA)

	dirAB, ok := q.DirectedResult(a, b)
	if !ok {
		t.Fatalf("DirectedResult(a, b) ok = false, want true")
	}
	dirBA, ok := q.DirectedResult(b, a)
	if !ok {
		t.Fatalf("DirectedResult(b, a) ok = false, want true")
	}
	gotAB := q.Distance(a, b)

	if gotAB.IsInfinity() || !float64Eq(gotAB.Angle().Degrees(), wantAB.Angle().Degrees()) {
		t.Errorf("Distance(a, b) = %v deg, want %v deg", gotAB.Angle().Degrees(), wantAB.Angle().Degrees())
	}
	if !float64Eq(dirAB.Distance().Angle().Degrees(), wantAToB.Angle().Degrees()) || dirAB.TargetPoint() != aPts[0] {
		t.Errorf("DirectedResult(a, b) = (%v deg, %v), want (%v deg, %v)",
			dirAB.Distance().Angle().Degrees(), dirAB.TargetPoint(), wantAToB.Angle().Degrees(), aPts[0])
	}
	if !float64Eq(dirBA.Distance().Angle().Degrees(), wantBToA.Angle().Degrees()) || dirBA.TargetPoint() != bPts[0] {
		t.Errorf("DirectedResult(b, a) = (%v deg, %v), want (%v deg, %v)",
			dirBA.Distance().Angle().Degrees(), dirBA.TargetPoint(), wantBToA.Angle().Degrees(), bPts[0])
	}

	if !q.IsDirectedDistanceLess(a, b, s1.ChordAngleFromAngle(s1.Angle(wantAToB.Angle().Degrees()+0.01)*s1.Degree)) {
		t.Errorf("IsDirectedDistanceLess(a, b, wantAToB+0.01deg) = false, want true")
	}
	if q.IsDirectedDistanceLess(a, b, s1.ChordAngleFromAngle(s1.Angle(wantAToB.Angle().Degrees()-0.01)*s1.Degree)) {
		t.Errorf("IsDirectedDistanceLess(a, b, wantAToB-0.01deg) = true, want false")
	}
	if !q.IsDirectedDistanceLess(b, a, s1.ChordAngleFromAngle(s1.Angle(wantBToA.Angle().Degrees()+0.01)*s1.Degree)) {
		t.Errorf("IsDirectedDistanceLess(b, a, wantBToA+0.01deg) = false, want true")
	}
	if q.IsDirectedDistanceLess(b, a, s1.ChordAngleFromAngle(s1.Angle(wantBToA.Angle().Degrees()-0.01)*s1.Degree)) {
		t.Errorf("IsDirectedDistanceLess(b, a, wantBToA-0.01deg) = true, want false")
	}
	if !q.IsDistanceLess(a, b, s1.ChordAngleFromAngle(s1.Angle(wantAB.Angle().Degrees()+0.01)*s1.Degree)) {
		t.Errorf("IsDistanceLess(a, b, wantAB+0.01deg) = false, want true")
	}
	if q.IsDistanceLess(b, a, s1.ChordAngleFromAngle(s1.Angle(wantBToA.Angle().Degrees()-0.01)*s1.Degree)) {
		t.Errorf("IsDistanceLess(b, a, wantBToA-0.01deg) = true, want false")
	}
}

func TestHausdorffDistanceQueryOverlappingPolygons(t *testing.T) {
	a := NewShapeIndex()
	a.Add(makePolygon("1:1, 1:2, 3.5:1.5", true))

	b := NewShapeIndex()
	b.Add(makePolygon("0:0, 0:3, 3:3, 3:0", true))

	c := NewShapeIndex()
	c.Add(makePolygon("0:0, 0:2, 3:0", true))

	const eps = 3.0e-3

	// Without interiors: distance achieved at interior vertex (1:2) ~1 deg from boundary.
	qNoInt := NewHausdorffDistanceQuery(NewHausdorffDistanceQueryOptions().IncludeInteriors(false))
	res1, ok := qNoInt.DirectedResult(a, b)
	if !ok {
		t.Fatalf("DirectedResult(a, b) [IncludeInteriors=false] ok = false, want true")
	}
	if math.Abs(res1.Distance().Angle().Degrees()-1.0) > eps {
		t.Errorf("DirectedResult(a, b) [IncludeInteriors=false] = %v deg, want 1.0 +/- %v", res1.Distance().Angle().Degrees(), eps)
	}
	if wantPt := PointFromLatLng(LatLngFromDegrees(1, 2)); res1.TargetPoint() != wantPt {
		t.Errorf("DirectedResult(a, b).TargetPoint() [IncludeInteriors=false] = %v, want %v", res1.TargetPoint(), wantPt)
	}
	if !qNoInt.IsDirectedDistanceLess(c, b, s1.ChordAngleFromAngle(s1.Angle(1.0+eps)*s1.Degree)) {
		t.Errorf("IsDirectedDistanceLess(c, b, 1+eps) [IncludeInteriors=false] = false, want true")
	}

	// With interiors: distance achieved at outside vertex (3.5:1.5) ~0.5 deg from boundary.
	qInt := NewHausdorffDistanceQuery(NewHausdorffDistanceQueryOptions().IncludeInteriors(true))
	res2, ok := qInt.DirectedResult(a, b)
	if !ok {
		t.Fatalf("DirectedResult(a, b) [IncludeInteriors=true] ok = false, want true")
	}
	if math.Abs(res2.Distance().Angle().Degrees()-0.5) > eps {
		t.Errorf("DirectedResult(a, b) [IncludeInteriors=true] = %v deg, want 0.5 +/- %v", res2.Distance().Angle().Degrees(), eps)
	}
	if wantPt := PointFromLatLng(LatLngFromDegrees(3.5, 1.5)); res2.TargetPoint() != wantPt {
		t.Errorf("DirectedResult(a, b).TargetPoint() [IncludeInteriors=true] = %v, want %v", res2.TargetPoint(), wantPt)
	}
	if !qInt.IsDirectedDistanceLess(c, b, s1.ChordAngleFromAngle(s1.Angle(eps)*s1.Degree)) {
		t.Errorf("IsDirectedDistanceLess(c, b, eps) [IncludeInteriors=true] = false, want true")
	}
}

func TestHausdorffDistanceQueryWholeWorld(t *testing.T) {
	a := NewShapeIndex()
	pv := PointVector(parsePoints("1:1"))
	a.Add(&pv)

	b := NewShapeIndex()
	b.Add(FullPolygon())

	q := NewHausdorffDistanceQuery(NewHausdorffDistanceQueryOptions().IncludeInteriors(true))

	// Point to full world with interiors: distance 0.
	resAB, ok := q.DirectedResult(a, b)
	if !ok || resAB.Distance() != 0 {
		t.Errorf("DirectedResult(point, full) [IncludeInteriors=true] = (%+v, %v), want (dist=0, true)", resAB, ok)
	}

	// Point to full world without interiors: FullPolygon has 0 boundary edges -> ok == false.
	qNoInt := NewHausdorffDistanceQuery(NewHausdorffDistanceQueryOptions().IncludeInteriors(false))
	if res, ok := qNoInt.DirectedResult(a, b); ok {
		t.Errorf("DirectedResult(point, full) [IncludeInteriors=false] = (%+v, true), want false", res)
	}
	if got := qNoInt.DirectedDistance(a, b); !got.IsInfinity() {
		t.Errorf("DirectedDistance(point, full) [IncludeInteriors=false] = %v, want InfChordAngle", got)
	}
	if qNoInt.IsDirectedDistanceLess(a, b, s1.InfChordAngle()) {
		t.Errorf("IsDirectedDistanceLess(point, full, Inf) [IncludeInteriors=false] = true, want false")
	}

	// Full world (0 vertices) to point: no result.
	if _, ok := q.DirectedResult(b, a); ok {
		t.Errorf("DirectedResult(full, point) ok = true, want false")
	}
	if _, ok := q.Result(b, a); ok {
		t.Errorf("Result(full, point) ok = true, want false")
	}
	if _, ok := q.Result(a, b); ok {
		t.Errorf("Result(point, full) ok = true, want false")
	}

	if !q.IsDirectedDistanceLess(a, b, 0) {
		t.Errorf("IsDirectedDistanceLess(point, full, 0) = false, want true")
	}
	if q.IsDirectedDistanceLess(b, a, s1.InfChordAngle()) {
		t.Errorf("IsDirectedDistanceLess(full, point, Inf) = true, want false")
	}
	if q.IsDistanceLess(a, b, s1.InfChordAngle()) {
		t.Errorf("IsDistanceLess(point, full, Inf) = true, want false")
	}

	// Full world to full world: no vertices -> ok == false.
	b2 := NewShapeIndex()
	b2.Add(FullPolygon())
	if _, ok := q.Result(b, b2); ok {
		t.Errorf("Result(full, full2) ok = true, want false")
	}
	if _, ok := q.Result(b, b); ok {
		t.Errorf("Result(full, full) ok = true, want false")
	}
	if q.IsDistanceLess(b, b2, s1.InfChordAngle()) {
		t.Errorf("IsDistanceLess(full, full2, Inf) = true, want false")
	}
	if q.IsDistanceLess(b, b, s1.InfChordAngle()) {
		t.Errorf("IsDistanceLess(full, full, Inf) = true, want false")
	}
}

func TestHausdorffDistanceQueryIndexedLargePolygons(t *testing.T) {
	// Use > 30 edges (64 vertices each) so ClosestEdgeQuery takes the indexed
	// path rather than brute force, and leave source unbuilt to verify lazy build.
	loopA := RegularLoop(parsePoint("0:0"), 5*s1.Degree, 64)
	loopB := RegularLoop(parsePoint("0:2"), 5*s1.Degree, 64)

	target := NewShapeIndex()
	target.Add(loopA)
	source := NewShapeIndex()
	source.Add(loopB) // intentionally unbuilt

	q := NewHausdorffDistanceQuery(NewHausdorffDistanceQueryOptions().IncludeInteriors(true))
	got, ok := q.DirectedResult(target, source)
	if !ok {
		t.Fatalf("DirectedResult(64-gon A, unbuilt 64-gon B) ok = false, want true")
	}

	// Compare against a brute-force ClosestEdgeQuery oracle over every vertex of loopA.
	bfOpts := NewClosestEdgeQueryOptions().MaxResults(1).IncludeInteriors(true).UseBruteForce(true)
	bfQuery := NewClosestEdgeQuery(source, bfOpts)
	want := s1.NegativeChordAngle
	for _, v := range loopA.Vertices() {
		d := bfQuery.Distance(NewMinDistanceToPointTarget(v))
		if d > want {
			want = d
		}
	}
	if !float64Near(got.Distance().Angle().Degrees(), want.Angle().Degrees(), 1e-12) {
		t.Errorf("DirectedResult(64-gon A, unbuilt 64-gon B) = %v deg, want %v deg",
			got.Distance().Angle().Degrees(), want.Angle().Degrees())
	}
	if !q.IsDirectedDistanceLess(target, source, got.Distance()) {
		t.Errorf("IsDirectedDistanceLess(64-gon A, 64-gon B, dist) = false, want true")
	}
	if q.IsDirectedDistanceLess(target, source, got.Distance().Predecessor()) {
		t.Errorf("IsDirectedDistanceLess(64-gon A, 64-gon B, dist.Predecessor()) = true, want false")
	}
}

func BenchmarkHausdorffDistanceQueryPolygons(b *testing.B) {
	a := NewShapeIndex()
	a.Add(RegularLoop(parsePoint("10:20"), 5*s1.Degree, 256))
	a.Build()

	s := NewShapeIndex()
	s.Add(RegularLoop(parsePoint("10.5:20.5"), 5*s1.Degree, 256))
	s.Build()

	q := NewHausdorffDistanceQuery(nil)
	b.ReportAllocs()
	for b.Loop() {
		_ = q.Distance(a, s)
	}
}
