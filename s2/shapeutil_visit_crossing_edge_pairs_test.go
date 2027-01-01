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
	"maps"
	"strings"
	"testing"
)

func TestVisitCrossingEdgePairsTypes(t *testing.T) {
	// A 4-vertex valid closed loop has 4 vertex-sharing pairs: (0,1), (1,2),
	// (2,3), and wrap-around (0,3), and 0 interior crossings.
	validLoop := makeLoop("0:0, 0:10, 10:10, 10:0")
	// A 4-vertex bowtie has the same 4 vertex-sharing pairs plus an interior
	// crossing between edges 1 (0:4 -> 4:0) and 3 (4:4 -> 0:0).
	bowtie := makeLoop("0:0, 0:4, 4:0, 4:4")

	// Map values record the expected isInterior flag for each reported edge pair.
	tests := []struct {
		name         string
		loop         *Loop
		crossingType CrossingType
		wantPairs    map[[2]int32]bool
	}{
		{
			name:         "valid_loop_interior",
			loop:         validLoop,
			crossingType: CrossingTypeInterior,
			wantPairs:    map[[2]int32]bool{},
		},
		{
			// NonAdjacent skips consecutive (AB, BC) pairs (0,1), (1,2), (2,3)
			// but still visits wrap-around (0,3) where a.V0 == b.V1.
			name:         "valid_loop_non_adjacent",
			loop:         validLoop,
			crossingType: CrossingTypeNonAdjacent,
			wantPairs:    map[[2]int32]bool{{0, 3}: false},
		},
		{
			name:         "valid_loop_all",
			loop:         validLoop,
			crossingType: CrossingTypeAll,
			wantPairs: map[[2]int32]bool{
				{0, 1}: false,
				{1, 2}: false,
				{2, 3}: false,
				{0, 3}: false,
			},
		},
		{
			name:         "bowtie_interior",
			loop:         bowtie,
			crossingType: CrossingTypeInterior,
			wantPairs:    map[[2]int32]bool{{1, 3}: true},
		},
		{
			name:         "bowtie_non_adjacent",
			loop:         bowtie,
			crossingType: CrossingTypeNonAdjacent,
			wantPairs: map[[2]int32]bool{
				{0, 3}: false,
				{1, 3}: true,
			},
		},
		{
			name:         "bowtie_all",
			loop:         bowtie,
			crossingType: CrossingTypeAll,
			wantPairs: map[[2]int32]bool{
				{0, 1}: false,
				{1, 2}: false,
				{2, 3}: false,
				{0, 3}: false,
				{1, 3}: true,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			index := NewShapeIndex()
			index.Add(tc.loop)
			gotPairs := make(map[[2]int32]bool)
			ok := visitCrossingEdgePairs(index, tc.crossingType, func(a, b ShapeEdge, isInterior bool) bool {
				pair := [2]int32{a.ID.EdgeID, b.ID.EdgeID}
				if prev, seen := gotPairs[pair]; seen && prev != isInterior {
					t.Errorf("pair %v reported conflicting isInterior (%v vs %v)", pair, prev, isInterior)
				}
				gotPairs[pair] = isInterior
				return true
			})
			if !ok {
				t.Errorf("visitCrossingEdgePairs(%s, %v) = false, want true", tc.name, tc.crossingType)
			}
			if !maps.Equal(gotPairs, tc.wantPairs) {
				t.Errorf("visitCrossingEdgePairs(%s, %v) pairs = %v, want %v", tc.name, tc.crossingType, gotPairs, tc.wantPairs)
			}
		})
	}
}

func TestVisitCrossingEdgePairsEarlyTermination(t *testing.T) {
	// Self-intersecting bowtie loop has multiple crossing/vertex pairs; returning
	// false on the first callback must stop traversal and return false.
	bowtie := makeLoop("0:0, 0:4, 4:0, 4:4")
	index := NewShapeIndex()
	index.Add(bowtie)

	calls := 0
	got := visitCrossingEdgePairs(index, CrossingTypeAll, func(a, b ShapeEdge, isInterior bool) bool {
		calls++
		return false
	})
	if got {
		t.Errorf("visitCrossingEdgePairs(bowtie, CrossingTypeAll) = true, want false on early stop")
	}
	if calls != 1 {
		t.Errorf("visitCrossingEdgePairs(bowtie, CrossingTypeAll) visitor calls = %d, want 1", calls)
	}
}

func TestVisitCrossingEdgePairsClosedPolylineRing(t *testing.T) {
	// An open Polyline forming a closed ring (v0 -> v1 -> v2 -> v0) has edge 0
	// (v0->v1) and edge 2 (v2->v0) meeting at v0. Under CrossingTypeNonAdjacent,
	// pair (0, 2) must be reported (not erroneously skipped as a closed-chain wrap).
	pts := parsePoints("0:0, 0:5, 5:5, 0:0")
	poly := Polyline(pts)
	index := NewShapeIndex()
	index.Add(&poly)

	sawRingClosure := false
	ok := visitCrossingEdgePairs(index, CrossingTypeNonAdjacent, func(a, b ShapeEdge, isInterior bool) bool {
		if a.ID.EdgeID == 0 && b.ID.EdgeID == 2 && !isInterior {
			sawRingClosure = true
		}
		return true
	})
	if !ok {
		t.Errorf("visitCrossingEdgePairs(closedPolyline, CrossingTypeNonAdjacent) = false, want true")
	}
	if !sawRingClosure {
		t.Errorf("visitCrossingEdgePairs(closedPolyline, CrossingTypeNonAdjacent) did not report ring-closure pair (0, 2)")
	}
}

func TestFindSelfIntersectionNonZeroShapeID(t *testing.T) {
	// Removing shape 0 before adding a self-intersecting loop assigns shape ID 1;
	// findSelfIntersection must look up shapes by ShapeID rather than hardcoding 0.
	index := NewShapeIndex()
	placeholder := makeLoop("10:10, 10:11, 11:11")
	index.Add(placeholder)
	index.Remove(placeholder)

	bowtie := makeLoop("0:0, 0:4, 4:0, 4:4")
	index.Add(bowtie)
	if index.Shape(0) != nil {
		t.Fatalf("index.Shape(0) = %v, want nil after removal", index.Shape(0))
	}
	if index.Shape(1) != bowtie {
		t.Fatalf("index.Shape(1) = %v, want bowtie loop", index.Shape(1))
	}

	err := findSelfIntersection(index)
	if err == nil || !strings.Contains(err.Error(), "crosses") {
		t.Errorf("findSelfIntersection(nonZeroShapeIDIndex) = %v, want error containing %q", err, "crosses")
	}
}
