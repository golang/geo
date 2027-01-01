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

import "github.com/golang/geo/s1"

// HausdorffDistanceQueryOptions holds options for HausdorffDistanceQuery.
//
// The zero value is valid and enables IncludeInteriors (matching C++).
// Options can be chained builder-style:
//
//	opts := NewHausdorffDistanceQueryOptions().IncludeInteriors(false)
//	q := NewHausdorffDistanceQuery(opts)
type HausdorffDistanceQueryOptions struct {
	excludeInteriors bool
}

// NewHausdorffDistanceQueryOptions returns default options for
// HausdorffDistanceQuery (with IncludeInteriors enabled, matching C++).
func NewHausdorffDistanceQueryOptions() *HausdorffDistanceQueryOptions {
	return &HausdorffDistanceQueryOptions{}
}

// IncludeInteriors controls whether distances are computed to polygon
// interiors in the source index in addition to boundaries (true by default).
func (o *HausdorffDistanceQueryOptions) IncludeInteriors(v bool) *HausdorffDistanceQueryOptions {
	o.excludeInteriors = !v
	return o
}

// DirectedHausdorffResult stores the result of a directed discrete Hausdorff
// distance query from a target ShapeIndex to a source ShapeIndex.
type DirectedHausdorffResult struct {
	distance    s1.ChordAngle
	targetPoint Point
}

// Distance returns the directed Hausdorff distance.
func (r DirectedHausdorffResult) Distance() s1.ChordAngle { return r.distance }

// TargetPoint returns the vertex on the target index where the directed
// Hausdorff distance is achieved.
func (r DirectedHausdorffResult) TargetPoint() Point { return r.targetPoint }

// HausdorffResult stores the result of an undirected discrete Hausdorff
// distance query, consisting of both forward and reverse directed results.
type HausdorffResult struct {
	targetToSource DirectedHausdorffResult
	sourceToTarget DirectedHausdorffResult
}

// Distance returns the undirected Hausdorff distance, which is the maximum of
// the two directed Hausdorff distances.
func (r HausdorffResult) Distance() s1.ChordAngle {
	return max(r.targetToSource.distance, r.sourceToTarget.distance)
}

// TargetToSource returns the forward directed result (target to source).
func (r HausdorffResult) TargetToSource() DirectedHausdorffResult { return r.targetToSource }

// SourceToTarget returns the reverse directed result (source to target).
func (r HausdorffResult) SourceToTarget() DirectedHausdorffResult { return r.sourceToTarget }

// HausdorffDistanceQuery computes discrete Hausdorff distances between two
// ShapeIndex geometries.
//
// Discrete directed Hausdorff distance from target A to source B is the
// maximum, over all vertices of A, of the closest point distance from the
// vertex to B (including edge interiors and, when IncludeInteriors is true,
// polygon interiors). The undirected Hausdorff distance between A and B is the
// maximum of the directed distances from A to B and from B to A.
//
// The zero value is ready to use with default options (IncludeInteriors = true).
type HausdorffDistanceQuery struct {
	opts HausdorffDistanceQueryOptions
}

// NewHausdorffDistanceQuery returns a HausdorffDistanceQuery configured with
// opts. If opts is nil, default options (IncludeInteriors = true) are used.
func NewHausdorffDistanceQuery(opts *HausdorffDistanceQueryOptions) *HausdorffDistanceQuery {
	if opts == nil {
		return &HausdorffDistanceQuery{}
	}
	return &HausdorffDistanceQuery{opts: *opts}
}

// DirectedResult computes the discrete directed Hausdorff distance from target
// to source. Returns (result, false) if either index is nil or has no
// queryable geometry (for example, an empty index or a full polygon with no
// vertices as the target).
func (q *HausdorffDistanceQuery) DirectedResult(target, source *ShapeIndex) (DirectedHausdorffResult, bool) {
	return q.directedResult(target, source, s1.InfChordAngle())
}

// DirectedDistance returns the discrete directed Hausdorff distance from
// target to source, or s1.InfChordAngle() if DirectedResult returns ok == false.
func (q *HausdorffDistanceQuery) DirectedDistance(target, source *ShapeIndex) s1.ChordAngle {
	if r, ok := q.DirectedResult(target, source); ok {
		return r.distance
	}
	return s1.InfChordAngle()
}

// IsDirectedDistanceLess reports whether the directed Hausdorff distance from
// target to source is at most limit (inclusive, matching C++
// S2HausdorffDistanceQuery::IsDirectedDistanceLess). Returns false if either
// index is empty or nil, or has no queryable geometry.
func (q *HausdorffDistanceQuery) IsDirectedDistanceLess(target, source *ShapeIndex, limit s1.ChordAngle) bool {
	_, ok := q.directedResult(target, source, limit)
	return ok
}

// Result computes the undirected discrete Hausdorff distance between target
// and source. Returns (result, false) if either directed query has no result.
func (q *HausdorffDistanceQuery) Result(target, source *ShapeIndex) (HausdorffResult, bool) {
	t2s, ok := q.DirectedResult(target, source)
	if !ok {
		return HausdorffResult{}, false
	}
	s2t, ok := q.DirectedResult(source, target)
	if !ok {
		return HausdorffResult{}, false
	}
	return HausdorffResult{
		targetToSource: t2s,
		sourceToTarget: s2t,
	}, true
}

// Distance returns the undirected discrete Hausdorff distance between target
// and source, or s1.InfChordAngle() if Result returns ok == false.
func (q *HausdorffDistanceQuery) Distance(target, source *ShapeIndex) s1.ChordAngle {
	if r, ok := q.Result(target, source); ok {
		return r.Distance()
	}
	return s1.InfChordAngle()
}

// IsDistanceLess reports whether the undirected discrete Hausdorff distance
// between target and source is at most limit (inclusive, matching C++
// S2HausdorffDistanceQuery::IsDistanceLess).
func (q *HausdorffDistanceQuery) IsDistanceLess(target, source *ShapeIndex, limit s1.ChordAngle) bool {
	return q.IsDirectedDistanceLess(target, source, limit) &&
		q.IsDirectedDistanceLess(source, target, limit)
}

func (q *HausdorffDistanceQuery) directedResult(target, source *ShapeIndex, limit s1.ChordAngle) (DirectedHausdorffResult, bool) {
	if target == nil || source == nil || target.Len() == 0 || source.Len() == 0 || limit < 0 {
		return DirectedHausdorffResult{}, false
	}

	opts := NewClosestEdgeQueryOptions().
		MaxResults(1).
		IncludeInteriors(!q.opts.excludeInteriors)
	closest := NewClosestEdgeQuery(source, opts)

	maxDist := s1.NegativeChordAngle
	var targetPoint, sourcePoint Point
	exceeded := false

	visitIndexVertices(target, func(v Point) bool {
		updateHausdorffMaxDistance(v, closest, &maxDist, &targetPoint, &sourcePoint)
		if maxDist > limit {
			exceeded = true
			return false
		}
		return true
	})

	if exceeded || maxDist < 0 {
		return DirectedHausdorffResult{}, false
	}
	return DirectedHausdorffResult{
		distance:    maxDist,
		targetPoint: targetPoint,
	}, true
}

func updateHausdorffMaxDistance(point Point, closest *EdgeQuery, maxDist *s1.ChordAngle, targetPoint, sourcePoint *Point) {
	// If we already have a valid lower bound maxDist, skip this point whenever
	// its distance to the previously matched sourcePoint is at most maxDist.
	if *maxDist >= 0 && CompareDistance(point, *sourcePoint, *maxDist) <= 0 {
		return
	}

	target := NewMinDistanceToPointTarget(point)
	res := closest.FindEdge(target)
	if !res.IsEmpty() && *maxDist < res.Distance() {
		*maxDist = res.Distance()
		*targetPoint = point
		*sourcePoint = closest.Project(point, res)
	}
}

func visitIndexVertices(idx *ShapeIndex, fn func(Point) bool) {
	for shapeID := int32(0); shapeID < idx.nextID; shapeID++ {
		shape := idx.shapes[shapeID]
		if shape == nil {
			continue
		}
		dim := shape.Dimension()
		for c := range shape.NumChains() {
			ch := shape.Chain(c)
			if ch.Length == 0 {
				continue
			}
			for j := range ch.Length {
				edge := shape.ChainEdge(c, j)
				if !fn(edge.V0) {
					return
				}
				if j == ch.Length-1 && dim == 1 {
					if !fn(edge.V1) {
						return
					}
				}
			}
		}
	}
}
