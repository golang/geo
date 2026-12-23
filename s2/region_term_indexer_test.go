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
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func mustNewRegionTermIndexer(t *testing.T, opts ...RegionTermIndexerOption) *RegionTermIndexer {
	t.Helper()
	ri, err := NewRegionTermIndexer(opts...)
	if err != nil {
		t.Fatalf("NewRegionTermIndexer() unexpected error: %v", err)
	}
	return ri
}

func mustNewPointTermIndexer(t *testing.T, opts ...TermIndexerOption) *PointTermIndexer {
	t.Helper()
	pi, err := NewPointTermIndexer(opts...)
	if err != nil {
		t.Fatalf("NewPointTermIndexer() unexpected error: %v", err)
	}
	return pi
}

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

func TestRegionTermIndexerDefaults(t *testing.T) {
	point := PointFromLatLng(LatLngFromDegrees(10, 20))
	region := CapFromCenterArea(point, AvgAreaMetric.Value(10))

	var zeroRI RegionTermIndexer
	newRI := mustNewRegionTermIndexer(t)
	for _, tc := range []struct {
		name string
		ri   *RegionTermIndexer
	}{
		{name: "zero_value", ri: &zeroRI},
		{name: "constructor_defaults", ri: newRI},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.ri.MinLevel(); got != 4 {
				t.Errorf("MinLevel() = %d, want 4", got)
			}
			if got := tc.ri.MaxLevel(); got != 16 {
				t.Errorf("MaxLevel() = %d, want 16", got)
			}
			if got := tc.ri.LevelMod(); got != 1 {
				t.Errorf("LevelMod() = %d, want 1", got)
			}
			if got := tc.ri.MaxCells(); got != 8 {
				t.Errorf("MaxCells() = %d, want 8", got)
			}
			if got := tc.ri.OptimizeForSpace(); got {
				t.Errorf("OptimizeForSpace() = true, want false")
			}
			if got := tc.ri.Marker(); got != '$' {
				t.Errorf("Marker() = %q, want '$'", got)
			}
		})
	}
	if diff := cmp.Diff(newRI.IndexTerms(region, "p:"), zeroRI.IndexTerms(region, "p:")); diff != "" {
		t.Errorf("zero RegionTermIndexer.IndexTerms(%v, %q) diff (-want +got):\n%s", region, "p:", diff)
	}
	if diff := cmp.Diff(newRI.QueryTerms(region, "p:"), zeroRI.QueryTerms(region, "p:")); diff != "" {
		t.Errorf("zero RegionTermIndexer.QueryTerms(%v, %q) diff (-want +got):\n%s", region, "p:", diff)
	}
	if diff := cmp.Diff(newRI.IndexTermsForPoint(point, "p:"), zeroRI.IndexTermsForPoint(point, "p:")); diff != "" {
		t.Errorf("zero RegionTermIndexer.IndexTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "p:", diff)
	}
	if diff := cmp.Diff(newRI.QueryTermsForPoint(point, "p:"), zeroRI.QueryTermsForPoint(point, "p:")); diff != "" {
		t.Errorf("zero RegionTermIndexer.QueryTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "p:", diff)
	}
}

func TestPointTermIndexerDefaults(t *testing.T) {
	point := PointFromLatLng(LatLngFromDegrees(10, 20))
	region := CapFromCenterArea(point, AvgAreaMetric.Value(10))

	var zeroPI PointTermIndexer
	newPI := mustNewPointTermIndexer(t)
	for _, tc := range []struct {
		name string
		pi   *PointTermIndexer
	}{
		{name: "zero_value", pi: &zeroPI},
		{name: "constructor_defaults", pi: newPI},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.pi.MinLevel(); got != 4 {
				t.Errorf("MinLevel() = %d, want 4", got)
			}
			if got := tc.pi.MaxLevel(); got != 16 {
				t.Errorf("MaxLevel() = %d, want 16", got)
			}
			if got := tc.pi.LevelMod(); got != 1 {
				t.Errorf("LevelMod() = %d, want 1", got)
			}
			if got := tc.pi.MaxCells(); got != 8 {
				t.Errorf("MaxCells() = %d, want 8", got)
			}
		})
	}
	if diff := cmp.Diff(newPI.IndexTerms(point, "p:"), zeroPI.IndexTerms(point, "p:")); diff != "" {
		t.Errorf("zero PointTermIndexer.IndexTerms(%v, %q) diff (-want +got):\n%s", point, "p:", diff)
	}
	if diff := cmp.Diff(newPI.QueryTerms(region, "p:"), zeroPI.QueryTerms(region, "p:")); diff != "" {
		t.Errorf("zero PointTermIndexer.QueryTerms(%v, %q) diff (-want +got):\n%s", region, "p:", diff)
	}
	if diff := cmp.Diff(newPI.QueryTermsForPoint(point, "p:"), zeroPI.QueryTermsForPoint(point, "p:")); diff != "" {
		t.Errorf("zero PointTermIndexer.QueryTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "p:", diff)
	}
}

func TestTermIndexerOptionPrecedenceAndZeroLevel(t *testing.T) {
	// Explicit MinLevel(0) and MaxLevel(0) must stay 0 rather than falling back to defaults.
	ri := mustNewRegionTermIndexer(t, nil, TermIndexerMinLevel(0), TermIndexerMaxLevel(0))
	if got := ri.MinLevel(); got != 0 {
		t.Errorf("MinLevel() = %d, want 0", got)
	}
	if got := ri.MaxLevel(); got != 0 {
		t.Errorf("MaxLevel() = %d, want 0", got)
	}
	point := CellIDFromString("1/0120").Point()
	if diff := cmp.Diff([]string{"3"}, ri.IndexTermsForPoint(point, "")); diff != "" {
		t.Errorf("face-only RegionTermIndexer.IndexTermsForPoint(%v) diff (-want +got):\n%s", point, diff)
	}

	pi := mustNewPointTermIndexer(t, nil, TermIndexerMinLevel(0), TermIndexerMaxLevel(0))
	if got := pi.MinLevel(); got != 0 {
		t.Errorf("PointTermIndexer.MinLevel() = %d, want 0", got)
	}
	if got := pi.MaxLevel(); got != 0 {
		t.Errorf("PointTermIndexer.MaxLevel() = %d, want 0", got)
	}
	if diff := cmp.Diff([]string{"3"}, pi.IndexTerms(point, "")); diff != "" {
		t.Errorf("face-only PointTermIndexer.IndexTerms(%v) diff (-want +got):\n%s", point, diff)
	}

	// Options are validated together after all options run, so order between MinLevel and MaxLevel
	// does not matter, and repeated options let the last one win.
	riOrder := mustNewRegionTermIndexer(t, TermIndexerMinLevel(20), TermIndexerMaxLevel(24), TermIndexerMaxCells(20), TermIndexerMaxCells(10), RegionTermIndexerOptimizeForSpace(true))
	if got := riOrder.MinLevel(); got != 20 {
		t.Errorf("MinLevel() = %d, want 20", got)
	}
	if got := riOrder.MaxLevel(); got != 24 {
		t.Errorf("MaxLevel() = %d, want 24", got)
	}
	if got := riOrder.MaxCells(); got != 10 {
		t.Errorf("MaxCells() = %d, want 10", got)
	}
	if got := riOrder.OptimizeForSpace(); !got {
		t.Errorf("OptimizeForSpace() = false, want true")
	}

	piOrder := mustNewPointTermIndexer(t, TermIndexerMinLevel(20), TermIndexerMaxLevel(24), TermIndexerMaxCells(20), TermIndexerMaxCells(10))
	if got := piOrder.MinLevel(); got != 20 {
		t.Errorf("PointTermIndexer.MinLevel() = %d, want 20", got)
	}
	if got := piOrder.MaxLevel(); got != 24 {
		t.Errorf("PointTermIndexer.MaxLevel() = %d, want 24", got)
	}
	if got := piOrder.MaxCells(); got != 10 {
		t.Errorf("PointTermIndexer.MaxCells() = %d, want 10", got)
	}
}

func TestRegionTermIndexerRandomCaps(t *testing.T) {
	const iters = 400

	tests := []struct {
		name string
		opts []RegionTermIndexerOption
		seed int64
	}{
		{
			name: "optimize_time",
			opts: []RegionTermIndexerOption{
				TermIndexerMinLevel(0),
				TermIndexerMaxLevel(16),
				TermIndexerLevelMod(1),
				TermIndexerMaxCells(20),
			},
			seed: 1,
		},
		{
			name: "optimize_time_with_level_mod",
			opts: []RegionTermIndexerOption{
				TermIndexerMinLevel(6),
				TermIndexerMaxLevel(12),
				TermIndexerLevelMod(3),
				TermIndexerMaxCells(8),
			},
			seed: 4,
		},
		{
			name: "optimize_space",
			opts: []RegionTermIndexerOption{
				TermIndexerMinLevel(4),
				TermIndexerMaxLevel(MaxLevel),
				TermIndexerLevelMod(1),
				TermIndexerMaxCells(8),
				RegionTermIndexerOptimizeForSpace(true),
			},
			seed: 5,
		},
		{
			name: "optimize_space_with_level_mod",
			opts: []RegionTermIndexerOption{
				TermIndexerMinLevel(6),
				TermIndexerMaxLevel(12),
				TermIndexerLevelMod(3),
				TermIndexerMaxCells(8),
				RegionTermIndexerOptimizeForSpace(true),
			},
			seed: 9,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(tc.seed))
			ri := mustNewRegionTermIndexer(t, tc.opts...)
			rc := &RegionCoverer{
				MinLevel: ri.MinLevel(),
				MaxLevel: ri.MaxLevel(),
				LevelMod: ri.LevelMod(),
				MaxCells: ri.MaxCells(),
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
		name string
		opts []RegionTermIndexerOption
		seed int64
	}{
		{
			name: "optimize_time",
			opts: []RegionTermIndexerOption{
				TermIndexerMinLevel(0),
				TermIndexerMaxLevel(16),
				TermIndexerLevelMod(1),
				TermIndexerMaxCells(20),
			},
			seed: 2,
		},
		{
			name: "optimize_space",
			opts: []RegionTermIndexerOption{
				TermIndexerMinLevel(0),
				TermIndexerMaxLevel(16),
				TermIndexerLevelMod(1),
				TermIndexerMaxCells(20),
				RegionTermIndexerOptimizeForSpace(true),
			},
			seed: 3,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(tc.seed))
			ri := mustNewRegionTermIndexer(t, tc.opts...)
			rc := &RegionCoverer{
				MinLevel: ri.MinLevel(),
				MaxLevel: ri.MaxLevel(),
				LevelMod: ri.LevelMod(),
				MaxCells: ri.MaxCells(),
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
		name string
		opts []RegionTermIndexerOption
		seed int64
	}{
		{
			name: "optimize_time",
			opts: []RegionTermIndexerOption{
				TermIndexerMinLevel(0),
				TermIndexerMaxLevel(4),
				TermIndexerLevelMod(2),
				TermIndexerMaxCells(8),
			},
			seed: 10,
		},
		{
			name: "optimize_space",
			opts: []RegionTermIndexerOption{
				TermIndexerMinLevel(0),
				TermIndexerMaxLevel(4),
				TermIndexerLevelMod(2),
				TermIndexerMaxCells(8),
				RegionTermIndexerOptimizeForSpace(true),
			},
			seed: 11,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(tc.seed))
			ri := mustNewRegionTermIndexer(t, tc.opts...)
			rc := &RegionCoverer{
				MinLevel: ri.MinLevel(),
				MaxLevel: ri.MaxLevel(),
				LevelMod: ri.LevelMod(),
				MaxCells: ri.MaxCells(),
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
		name string
		opts []TermIndexerOption
		seed int64
	}{
		{
			name: "level_mod_2",
			opts: []TermIndexerOption{
				TermIndexerMinLevel(0),
				TermIndexerMaxLevel(MaxLevel),
				TermIndexerLevelMod(2),
				TermIndexerMaxCells(20),
			},
			seed: 6,
		},
		{
			name: "defaults",
			seed: 7,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewSource(tc.seed))
			pi := mustNewPointTermIndexer(t, tc.opts...)
			rc := &RegionCoverer{
				MinLevel: pi.MinLevel(),
				MaxLevel: pi.MaxLevel(),
				LevelMod: pi.LevelMod(),
				MaxCells: pi.MaxCells(),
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
	pi := mustNewPointTermIndexer(t, TermIndexerMinLevel(0), TermIndexerMaxLevel(4), TermIndexerLevelMod(2), TermIndexerMaxCells(8))
	rc := &RegionCoverer{
		MinLevel: pi.MinLevel(),
		MaxLevel: pi.MaxLevel(),
		LevelMod: pi.LevelMod(),
		MaxCells: pi.MaxCells(),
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

	defaultRI := mustNewRegionTermIndexer(t, TermIndexerMinLevel(19), TermIndexerMaxLevel(20))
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
			name:   "explicit_dollar_marker",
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
			// Pass a distinct earlier marker so every case (including '$') exercises overriding it.
			ri := mustNewRegionTermIndexer(t, TermIndexerMinLevel(19), TermIndexerMaxLevel(20), RegionTermIndexerMarker('#'), RegionTermIndexerMarker(tc.marker))
			if got := ri.Marker(); got != tc.marker {
				t.Errorf("Marker() = %q, want %q", got, tc.marker)
			}
			got := ri.QueryTermsForPoint(point, tc.prefix)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("QueryTermsForPoint(%v, %q) with Marker=%q diff (-want +got):\n%s", point, tc.prefix, ri.Marker(), diff)
			}
		})
	}
}

func TestTermIndexerInvalidOptions(t *testing.T) {
	tests := []struct {
		name string
		opts []TermIndexerOption
	}{
		{name: "negative_min_level", opts: []TermIndexerOption{TermIndexerMinLevel(-1)}},
		{name: "min_level_above_max_level", opts: []TermIndexerOption{TermIndexerMinLevel(MaxLevel + 1)}},
		{name: "negative_max_level", opts: []TermIndexerOption{TermIndexerMaxLevel(-1)}},
		{name: "max_level_above_max_level", opts: []TermIndexerOption{TermIndexerMaxLevel(MaxLevel + 1)}},
		{name: "min_level_exceeds_max_level", opts: []TermIndexerOption{TermIndexerMinLevel(10), TermIndexerMaxLevel(5)}},
		{name: "min_level_exceeds_default_max_level", opts: []TermIndexerOption{TermIndexerMinLevel(20)}},
		{name: "max_level_below_default_min_level", opts: []TermIndexerOption{TermIndexerMaxLevel(2)}},
		{name: "level_mod_zero", opts: []TermIndexerOption{TermIndexerLevelMod(0)}},
		{name: "level_mod_negative", opts: []TermIndexerOption{TermIndexerLevelMod(-1)}},
		{name: "level_mod_above_three", opts: []TermIndexerOption{TermIndexerLevelMod(4)}},
		{name: "max_cells_zero", opts: []TermIndexerOption{TermIndexerMaxCells(0)}},
		{name: "max_cells_negative", opts: []TermIndexerOption{TermIndexerMaxCells(-5)}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			regionOpts := make([]RegionTermIndexerOption, len(tc.opts))
			for i, opt := range tc.opts {
				regionOpts[i] = opt
			}
			if _, err := NewRegionTermIndexer(regionOpts...); err == nil { // if NO error
				t.Errorf("NewRegionTermIndexer(%s) = nil error, want non-nil error", tc.name)
			}
			if _, err := NewPointTermIndexer(tc.opts...); err == nil { // if NO error
				t.Errorf("NewPointTermIndexer(%s) = nil error, want non-nil error", tc.name)
			}
		})
	}
}

func TestRegionTermIndexerInvalidMarker(t *testing.T) {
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
			if _, err := NewRegionTermIndexer(RegionTermIndexerMarker(tc.marker)); err == nil { // if NO error
				t.Errorf("NewRegionTermIndexer(RegionTermIndexerMarker(%q)) = nil error, want non-nil error", tc.marker)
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

	tests := []struct {
		name      string
		opts      []RegionTermIndexerOption
		covering  CellUnion
		wantIndex []string
		wantQuery []string
	}{
		{
			name:      "siblings_optimize_time",
			opts:      []RegionTermIndexerOption{TermIndexerMinLevel(2), TermIndexerMaxLevel(8)},
			covering:  siblings,
			wantIndex: []string{"x:$231", "x:231", "x:234", "x:23", "x:$233", "x:233"},
			wantQuery: []string{"x:231", "x:$234", "x:$23", "x:233"},
		},
		{
			name:      "siblings_optimize_space",
			opts:      []RegionTermIndexerOption{TermIndexerMinLevel(2), TermIndexerMaxLevel(8), RegionTermIndexerOptimizeForSpace(true)},
			covering:  siblings,
			wantIndex: []string{"x:$231", "x:234", "x:23", "x:$233"},
			wantQuery: []string{"x:231", "x:$231", "x:$234", "x:$23", "x:233", "x:$233"},
		},
		{
			name:      "custom_marker",
			opts:      []RegionTermIndexerOption{TermIndexerMinLevel(2), TermIndexerMaxLevel(8), RegionTermIndexerMarker(':')},
			covering:  siblings,
			wantIndex: []string{"x::231", "x:231", "x:234", "x:23", "x::233", "x:233"},
			wantQuery: []string{"x:231", "x::234", "x::23", "x:233"},
		},
		{
			// Cells at trueMaxLevel are indexed and queried as ancestor terms only.
			name:      "at_true_max_level_optimize_time",
			opts:      []RegionTermIndexerOption{TermIndexerMinLevel(2), TermIndexerMaxLevel(4)},
			covering:  siblings,
			wantIndex: []string{"x:231", "x:234", "x:23", "x:233"},
			wantQuery: []string{"x:231", "x:$234", "x:$23", "x:233"},
		},
		{
			name:      "at_true_max_level_optimize_space",
			opts:      []RegionTermIndexerOption{TermIndexerMinLevel(2), TermIndexerMaxLevel(4), RegionTermIndexerOptimizeForSpace(true)},
			covering:  siblings,
			wantIndex: []string{"x:231", "x:234", "x:23", "x:233"},
			wantQuery: []string{"x:231", "x:$234", "x:$23", "x:233"},
		},
		{
			// Finer cell followed by coarser cell deduplicates at shared grandparent immediately.
			name:      "finer_then_coarser_dedup",
			opts:      []RegionTermIndexerOption{TermIndexerMinLevel(2), TermIndexerMaxLevel(8)},
			covering:  finerThenCoarser,
			wantIndex: []string{"x:$231", "x:231", "x:234", "x:23", "x:$23c", "x:23c"},
			wantQuery: []string{"x:231", "x:$234", "x:$23", "x:23c"},
		},
		{
			// Coarser cell followed by finer cell exercises prevID.Level() <= level (emitting
			// intermediate parent 1/013 = "23c") before deduplicating shared grandparent 1/01 = "23".
			name:      "coarser_then_finer_dedup",
			opts:      []RegionTermIndexerOption{TermIndexerMinLevel(2), TermIndexerMaxLevel(8)},
			covering:  coarserThenFiner,
			wantIndex: []string{"x:$234", "x:234", "x:23", "x:$239", "x:239", "x:23c"},
			wantQuery: []string{"x:234", "x:$23", "x:239", "x:$23c"},
		},
		{
			name:      "level_mod_2",
			opts:      []RegionTermIndexerOption{TermIndexerMinLevel(0), TermIndexerMaxLevel(4), TermIndexerLevelMod(2)},
			covering:  makeCellUnion("1/0120"),
			wantIndex: []string{"x:231", "x:23", "x:3"},
			wantQuery: []string{"x:231", "x:$23", "x:$3"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ri := mustNewRegionTermIndexer(t, tc.opts...)
			gotIndex := ri.IndexTermsForCanonicalCovering(tc.covering, "x:")
			if diff := cmp.Diff(tc.wantIndex, gotIndex); diff != "" {
				t.Errorf("IndexTermsForCanonicalCovering(%v, %q) diff (-want +got):\n%s", tc.covering, "x:", diff)
			}
			gotQuery := ri.QueryTermsForCanonicalCovering(tc.covering, "x:")
			if diff := cmp.Diff(tc.wantQuery, gotQuery); diff != "" {
				t.Errorf("QueryTermsForCanonicalCovering(%v, %q) diff (-want +got):\n%s", tc.covering, "x:", diff)
			}
		})
	}
}

func TestPointTermIndexerExactTerms(t *testing.T) {
	// Point at center of 1/0120 ("231"); ancestors at levels 2 and 0 are "23" and "3".
	point := CellIDFromString("1/0120").Point()
	pi := mustNewPointTermIndexer(t, TermIndexerMinLevel(0), TermIndexerMaxLevel(4), TermIndexerLevelMod(2))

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
	ri := mustNewRegionTermIndexer(t, TermIndexerMinLevel(0), TermIndexerMaxLevel(4), TermIndexerLevelMod(2))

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
	singleLevel := mustNewRegionTermIndexer(t, TermIndexerMinLevel(4), TermIndexerMaxLevel(4))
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
		ri1 := mustNewRegionTermIndexer(t, TermIndexerMinLevel(1), TermIndexerMaxLevel(19), TermIndexerLevelMod(2), RegionTermIndexerOptimizeForSpace(optimizeForSpace))
		ri2 := mustNewRegionTermIndexer(t, TermIndexerMinLevel(1), TermIndexerMaxLevel(20), TermIndexerLevelMod(2), RegionTermIndexerOptimizeForSpace(optimizeForSpace))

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

	pi1 := mustNewPointTermIndexer(t, TermIndexerMinLevel(1), TermIndexerMaxLevel(19), TermIndexerLevelMod(2))
	pi2 := mustNewPointTermIndexer(t, TermIndexerMinLevel(1), TermIndexerMaxLevel(20), TermIndexerLevelMod(2))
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

func TestRegionTermIndexerVaryingMaxCells(t *testing.T) {
	// MaxCells may differ between indexing and querying while matching exact covering intersections.
	rng := rand.New(rand.NewSource(99))
	indexRI := mustNewRegionTermIndexer(t, TermIndexerMaxCells(20))
	queryRI := mustNewRegionTermIndexer(t, TermIndexerMaxCells(4))

	indexRC := &RegionCoverer{
		MinLevel: indexRI.MinLevel(),
		MaxLevel: indexRI.MaxLevel(),
		LevelMod: indexRI.LevelMod(),
		MaxCells: indexRI.MaxCells(),
	}
	queryRC := &RegionCoverer{
		MinLevel: queryRI.MinLevel(),
		MaxLevel: queryRI.MaxLevel(),
		LevelMod: queryRI.LevelMod(),
		MaxCells: queryRI.MaxCells(),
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

func TestRegionTermIndexerEmptyAndFullRegions(t *testing.T) {
	ri := mustNewRegionTermIndexer(t)
	if got := ri.IndexTermsForCanonicalCovering(nil, "p:"); got != nil {
		t.Errorf("RegionTermIndexer.IndexTermsForCanonicalCovering(nil, %q) = %v, want nil", "p:", got)
	}
	if got := ri.QueryTermsForCanonicalCovering(nil, "p:"); got != nil {
		t.Errorf("RegionTermIndexer.QueryTermsForCanonicalCovering(nil, %q) = %v, want nil", "p:", got)
	}
	if got := ri.IndexTerms(EmptyCap(), "p:"); got != nil {
		t.Errorf("RegionTermIndexer.IndexTerms(EmptyCap(), %q) = %v, want nil", "p:", got)
	}
	if got := ri.QueryTerms(EmptyCap(), "p:"); got != nil {
		t.Errorf("RegionTermIndexer.QueryTerms(EmptyCap(), %q) = %v, want nil", "p:", got)
	}

	pi := mustNewPointTermIndexer(t)
	if got := pi.QueryTermsForCanonicalCovering(nil, "p:"); got != nil {
		t.Errorf("PointTermIndexer.QueryTermsForCanonicalCovering(nil, %q) = %v, want nil", "p:", got)
	}
	if got := pi.QueryTerms(EmptyCap(), "p:"); got != nil {
		t.Errorf("PointTermIndexer.QueryTerms(EmptyCap(), %q) = %v, want nil", "p:", got)
	}

	// Indexing FullCap() must match any point query, and querying FullCap() must match any indexed
	// point or region (use MinLevel 0 so FullCap() covers the 6 face cells rather than 6*4^4 cells).
	fullRI := mustNewRegionTermIndexer(t, TermIndexerMinLevel(0))
	fullIndex := make(map[string][]int)
	for _, term := range fullRI.IndexTerms(FullCap(), "p:") {
		fullIndex[term] = append(fullIndex[term], 0)
	}
	point := PointFromLatLng(LatLngFromDegrees(37.42, -122.08))
	if got := matchedDocIDs(fullIndex, fullRI.QueryTermsForPoint(point, "p:")); len(got) != 1 {
		t.Errorf("FullCap() index matched %v for point %v, want doc 0", got, point)
	}

	pointIndex := make(map[string][]int)
	for _, term := range fullRI.IndexTermsForPoint(point, "p:") {
		pointIndex[term] = append(pointIndex[term], 0)
	}
	if got := matchedDocIDs(pointIndex, fullRI.QueryTerms(FullCap(), "p:")); len(got) != 1 {
		t.Errorf("FullCap() query matched %v for indexed point %v, want doc 0", got, point)
	}

	fullPI := mustNewPointTermIndexer(t, TermIndexerMinLevel(0))
	piIndex := make(map[string][]int)
	for _, term := range fullPI.IndexTerms(point, "p:") {
		piIndex[term] = append(piIndex[term], 0)
	}
	if got := matchedDocIDs(piIndex, fullPI.QueryTerms(FullCap(), "p:")); len(got) != 1 {
		t.Errorf("PointTermIndexer FullCap() query matched %v for indexed point %v, want doc 0", got, point)
	}
}

func TestTermIndexerConcurrentUse(t *testing.T) {
	const (
		goroutineCount = 8
		iters          = 50
	)
	point := PointFromLatLng(LatLngFromDegrees(37.42, -122.08))
	region := CapFromCenterArea(point, AvgAreaMetric.Value(10))

	ri := mustNewRegionTermIndexer(t, TermIndexerMaxCells(12), RegionTermIndexerOptimizeForSpace(true))
	pi := mustNewPointTermIndexer(t, TermIndexerMaxCells(12))

	wantRIIndex := ri.IndexTerms(region, "r:")
	wantRIQuery := ri.QueryTerms(region, "r:")
	wantRIPointIndex := ri.IndexTermsForPoint(point, "r:")
	wantRIPointQuery := ri.QueryTermsForPoint(point, "r:")
	wantPIIndex := pi.IndexTerms(point, "p:")
	wantPIQuery := pi.QueryTerms(region, "p:")
	wantPIPointQuery := pi.QueryTermsForPoint(point, "p:")

	start := make(chan struct{})
	var wg sync.WaitGroup
	for range goroutineCount {
		wg.Go(func() {
			<-start
			for range iters {
				if diff := cmp.Diff(wantRIIndex, ri.IndexTerms(region, "r:")); diff != "" {
					t.Errorf("concurrent RegionTermIndexer.IndexTerms(%v, %q) diff (-want +got):\n%s", region, "r:", diff)
					return
				}
				if diff := cmp.Diff(wantRIQuery, ri.QueryTerms(region, "r:")); diff != "" {
					t.Errorf("concurrent RegionTermIndexer.QueryTerms(%v, %q) diff (-want +got):\n%s", region, "r:", diff)
					return
				}
				if diff := cmp.Diff(wantRIPointIndex, ri.IndexTermsForPoint(point, "r:")); diff != "" {
					t.Errorf("concurrent RegionTermIndexer.IndexTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "r:", diff)
					return
				}
				if diff := cmp.Diff(wantRIPointQuery, ri.QueryTermsForPoint(point, "r:")); diff != "" {
					t.Errorf("concurrent RegionTermIndexer.QueryTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "r:", diff)
					return
				}
				if diff := cmp.Diff(wantPIIndex, pi.IndexTerms(point, "p:")); diff != "" {
					t.Errorf("concurrent PointTermIndexer.IndexTerms(%v, %q) diff (-want +got):\n%s", point, "p:", diff)
					return
				}
				if diff := cmp.Diff(wantPIQuery, pi.QueryTerms(region, "p:")); diff != "" {
					t.Errorf("concurrent PointTermIndexer.QueryTerms(%v, %q) diff (-want +got):\n%s", region, "p:", diff)
					return
				}
				if diff := cmp.Diff(wantPIPointQuery, pi.QueryTermsForPoint(point, "p:")); diff != "" {
					t.Errorf("concurrent PointTermIndexer.QueryTermsForPoint(%v, %q) diff (-want +got):\n%s", point, "p:", diff)
					return
				}
			}
		})
	}
	close(start)
	wg.Wait()
}
