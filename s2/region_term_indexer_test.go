// Copyright 2026 Google LLC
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
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func intersectingDocIDs(coverings []CellUnion, q CellUnion) map[int]struct{} {
	want := make(map[int]struct{})
	for j, cov := range coverings {
		if q.Intersects(cov) {
			want[j] = struct{}{}
		}
	}
	return want
}

func matchedDocIDs(index map[string][]int, terms []string) map[int]struct{} {
	got := make(map[int]struct{})
	for _, term := range terms {
		for _, docID := range index[term] {
			got[docID] = struct{}{}
		}
	}
	return got
}

func TestTermIndexerDefaults(t *testing.T) {
	wantRI := &RegionTermIndexer{
		MinLevel: 4,
		MaxLevel: 16,
		LevelMod: 1,
		MaxCells: 8,
		marker:   '$',
	}
	if diff := cmp.Diff(wantRI, NewRegionTermIndexer(), cmp.AllowUnexported(RegionTermIndexer{})); diff != "" {
		t.Errorf("NewRegionTermIndexer() diff (-want +got):\n%s", diff)
	}
	if got := (&RegionTermIndexer{}).Marker(); got != '$' {
		t.Errorf("zero RegionTermIndexer.Marker() = %q, want '$'", got)
	}
	if got := NewRegionTermIndexer().Marker(); got != '$' {
		t.Errorf("NewRegionTermIndexer().Marker() = %q, want '$'", got)
	}

	wantPI := &PointTermIndexer{
		MinLevel: 4,
		MaxLevel: 16,
		LevelMod: 1,
		MaxCells: 8,
	}
	if diff := cmp.Diff(wantPI, NewPointTermIndexer()); diff != "" {
		t.Errorf("NewPointTermIndexer() diff (-want +got):\n%s", diff)
	}
}

func TestRegionTermIndexerRandomCaps(t *testing.T) {
	const iters = 400

	tests := []struct {
		name    string
		indexer *RegionTermIndexer
		seed    int64
	}{
		{
			name: "optimize_time",
			indexer: &RegionTermIndexer{
				MinLevel: 0,
				MaxLevel: 16,
				LevelMod: 1,
				MaxCells: 20,
			},
			seed: 1,
		},
		{
			name: "optimize_time_with_level_mod",
			indexer: &RegionTermIndexer{
				MinLevel: 6,
				MaxLevel: 12,
				LevelMod: 3,
				MaxCells: 8,
			},
			seed: 4,
		},
		{
			name: "optimize_space",
			indexer: &RegionTermIndexer{
				MinLevel:         4,
				MaxLevel:         MaxLevel,
				LevelMod:         1,
				MaxCells:         8,
				OptimizeForSpace: true,
			},
			seed: 5,
		},
		{
			name: "optimize_space_with_level_mod",
			indexer: &RegionTermIndexer{
				MinLevel:         6,
				MaxLevel:         12,
				LevelMod:         3,
				MaxCells:         8,
				OptimizeForSpace: true,
			},
			seed: 9,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(tc.seed))
			ri := tc.indexer
			rc := &RegionCoverer{
				MinLevel: ri.MinLevel,
				MaxLevel: ri.MaxLevel,
				LevelMod: ri.LevelMod,
				MaxCells: ri.MaxCells,
			}
			minArea := 0.3 * AvgAreaMetric.Value(rc.MaxLevel)
			maxArea := 4.0 * AvgAreaMetric.Value(rc.MinLevel)

			coverings := make([]CellUnion, iters)
			index := make(map[string][]int)
			for i := range iters {
				c := randomCap(minArea, maxArea, rng)
				coverings[i] = rc.Covering(c)
				for _, term := range ri.IndexTerms(c, "") {
					index[term] = append(index[term], i)
				}
			}

			for i := range iters {
				c := randomCap(minArea, maxArea, rng)
				want := intersectingDocIDs(coverings, rc.Covering(c))
				got := matchedDocIDs(index, ri.QueryTerms(c, ""))
				if diff := cmp.Diff(want, got); diff != "" {
					t.Fatalf("QueryTerms(%v, %q) (query %d) matched docs diff (-want +got):\n%s", c, "", i, diff)
				}
			}
		})
	}
}

func TestRegionTermIndexerRandomCapsPointQueries(t *testing.T) {
	const iters = 400

	tests := []struct {
		name    string
		indexer *RegionTermIndexer
		seed    int64
	}{
		{
			name: "optimize_time",
			indexer: &RegionTermIndexer{
				MinLevel: 0,
				MaxLevel: 16,
				LevelMod: 1,
				MaxCells: 20,
			},
			seed: 2,
		},
		{
			name: "optimize_space",
			indexer: &RegionTermIndexer{
				MinLevel:         0,
				MaxLevel:         16,
				LevelMod:         1,
				MaxCells:         20,
				OptimizeForSpace: true,
			},
			seed: 3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(tc.seed))
			ri := tc.indexer
			rc := &RegionCoverer{
				MinLevel: ri.MinLevel,
				MaxLevel: ri.MaxLevel,
				LevelMod: ri.LevelMod,
				MaxCells: ri.MaxCells,
			}
			minArea := 0.3 * AvgAreaMetric.Value(rc.MaxLevel)
			maxArea := 4.0 * AvgAreaMetric.Value(rc.MinLevel)

			coverings := make([]CellUnion, iters)
			index := make(map[string][]int)
			for i := range iters {
				c := randomCap(minArea, maxArea, rng)
				coverings[i] = rc.Covering(c)
				for _, term := range ri.IndexTerms(c, "") {
					index[term] = append(index[term], i)
				}
			}

			for i := range iters {
				p := randomPoint(rng)
				want := intersectingDocIDs(coverings, rc.Covering(CapFromPoint(p)))
				got := matchedDocIDs(index, ri.QueryTermsForPoint(p, ""))
				if diff := cmp.Diff(want, got); diff != "" {
					t.Fatalf("QueryTermsForPoint(%v, %q) (query %d) matched docs diff (-want +got):\n%s", p, "", i, diff)
				}
			}
		})
	}
}

func TestRegionTermIndexerIndexedPoints(t *testing.T) {
	const iters = 200

	tests := []struct {
		name    string
		indexer *RegionTermIndexer
		seed    int64
	}{
		{
			name: "optimize_time",
			indexer: &RegionTermIndexer{
				MinLevel: 0,
				MaxLevel: 4,
				LevelMod: 2,
				MaxCells: 8,
			},
			seed: 10,
		},
		{
			name: "optimize_space",
			indexer: &RegionTermIndexer{
				MinLevel:         0,
				MaxLevel:         4,
				LevelMod:         2,
				MaxCells:         8,
				OptimizeForSpace: true,
			},
			seed: 11,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(tc.seed))
			ri := tc.indexer
			rc := &RegionCoverer{
				MinLevel: ri.MinLevel,
				MaxLevel: ri.MaxLevel,
				LevelMod: ri.LevelMod,
				MaxCells: ri.MaxCells,
			}
			minArea := 0.3 * AvgAreaMetric.Value(rc.MaxLevel)
			maxArea := 4.0 * AvgAreaMetric.Value(rc.MinLevel)

			// Index both caps and points into the same region index to verify IndexTermsForPoint
			// interoperates with QueryTerms and QueryTermsForPoint.
			coverings := make([]CellUnion, 0, 2*iters)
			index := make(map[string][]int)
			for range iters {
				c := randomCap(minArea, maxArea, rng)
				docID := len(coverings)
				coverings = append(coverings, rc.Covering(c))
				for _, term := range ri.IndexTerms(c, "") {
					index[term] = append(index[term], docID)
				}

				p := randomPoint(rng)
				docID = len(coverings)
				coverings = append(coverings, rc.Covering(CapFromPoint(p)))
				for _, term := range ri.IndexTermsForPoint(p, "") {
					index[term] = append(index[term], docID)
				}
			}

			for i := range iters {
				c := randomCap(minArea, maxArea, rng)
				want := intersectingDocIDs(coverings, rc.Covering(c))
				got := matchedDocIDs(index, ri.QueryTerms(c, ""))
				if diff := cmp.Diff(want, got); diff != "" {
					t.Fatalf("QueryTerms(%v, %q) (query %d) matched docs diff (-want +got):\n%s", c, "", i, diff)
				}

				p := randomPoint(rng)
				want = intersectingDocIDs(coverings, rc.Covering(CapFromPoint(p)))
				got = matchedDocIDs(index, ri.QueryTermsForPoint(p, ""))
				if diff := cmp.Diff(want, got); diff != "" {
					t.Fatalf("QueryTermsForPoint(%v, %q) (query %d) matched docs diff (-want +got):\n%s", p, "", i, diff)
				}
			}
		})
	}
}

func TestPointTermIndexerRandomPoints(t *testing.T) {
	const iters = 400

	tests := []struct {
		name    string
		indexer *PointTermIndexer
		seed    int64
	}{
		{
			name: "level_mod_2",
			indexer: &PointTermIndexer{
				MinLevel: 0,
				MaxLevel: MaxLevel,
				LevelMod: 2,
				MaxCells: 20,
			},
			seed: 6,
		},
		{
			name:    "defaults",
			indexer: NewPointTermIndexer(),
			seed:    7,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(tc.seed))
			pi := tc.indexer
			rc := &RegionCoverer{
				MinLevel: pi.MinLevel,
				MaxLevel: pi.MaxLevel,
				LevelMod: pi.LevelMod,
				MaxCells: pi.MaxCells,
			}
			minArea := 0.3 * AvgAreaMetric.Value(rc.MaxLevel)
			maxArea := 4.0 * AvgAreaMetric.Value(rc.MinLevel)

			coverings := make([]CellUnion, iters)
			index := make(map[string][]int)
			for i := range iters {
				p := randomPoint(rng)
				coverings[i] = rc.Covering(CapFromPoint(p))
				for _, term := range pi.IndexTerms(p, "") {
					index[term] = append(index[term], i)
				}
			}

			for i := range iters {
				c := randomCap(minArea, maxArea, rng)
				want := intersectingDocIDs(coverings, rc.Covering(c))
				got := matchedDocIDs(index, pi.QueryTerms(c, ""))
				if diff := cmp.Diff(want, got); diff != "" {
					t.Fatalf("QueryTerms(%v, %q) (query %d) matched docs diff (-want +got):\n%s", c, "", i, diff)
				}
			}
		})
	}
}

func TestPointTermIndexerPointQueries(t *testing.T) {
	// Coarse MaxLevel ensures random points collide in cells so matches are non-empty.
	const iters = 400
	rng := rand.New(rand.NewSource(8))
	pi := &PointTermIndexer{
		MinLevel: 0,
		MaxLevel: 4,
		LevelMod: 2,
		MaxCells: 8,
	}
	rc := &RegionCoverer{
		MinLevel: pi.MinLevel,
		MaxLevel: pi.MaxLevel,
		LevelMod: pi.LevelMod,
		MaxCells: pi.MaxCells,
	}

	coverings := make([]CellUnion, iters)
	index := make(map[string][]int)
	for i := range iters {
		p := randomPoint(rng)
		coverings[i] = rc.Covering(CapFromPoint(p))
		for _, term := range pi.IndexTerms(p, "") {
			index[term] = append(index[term], i)
		}
	}

	for i := range iters {
		p := randomPoint(rng)
		want := intersectingDocIDs(coverings, rc.Covering(CapFromPoint(p)))
		got := matchedDocIDs(index, pi.QueryTermsForPoint(p, ""))
		if diff := cmp.Diff(want, got); diff != "" {
			t.Fatalf("QueryTermsForPoint(%v, %q) (query %d) matched docs diff (-want +got):\n%s", p, "", i, diff)
		}
	}
}

func TestRegionTermIndexerMarkerAndPrefix(t *testing.T) {
	// CellID tokens for (10°, 20°): level 20 is "11282087039", level 19 is "1128208703c".
	point := PointFromLatLng(LatLngFromDegrees(10, 20))

	defaultRI := &RegionTermIndexer{MinLevel: 19, MaxLevel: 20}
	wantDefault := []string{"11282087039", "$1128208703c"}
	if diff := cmp.Diff(wantDefault, defaultRI.QueryTermsForPoint(point, "")); diff != "" {
		t.Errorf("default QueryTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "", diff)
	}

	tests := []struct {
		name   string
		marker rune
		prefix string
		want   []string
	}{
		{
			name:   "reset_to_dollar_marker",
			marker: '$',
			prefix: "",
			want:   []string{"11282087039", "$1128208703c"},
		},
		{
			name:   "custom_marker",
			marker: ':',
			prefix: "",
			want:   []string{"11282087039", ":1128208703c"},
		},
		{
			name:   "custom_marker_and_prefix",
			marker: ':',
			prefix: "s2:",
			want:   []string{"s2:11282087039", "s2::1128208703c"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Start from a distinct marker so every case (including '$') exercises a real state transition.
			ri := &RegionTermIndexer{MinLevel: 19, MaxLevel: 20}
			if err := ri.SetMarker('#'); err != nil {
				t.Fatalf("SetMarker('#') setup failed: %v", err)
			}
			if err := ri.SetMarker(tc.marker); err != nil {
				t.Fatalf("SetMarker(%q) unexpected error: %v", tc.marker, err)
			}
			if got := ri.Marker(); got != tc.marker {
				t.Errorf("Marker() after SetMarker(%q) = %q, want %q", tc.marker, got, tc.marker)
			}
			got := ri.QueryTermsForPoint(point, tc.prefix)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("QueryTermsForPoint(%v, %q) with Marker=%q diff (-want +got):\n%s", point, tc.prefix, ri.Marker(), diff)
			}
		})
	}
}

func TestRegionTermIndexerSetMarkerInvalid(t *testing.T) {
	tests := []struct {
		name   string
		marker rune
	}{
		{name: "zero", marker: 0},
		{name: "lowercase_letter", marker: 'a'},
		{name: "uppercase_letter", marker: 'Z'},
		{name: "digit", marker: '0'},
		{name: "invalid_utf8_rune", marker: -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ri := NewRegionTermIndexer()
			if err := ri.SetMarker(':'); err != nil {
				t.Fatalf("SetMarker(':') setup failed: %v", err)
			}
			if err := ri.SetMarker(tc.marker); err == nil { // if NO error
				t.Errorf("SetMarker(%q) = nil, want non-nil error", tc.marker)
			}
			if got := ri.Marker(); got != ':' {
				t.Errorf("Marker() after failed SetMarker(%q) = %q, want ':'", tc.marker, got)
			}
		})
	}
}

func TestRegionTermIndexerCanonicalCoveringExactTerms(t *testing.T) {
	// Cell tokens:
	//   1/0120 = "231" (level 4)
	//   1/0121 = "233" (level 4)
	//   1/012  = "234" (level 3)
	//   1/0130 = "239" (level 4)
	//   1/013  = "23c" (level 3)
	//   1/01   = "23"  (level 2)
	//   1/     = "3"   (level 0)
	siblings := makeCellUnion("1/0120", "1/0121")
	finerThenCoarser := makeCellUnion("1/0120", "1/013")
	coarserThenFiner := makeCellUnion("1/012", "1/0130")

	customMarkerIndexer := &RegionTermIndexer{MinLevel: 2, MaxLevel: 8, LevelMod: 1, MaxCells: 8}
	if err := customMarkerIndexer.SetMarker(':'); err != nil {
		t.Fatalf("SetMarker(':') setup failed: %v", err)
	}

	tests := []struct {
		name      string
		indexer   *RegionTermIndexer
		covering  CellUnion
		wantIndex []string
		wantQuery []string
	}{
		{
			name:      "siblings_optimize_time",
			indexer:   &RegionTermIndexer{MinLevel: 2, MaxLevel: 8, LevelMod: 1, MaxCells: 8},
			covering:  siblings,
			wantIndex: []string{"x:$231", "x:231", "x:234", "x:23", "x:$233", "x:233"},
			wantQuery: []string{"x:231", "x:$234", "x:$23", "x:233"},
		},
		{
			name:      "siblings_optimize_space",
			indexer:   &RegionTermIndexer{MinLevel: 2, MaxLevel: 8, LevelMod: 1, MaxCells: 8, OptimizeForSpace: true},
			covering:  siblings,
			wantIndex: []string{"x:$231", "x:234", "x:23", "x:$233"},
			wantQuery: []string{"x:231", "x:$231", "x:$234", "x:$23", "x:233", "x:$233"},
		},
		{
			name:      "custom_marker",
			indexer:   customMarkerIndexer,
			covering:  siblings,
			wantIndex: []string{"x::231", "x:231", "x:234", "x:23", "x::233", "x:233"},
			wantQuery: []string{"x:231", "x::234", "x::23", "x:233"},
		},
		{
			// Cells at trueMaxLevel are indexed and queried as ancestor terms only.
			name:      "at_true_max_level_optimize_time",
			indexer:   &RegionTermIndexer{MinLevel: 2, MaxLevel: 4, LevelMod: 1, MaxCells: 8},
			covering:  siblings,
			wantIndex: []string{"x:231", "x:234", "x:23", "x:233"},
			wantQuery: []string{"x:231", "x:$234", "x:$23", "x:233"},
		},
		{
			name:      "at_true_max_level_optimize_space",
			indexer:   &RegionTermIndexer{MinLevel: 2, MaxLevel: 4, LevelMod: 1, MaxCells: 8, OptimizeForSpace: true},
			covering:  siblings,
			wantIndex: []string{"x:231", "x:234", "x:23", "x:233"},
			wantQuery: []string{"x:231", "x:$234", "x:$23", "x:233"},
		},
		{
			// Finer cell followed by coarser cell deduplicates at shared grandparent immediately.
			name:      "finer_then_coarser_dedup",
			indexer:   &RegionTermIndexer{MinLevel: 2, MaxLevel: 8, LevelMod: 1, MaxCells: 8},
			covering:  finerThenCoarser,
			wantIndex: []string{"x:$231", "x:231", "x:234", "x:23", "x:$23c", "x:23c"},
			wantQuery: []string{"x:231", "x:$234", "x:$23", "x:23c"},
		},
		{
			// Coarser cell followed by finer cell exercises prevID.Level() <= level (emitting
			// intermediate parent 1/013 = "23c") before deduplicating shared grandparent 1/01 = "23".
			name:      "coarser_then_finer_dedup",
			indexer:   &RegionTermIndexer{MinLevel: 2, MaxLevel: 8, LevelMod: 1, MaxCells: 8},
			covering:  coarserThenFiner,
			wantIndex: []string{"x:$234", "x:234", "x:23", "x:$239", "x:239", "x:23c"},
			wantQuery: []string{"x:234", "x:$23", "x:239", "x:$23c"},
		},
		{
			name:      "level_mod_2",
			indexer:   &RegionTermIndexer{MinLevel: 0, MaxLevel: 4, LevelMod: 2, MaxCells: 8},
			covering:  makeCellUnion("1/0120"),
			wantIndex: []string{"x:231", "x:23", "x:3"},
			wantQuery: []string{"x:231", "x:$23", "x:$3"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotIndex := tc.indexer.IndexTermsForCanonicalCovering(tc.covering, "x:")
			if diff := cmp.Diff(tc.wantIndex, gotIndex); diff != "" {
				t.Errorf("IndexTermsForCanonicalCovering(%v, %q) diff (-want +got):\n%s", tc.covering, "x:", diff)
			}
			gotQuery := tc.indexer.QueryTermsForCanonicalCovering(tc.covering, "x:")
			if diff := cmp.Diff(tc.wantQuery, gotQuery); diff != "" {
				t.Errorf("QueryTermsForCanonicalCovering(%v, %q) diff (-want +got):\n%s", tc.covering, "x:", diff)
			}
		})
	}
}

func TestPointTermIndexerExactTerms(t *testing.T) {
	// Point at center of 1/0120 ("231"); ancestors at levels 2 and 0 are "23" and "3".
	point := CellIDFromString("1/0120").Point()
	pi := &PointTermIndexer{MinLevel: 0, MaxLevel: 4, LevelMod: 2, MaxCells: 8}

	wantIndex := []string{"x:3", "x:23", "x:231"}
	if diff := cmp.Diff(wantIndex, pi.IndexTerms(point, "x:")); diff != "" {
		t.Errorf("PointTermIndexer.IndexTerms(%v, %q) diff (-want +got):\n%s", point, "x:", diff)
	}

	wantPointQuery := []string{"x:231"}
	if diff := cmp.Diff(wantPointQuery, pi.QueryTermsForPoint(point, "x:")); diff != "" {
		t.Errorf("PointTermIndexer.QueryTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "x:", diff)
	}

	siblings := makeCellUnion("1/0120", "1/0121")
	wantCoveringQuery := []string{"x:231", "x:233"}
	if diff := cmp.Diff(wantCoveringQuery, pi.QueryTermsForCanonicalCovering(siblings, "x:")); diff != "" {
		t.Errorf("PointTermIndexer.QueryTermsForCanonicalCovering(%v, %q) diff (-want +got):\n%s", siblings, "x:", diff)
	}
}

func TestRegionTermIndexerPointExactTerms(t *testing.T) {
	// Point at center of 1/0120 ("231"); ancestors at levels 2 and 0 are "23" and "3".
	point := CellIDFromString("1/0120").Point()
	ri := &RegionTermIndexer{MinLevel: 0, MaxLevel: 4, LevelMod: 2, MaxCells: 8}

	wantIndex := []string{"x:3", "x:23", "x:231"}
	if diff := cmp.Diff(wantIndex, ri.IndexTermsForPoint(point, "x:")); diff != "" {
		t.Errorf("IndexTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "x:", diff)
	}
	wantQuery := []string{"x:231", "x:$23", "x:$3"}
	gotQuery := ri.QueryTermsForPoint(point, "x:")
	if diff := cmp.Diff(wantQuery, gotQuery); diff != "" {
		t.Errorf("QueryTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "x:", diff)
	}
	if diff := cmp.Diff(ri.QueryTerms(CapFromPoint(point), "x:"), gotQuery); diff != "" {
		t.Errorf("QueryTermsForPoint vs QueryTerms(CapFromPoint) diff (-want +got):\n%s", diff)
	}

	// Single-level index emits only the trueMaxLevel ancestor term with no covering terms.
	singleLevel := &RegionTermIndexer{MinLevel: 4, MaxLevel: 4}
	if diff := cmp.Diff([]string{"x:231"}, singleLevel.QueryTermsForPoint(point, "x:")); diff != "" {
		t.Errorf("single-level QueryTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "x:", diff)
	}
}

func TestRegionTermIndexerMaxLevelSetLoosely(t *testing.T) {
	// Verify that terms match even when (MaxLevel - MinLevel) is not a multiple of LevelMod,
	// including for small caps that reach trueMaxLevel (19).
	rng := rand.New(rand.NewSource(42))
	point := randomPoint(rng)
	caps := []Cap{
		CapFromCenterArea(point, AvgAreaMetric.Value(20)),
		randomCap(0.3*AvgAreaMetric.Value(20), 1.0, rng),
	}

	for _, optimizeForSpace := range []bool{false, true} {
		ri1 := &RegionTermIndexer{MinLevel: 1, MaxLevel: 19, LevelMod: 2, MaxCells: 8, OptimizeForSpace: optimizeForSpace}
		ri2 := &RegionTermIndexer{MinLevel: 1, MaxLevel: 20, LevelMod: 2, MaxCells: 8, OptimizeForSpace: optimizeForSpace}

		if diff := cmp.Diff(ri1.IndexTermsForPoint(point, ""), ri2.IndexTermsForPoint(point, "")); diff != "" {
			t.Errorf("IndexTermsForPoint(%v) (OptimizeForSpace=%t) diff (-want +got):\n%s", point, optimizeForSpace, diff)
		}
		if diff := cmp.Diff(ri1.QueryTermsForPoint(point, ""), ri2.QueryTermsForPoint(point, "")); diff != "" {
			t.Errorf("QueryTermsForPoint(%v) (OptimizeForSpace=%t) diff (-want +got):\n%s", point, optimizeForSpace, diff)
		}

		for _, c := range caps {
			if diff := cmp.Diff(ri1.IndexTerms(c, ""), ri2.IndexTerms(c, "")); diff != "" {
				t.Errorf("IndexTerms(%v) (OptimizeForSpace=%t) diff (-want +got):\n%s", c, optimizeForSpace, diff)
			}
			if diff := cmp.Diff(ri1.QueryTerms(c, ""), ri2.QueryTerms(c, "")); diff != "" {
				t.Errorf("QueryTerms(%v) (OptimizeForSpace=%t) diff (-want +got):\n%s", c, optimizeForSpace, diff)
			}
		}
	}

	pi1 := &PointTermIndexer{MinLevel: 1, MaxLevel: 19, LevelMod: 2, MaxCells: 8}
	pi2 := &PointTermIndexer{MinLevel: 1, MaxLevel: 20, LevelMod: 2, MaxCells: 8}
	if diff := cmp.Diff(pi1.IndexTerms(point, ""), pi2.IndexTerms(point, "")); diff != "" {
		t.Errorf("PointTermIndexer.IndexTerms(%v) diff (-want +got):\n%s", point, diff)
	}
	if diff := cmp.Diff(pi1.QueryTermsForPoint(point, ""), pi2.QueryTermsForPoint(point, "")); diff != "" {
		t.Errorf("PointTermIndexer.QueryTermsForPoint(%v) diff (-want +got):\n%s", point, diff)
	}
	for _, c := range caps {
		if diff := cmp.Diff(pi1.QueryTerms(c, ""), pi2.QueryTerms(c, "")); diff != "" {
			t.Errorf("PointTermIndexer.QueryTerms(%v) diff (-want +got):\n%s", c, diff)
		}
	}
}

func TestRegionTermIndexerParameterClamping(t *testing.T) {
	point := CellIDFromString("1/0120").Point()
	leafID := cellIDFromPoint(point)

	tests := []struct {
		name       string
		unclamped  *RegionTermIndexer
		clamped    *RegionTermIndexer
		wantLevels []int
	}{
		{
			name:       "negative_min_level",
			unclamped:  &RegionTermIndexer{MinLevel: -5, MaxLevel: 4, LevelMod: 1, MaxCells: 8},
			clamped:    &RegionTermIndexer{MinLevel: 0, MaxLevel: 4, LevelMod: 1, MaxCells: 8},
			wantLevels: []int{0, 1, 2, 3, 4},
		},
		{
			name:       "max_level_below_min_level",
			unclamped:  &RegionTermIndexer{MinLevel: 4, MaxLevel: 2, LevelMod: 1, MaxCells: 8},
			clamped:    &RegionTermIndexer{MinLevel: 4, MaxLevel: 4, LevelMod: 1, MaxCells: 8},
			wantLevels: []int{4},
		},
		{
			name:       "max_level_above_s2_max_level",
			unclamped:  &RegionTermIndexer{MinLevel: 28, MaxLevel: 35, LevelMod: 1, MaxCells: 8},
			clamped:    &RegionTermIndexer{MinLevel: 28, MaxLevel: MaxLevel, LevelMod: 1, MaxCells: 8},
			wantLevels: []int{28, 29, 30},
		},
		{
			name:       "min_level_above_s2_max_level",
			unclamped:  &RegionTermIndexer{MinLevel: 35, MaxLevel: 10, LevelMod: 1, MaxCells: 8},
			clamped:    &RegionTermIndexer{MinLevel: MaxLevel, MaxLevel: MaxLevel, LevelMod: 1, MaxCells: 8},
			wantLevels: []int{30},
		},
		{
			name:       "level_mod_below_one",
			unclamped:  &RegionTermIndexer{MinLevel: 1, MaxLevel: 4, LevelMod: 0, MaxCells: 8},
			clamped:    &RegionTermIndexer{MinLevel: 1, MaxLevel: 4, LevelMod: 1, MaxCells: 8},
			wantLevels: []int{1, 2, 3, 4},
		},
		{
			name:       "level_mod_above_three",
			unclamped:  &RegionTermIndexer{MinLevel: 0, MaxLevel: 6, LevelMod: 5, MaxCells: 8},
			clamped:    &RegionTermIndexer{MinLevel: 0, MaxLevel: 6, LevelMod: 3, MaxCells: 8},
			wantLevels: []int{0, 3, 6},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wantIndex := make([]string, len(tc.wantLevels))
			for i, level := range tc.wantLevels {
				wantIndex[i] = leafID.Parent(level).ToToken()
			}
			if diff := cmp.Diff(wantIndex, tc.unclamped.IndexTermsForPoint(point, "")); diff != "" {
				t.Errorf("IndexTermsForPoint(%v) diff (-want +got):\n%s", point, diff)
			}
			wantQuery := tc.clamped.QueryTermsForPoint(point, "")
			if diff := cmp.Diff(wantQuery, tc.unclamped.QueryTermsForPoint(point, "")); diff != "" {
				t.Errorf("QueryTermsForPoint(%v) diff (-want +got):\n%s", point, diff)
			}
			c := CapFromCenterArea(point, AvgAreaMetric.Value(tc.clamped.MaxLevel))
			if diff := cmp.Diff(tc.clamped.IndexTerms(c, ""), tc.unclamped.IndexTerms(c, "")); diff != "" {
				t.Errorf("IndexTerms(%v) diff (-want +got):\n%s", c, diff)
			}
			if diff := cmp.Diff(tc.clamped.QueryTerms(c, ""), tc.unclamped.QueryTerms(c, "")); diff != "" {
				t.Errorf("QueryTerms(%v) diff (-want +got):\n%s", c, diff)
			}
		})
	}
}

func TestRegionTermIndexerVaryingMaxCells(t *testing.T) {
	// MaxCells may differ between indexing and querying while matching exact covering intersections.
	rng := rand.New(rand.NewSource(99))
	indexRI := NewRegionTermIndexer()
	indexRI.MaxCells = 20
	queryRI := NewRegionTermIndexer()
	queryRI.MaxCells = 4

	indexRC := &RegionCoverer{
		MinLevel: indexRI.MinLevel,
		MaxLevel: indexRI.MaxLevel,
		LevelMod: indexRI.LevelMod,
		MaxCells: indexRI.MaxCells,
	}
	queryRC := &RegionCoverer{
		MinLevel: queryRI.MinLevel,
		MaxLevel: queryRI.MaxLevel,
		LevelMod: queryRI.LevelMod,
		MaxCells: queryRI.MaxCells,
	}

	const docCount = 100
	coverings := make([]CellUnion, docCount)
	index := make(map[string][]int)
	for i := range docCount {
		doc := randomCap(0.3*AvgAreaMetric.Value(16), 4.0*AvgAreaMetric.Value(4), rng)
		coverings[i] = indexRC.Covering(doc)
		for _, term := range indexRI.IndexTerms(doc, "p:") {
			index[term] = append(index[term], i)
		}
	}

	for i := range docCount {
		q := randomCap(0.3*AvgAreaMetric.Value(16), 4.0*AvgAreaMetric.Value(4), rng)
		got := make(map[int]struct{})
		for _, term := range queryRI.QueryTerms(q, "p:") {
			if !strings.HasPrefix(term, "p:") {
				t.Fatalf("QueryTerms(%v, %q) returned term %q without prefix %q", q, "p:", term, "p:")
			}
			for _, docID := range index[term] {
				got[docID] = struct{}{}
			}
		}
		qCovering := queryRC.Covering(q)
		want := make(map[int]struct{})
		for j := range coverings {
			if qCovering.Intersects(coverings[j]) {
				want[j] = struct{}{}
			}
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("QueryTerms(%v, %q) (query %d) matched docs diff (-want +got):\n%s", q, "p:", i, diff)
		}
	}
}

func TestRegionTermIndexerEmptyCovering(t *testing.T) {
	ri := NewRegionTermIndexer()
	if got := ri.IndexTermsForCanonicalCovering(nil, "p:"); got != nil {
		t.Errorf("RegionTermIndexer.IndexTermsForCanonicalCovering(nil, %q) = %v, want nil", "p:", got)
	}
	if got := ri.QueryTermsForCanonicalCovering(nil, "p:"); got != nil {
		t.Errorf("RegionTermIndexer.QueryTermsForCanonicalCovering(nil, %q) = %v, want nil", "p:", got)
	}
	pi := NewPointTermIndexer()
	if got := pi.QueryTermsForCanonicalCovering(nil, "p:"); got != nil {
		t.Errorf("PointTermIndexer.QueryTermsForCanonicalCovering(nil, %q) = %v, want nil", "p:", got)
	}
}
