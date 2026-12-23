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
	"fmt"
	"unicode"
	"unicode/utf8"
)

// RegionTermIndexer converts spatial regions into index and query terms for use with an inverted index
// (such as a key-value store or search engine).
//
// Typical usage:
//
//	idx := s2.NewRegionTermIndexer()
//	idx.MaxCells = 10
//	for _, term := range idx.IndexTerms(docRegion, "s2:") {
//		invertedIndex[term] = append(invertedIndex[term], docID)
//	}
//	// At query time:
//	for _, term := range idx.QueryTerms(queryRegion, "s2:") {
//		// Union all docIDs in invertedIndex[term].
//	}
//
// The union of documents matching QueryTerms contains all documents whose indexed region intersects the
// query region, along with possible false positives that can be pruned using exact geometric checks on
// the original regions.
//
// If the index contains only points (no regions with area or polylines), use PointTermIndexer instead;
// it omits covering terms and cuts the number of query terms roughly in half.
//
// MinLevel, MaxLevel, LevelMod, OptimizeForSpace, and Marker must have the same values for both
// indexing and querying, otherwise queries will return incorrect results.
// MaxCells may be varied freely between calls (for example, higher MaxCells during indexing for tighter
// coverings and lower MaxCells during querying for fewer lookups).
//
// Once configured, a RegionTermIndexer is safe for concurrent use by multiple goroutines.
type RegionTermIndexer struct {
	// MinLevel and MaxLevel control the minimum and maximum S2Cell levels used to approximate regions.
	// MinLevel is clamped to [0, s2.MaxLevel] and MaxLevel is clamped to [MinLevel, s2.MaxLevel].
	// The defaults in NewRegionTermIndexer (4 and 16) are suitable for regions ranging from about 100 meters
	// to 3000 km across.
	MinLevel int
	MaxLevel int

	// LevelMod increases the effective branching factor of the S2Cell hierarchy by only using cells where
	// (level - MinLevel) is a multiple of LevelMod.
	// Clamped to [1, 3]; the default is 1.
	LevelMod int

	// MaxCells controls the maximum desired number of cells when approximating each region (see RegionCoverer).
	// The default in NewRegionTermIndexer is 8.
	MaxCells int

	// OptimizeForSpace reduces the number of index terms at the expense of more query terms (by roughly a
	// factor of 1.3 with default settings, up to 2.0 as MaxCells grows).
	OptimizeForSpace bool

	// marker is a non-alphanumeric rune used to distinguish covering terms from ancestor terms.
	// Zero defaults to '$'.
	marker rune
}

// Indexing strategy:
//
// Given a query region, we want to find all document regions whose cell coverings intersect the query
// region's covering.
// We split this into finding document cells that are smaller than (or equal to) a query cell, and
// document cells that are larger than a query cell.
//
// Each CellID has two terms: an "ancestor term" (prefix + token) and a "covering term" (prefix + marker
// + token).
// Because there are generally more ancestor terms than covering terms, the marker character is added to
// covering terms.
//
// By default (optimizing for query time):
//   - Indexing emits a covering term for every covering cell (except at trueMaxLevel) and an ancestor
//     term for every covering cell and its ancestors down to MinLevel.
//   - Querying emits an ancestor term for every query covering cell (finding smaller or equal document
//     cells) and a covering term for every proper ancestor of a query covering cell (finding larger
//     document cells).
//
// Two optimizations reduce term counts:
//   - Cells at trueMaxLevel can never be proper ancestors of any query cell, so they are indexed and
//     queried as ancestor terms only.
//   - When OptimizeForSpace is true, same-cell matches are handled via covering terms instead of
//     ancestor terms: indexing omits ancestor terms for non-trueMaxLevel covering cells, and querying
//     adds covering terms for non-trueMaxLevel query cells.

// NewRegionTermIndexer returns a RegionTermIndexer with default settings
// (MinLevel: 4, MaxLevel: 16, LevelMod: 1, MaxCells: 8, Marker: '$').
func NewRegionTermIndexer() *RegionTermIndexer {
	return &RegionTermIndexer{
		MinLevel: 4,
		MaxLevel: 16,
		LevelMod: 1,
		MaxCells: 8,
		marker:   '$',
	}
}

// Marker returns the non-alphanumeric rune used to distinguish covering terms from ancestor terms.
// It returns '$' if no custom marker has been set.
func (ri *RegionTermIndexer) Marker() rune {
	if ri.marker == 0 {
		return '$'
	}
	return ri.marker
}

// SetMarker sets the non-alphanumeric rune used internally to distinguish covering terms from ancestor terms.
// It returns an error without modifying the indexer if ch is zero, not a valid UTF-8 rune, or alphanumeric.
func (ri *RegionTermIndexer) SetMarker(ch rune) error {
	if ch == 0 || !utf8.ValidRune(ch) || unicode.IsLetter(ch) || unicode.IsDigit(ch) {
		return fmt.Errorf("s2: marker %q must be a non-zero, non-alphanumeric rune", ch)
	}
	ri.marker = ch
	return nil
}

// IndexTerms converts region into a set of terms for indexing, prepending prefix to every term.
// prefix distinguishes S2 terms from other terms in the index and should be kept short.
func (ri *RegionTermIndexer) IndexTerms(region Region, prefix string) []string {
	c := termIndexerCoverer(ri.MinLevel, ri.MaxLevel, ri.LevelMod, ri.MaxCells)
	return ri.IndexTermsForCanonicalCovering(c.Covering(region), prefix)
}

// QueryTerms converts a query region into a set of terms, prepending prefix to every term.
// prefix should match the value used when indexing.
func (ri *RegionTermIndexer) QueryTerms(region Region, prefix string) []string {
	c := termIndexerCoverer(ri.MinLevel, ri.MaxLevel, ri.LevelMod, ri.MaxCells)
	return ri.QueryTermsForCanonicalCovering(c.Covering(region), prefix)
}

// IndexTermsForPoint converts a single point into a set of terms for indexing, prepending prefix to every term.
// This is faster than IndexTerms when indexing a point into a region index.
func (ri *RegionTermIndexer) IndexTermsForPoint(point Point, prefix string) []string {
	minLevel, levelMod, trueMaxLevel := termIndexerLevels(ri.MinLevel, ri.MaxLevel, ri.LevelMod)
	return indexTermsForPoint(point, prefix, minLevel, levelMod, trueMaxLevel)
}

// QueryTermsForPoint converts a single query point into a set of terms, prepending prefix to every term.
// This is faster than QueryTerms and produces the same terms as querying a single-point covering.
func (ri *RegionTermIndexer) QueryTermsForPoint(point Point, prefix string) []string {
	minLevel, levelMod, trueMaxLevel := termIndexerLevels(ri.MinLevel, ri.MaxLevel, ri.LevelMod)
	id := cellIDFromPoint(point)
	// All trueMaxLevel cells are indexed only as ancestor terms, so no covering term is needed at trueMaxLevel.
	terms := make([]string, 0, (trueMaxLevel-minLevel)/levelMod+1)
	terms = append(terms, prefix+id.Parent(trueMaxLevel).ToToken())

	// Add covering terms for all proper ancestor cells down to minLevel.
	if level := trueMaxLevel - levelMod; level >= minLevel {
		coveringPrefix := prefix + string(ri.Marker())
		for ; level >= minLevel; level -= levelMod {
			terms = append(terms, coveringPrefix+id.Parent(level).ToToken())
		}
	}
	return terms
}

// IndexTermsForCanonicalCovering converts a precomputed CellUnion covering into a set of terms for
// indexing, prepending prefix to every term.
// covering must be sorted and non-overlapping, with all cell levels satisfying MinLevel, MaxLevel, and
// LevelMod (for example, a covering produced by RegionCoverer with the same level parameters).
func (ri *RegionTermIndexer) IndexTermsForCanonicalCovering(covering CellUnion, prefix string) []string {
	if len(covering) == 0 {
		return nil
	}
	minLevel, levelMod, trueMaxLevel := termIndexerLevels(ri.MinLevel, ri.MaxLevel, ri.LevelMod)
	coveringPrefix := prefix + string(ri.Marker())
	terms := make([]string, 0, 2*len(covering))
	var prevID CellID
	for _, id := range covering {
		level := id.Level()
		token := id.ToToken()
		if level < trueMaxLevel {
			terms = append(terms, coveringPrefix+token)
		}
		if level == trueMaxLevel || !ri.OptimizeForSpace {
			terms = append(terms, prefix+token)
		}
		// Add ancestor terms for all proper ancestors down to minLevel.
		for level -= levelMod; level >= minLevel; level -= levelMod {
			ancestorID := id.Parent(level)
			if prevID != 0 && prevID.Level() > level && prevID.Parent(level) == ancestorID {
				// Because covering is sorted and non-overlapping, prevID already emitted
				// ancestorID and its ancestors.
				break
			}
			terms = append(terms, prefix+ancestorID.ToToken())
		}
		prevID = id
	}
	return terms
}

// QueryTermsForCanonicalCovering converts a precomputed CellUnion covering into a set of query terms,
// prepending prefix to every term.
// covering must be sorted and non-overlapping, with all cell levels satisfying MinLevel, MaxLevel, and
// LevelMod (for example, a covering produced by RegionCoverer with the same level parameters).
func (ri *RegionTermIndexer) QueryTermsForCanonicalCovering(covering CellUnion, prefix string) []string {
	if len(covering) == 0 {
		return nil
	}
	minLevel, levelMod, trueMaxLevel := termIndexerLevels(ri.MinLevel, ri.MaxLevel, ri.LevelMod)
	coveringPrefix := prefix + string(ri.Marker())
	terms := make([]string, 0, 2*len(covering))
	var prevID CellID
	for _, id := range covering {
		// Cells in the covering are always queried as ancestor terms.
		token := id.ToToken()
		terms = append(terms, prefix+token)

		level := id.Level()
		// When optimizing for space, non-trueMaxLevel cells are also queried as covering terms;
		// trueMaxLevel cells are indexed and queried as ancestor terms only.
		if ri.OptimizeForSpace && level < trueMaxLevel {
			terms = append(terms, coveringPrefix+token)
		}
		// Add covering terms for all proper ancestors down to minLevel.
		for level -= levelMod; level >= minLevel; level -= levelMod {
			ancestorID := id.Parent(level)
			if prevID != 0 && prevID.Level() > level && prevID.Parent(level) == ancestorID {
				// prevID already emitted ancestorID and all of its ancestors.
				break
			}
			terms = append(terms, coveringPrefix+ancestorID.ToToken())
		}
		prevID = id
	}
	return terms
}

// PointTermIndexer converts points and spatial query regions into index and query terms for an inverted
// index containing only points.
// Because no indexed document is larger than a single finest-level cell, covering terms are omitted
// completely, cutting the number of query terms roughly in half compared to RegionTermIndexer.
//
// MinLevel, MaxLevel, and LevelMod must have the same values for both indexing and querying, otherwise
// queries will return incorrect results.
// MaxCells may be varied freely between queries.
//
// Once configured, a PointTermIndexer is safe for concurrent use by multiple goroutines.
type PointTermIndexer struct {
	// MinLevel and MaxLevel control the minimum and maximum S2Cell levels used to index points and
	// approximate query regions.
	// MinLevel is clamped to [0, s2.MaxLevel] and MaxLevel is clamped to [MinLevel, s2.MaxLevel].
	// The defaults in NewPointTermIndexer (4 and 16) are suitable for query regions ranging from about
	// 100 meters to 3000 km across.
	MinLevel int
	MaxLevel int

	// LevelMod increases the effective branching factor of the S2Cell hierarchy by only using cells where
	// (level - MinLevel) is a multiple of LevelMod.
	// Clamped to [1, 3]; the default is 1.
	LevelMod int

	// MaxCells controls the maximum desired number of cells when approximating each query region
	// (see RegionCoverer).
	// The default in NewPointTermIndexer is 8.
	MaxCells int
}

// NewPointTermIndexer returns a PointTermIndexer with default settings
// (MinLevel: 4, MaxLevel: 16, LevelMod: 1, MaxCells: 8).
func NewPointTermIndexer() *PointTermIndexer {
	return &PointTermIndexer{
		MinLevel: 4,
		MaxLevel: 16,
		LevelMod: 1,
		MaxCells: 8,
	}
}

// IndexTerms converts point into a set of terms for indexing, prepending prefix to every term.
// prefix distinguishes S2 terms from other terms in the index and should be kept short.
func (pi *PointTermIndexer) IndexTerms(point Point, prefix string) []string {
	minLevel, levelMod, trueMaxLevel := termIndexerLevels(pi.MinLevel, pi.MaxLevel, pi.LevelMod)
	return indexTermsForPoint(point, prefix, minLevel, levelMod, trueMaxLevel)
}

// QueryTerms converts a query region into a set of terms, prepending prefix to every term.
// prefix should match the value used when indexing.
func (pi *PointTermIndexer) QueryTerms(region Region, prefix string) []string {
	c := termIndexerCoverer(pi.MinLevel, pi.MaxLevel, pi.LevelMod, pi.MaxCells)
	return pi.QueryTermsForCanonicalCovering(c.Covering(region), prefix)
}

// QueryTermsForPoint converts a single query point into a set of terms, prepending prefix to every term.
// This is faster than QueryTerms.
func (pi *PointTermIndexer) QueryTermsForPoint(point Point, prefix string) []string {
	_, _, trueMaxLevel := termIndexerLevels(pi.MinLevel, pi.MaxLevel, pi.LevelMod)
	return []string{prefix + cellIDFromPoint(point).Parent(trueMaxLevel).ToToken()}
}

// QueryTermsForCanonicalCovering converts a precomputed CellUnion covering into a set of query terms,
// prepending prefix to every term.
// covering must be sorted and non-overlapping, with all cell levels satisfying MinLevel, MaxLevel, and
// LevelMod (for example, a covering produced by RegionCoverer with the same level parameters).
func (pi *PointTermIndexer) QueryTermsForCanonicalCovering(covering CellUnion, prefix string) []string {
	if len(covering) == 0 {
		return nil
	}
	terms := make([]string, len(covering))
	for i, id := range covering {
		terms[i] = prefix + id.ToToken()
	}
	return terms
}

func termIndexerCoverer(minLevel, maxLevel, levelMod, maxCells int) *RegionCoverer {
	minLevel = clamp(minLevel, 0, MaxLevel)
	maxLevel = clamp(maxLevel, minLevel, MaxLevel)
	levelMod = clamp(levelMod, 1, 3)
	return &RegionCoverer{
		MinLevel: minLevel,
		MaxLevel: maxLevel,
		LevelMod: levelMod,
		MaxCells: maxCells,
	}
}

func termIndexerLevels(minLevel, maxLevel, levelMod int) (clampedMin, clampedMod, trueMax int) {
	clampedMin = clamp(minLevel, 0, MaxLevel)
	clampedMax := clamp(maxLevel, clampedMin, MaxLevel)
	clampedMod = clamp(levelMod, 1, 3)
	trueMax = clampedMax - (clampedMax-clampedMin)%clampedMod
	return clampedMin, clampedMod, trueMax
}

func indexTermsForPoint(point Point, prefix string, minLevel, levelMod, trueMaxLevel int) []string {
	// The finest cell generated below is effectively the covering for point.
	// We index it as an ancestor term only because query regions will never contain a proper descendant
	// of a trueMaxLevel cell.
	id := cellIDFromPoint(point)
	terms := make([]string, 0, (trueMaxLevel-minLevel)/levelMod+1)
	for level := minLevel; level <= trueMaxLevel; level += levelMod {
		terms = append(terms, prefix+id.Parent(level).ToToken())
	}
	return terms
}
