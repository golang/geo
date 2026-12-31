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

const (
	defaultTermIndexerMinLevel = 4
	defaultTermIndexerMaxLevel = 16
	defaultTermIndexerLevelMod = 1
	defaultTermIndexerMaxCells = 8
	defaultTermIndexerMarker   = '$'
)

// TermIndexerOption configures both RegionTermIndexer and PointTermIndexer.
type TermIndexerOption interface {
	RegionTermIndexerOption
	applyTermIndexer(cfg *termIndexerConfig)
}

// RegionTermIndexerOption configures RegionTermIndexer.
// All TermIndexerOption values also implement RegionTermIndexerOption.
type RegionTermIndexerOption interface {
	applyRegionTermIndexer(cfg *termIndexerConfig)
}

// TermIndexerMinLevel sets the minimum Cell level used to approximate regions or index points.
// Valid values are in [0, MaxLevel] and must not exceed the configured max level (default 4).
func TermIndexerMinLevel(level int) TermIndexerOption {
	return termIndexerOptionFunc(func(cfg *termIndexerConfig) {
		cfg.minLevel = level
	})
}

// TermIndexerMaxLevel sets the maximum Cell level used to approximate regions or index points.
// Valid values are in [0, MaxLevel] and must not be less than the configured min level (default 16).
func TermIndexerMaxLevel(level int) TermIndexerOption {
	return termIndexerOptionFunc(func(cfg *termIndexerConfig) {
		cfg.maxLevel = level
	})
}

// TermIndexerLevelMod sets the level modulus, which increases the effective branching factor
// of the Cell hierarchy by only using cells where (level - MinLevel) is a multiple of levelMod.
// Valid values are in [1, 3] (default 1).
func TermIndexerLevelMod(levelMod int) TermIndexerOption {
	return termIndexerOptionFunc(func(cfg *termIndexerConfig) {
		cfg.levelMod = levelMod
	})
}

// TermIndexerMaxCells sets the maximum desired number of cells when approximating each region
// (see RegionCoverer).
// Must be at least 1 (default 8).
func TermIndexerMaxCells(maxCells int) TermIndexerOption {
	return termIndexerOptionFunc(func(cfg *termIndexerConfig) {
		cfg.maxCells = maxCells
	})
}

// RegionTermIndexerOptimizeForSpace controls whether RegionTermIndexer reduces the number of
// index terms at the expense of more query terms (by roughly a factor of 1.3 with default
// settings, up to 2.0 as MaxCells grows; default false).
func RegionTermIndexerOptimizeForSpace(optimize bool) RegionTermIndexerOption {
	return regionTermIndexerOptionFunc(func(cfg *termIndexerConfig) {
		cfg.optimizeForSpace = optimize
	})
}

// RegionTermIndexerMarker sets the non-alphanumeric rune prefixed to a subset of emitted cell
// tokens to distinguish them from plain cell tokens (default '$').
// ch must be a non-zero, valid UTF-8, non-alphanumeric rune.
func RegionTermIndexerMarker(ch rune) RegionTermIndexerOption {
	return regionTermIndexerOptionFunc(func(cfg *termIndexerConfig) {
		cfg.marker = ch
	})
}

// RegionTermIndexer converts spatial regions into index and query terms for use with an inverted index
// (such as a key-value store or search engine).
//
// Typical usage:
//
//	idx, err := s2.NewRegionTermIndexer(s2.TermIndexerMaxCells(10))
//	if err != nil {
//		return err
//	}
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
// The zero value is ready to use with the default settings (MinLevel 4, MaxLevel 16, LevelMod 1,
// MaxCells 8, OptimizeForSpace false, Marker '$'), which are suitable for regions ranging from about
// 100 meters to 3000 km across.
// To customize settings, construct an indexer with NewRegionTermIndexer.
//
// Some emitted terms are plain CellID tokens and some are prefixed with the marker rune (default '$',
// configurable via RegionTermIndexerMarker) to keep the two term kinds distinct.
//
// If the index contains only points (no regions with area or polylines), use PointTermIndexer instead;
// it omits marker-prefixed terms and cuts the number of query terms roughly in half.
//
// MinLevel, MaxLevel, LevelMod, OptimizeForSpace, and Marker must have the same values for both
// indexing and querying, otherwise queries will return incorrect results.
// MaxCells may differ between indexing and querying (for example, higher MaxCells during indexing for
// tighter coverings and lower MaxCells during querying for fewer lookups).
//
// RegionTermIndexer is immutable and safe for concurrent use by multiple goroutines.
type RegionTermIndexer struct {
	// configured distinguishes a zero-value RegionTermIndexer (which uses the defaults)
	// from one created by NewRegionTermIndexer (where minLevel or maxLevel may be 0).
	configured       bool
	minLevel         int
	maxLevel         int
	levelMod         int
	maxCells         int
	optimizeForSpace bool
	marker           rune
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

// NewRegionTermIndexer returns a RegionTermIndexer configured by opts.
// Options are applied in order on top of the defaults (MinLevel 4, MaxLevel 16, LevelMod 1,
// MaxCells 8, OptimizeForSpace false, Marker '$').
// It returns an error if the resulting configuration is invalid.
func NewRegionTermIndexer(opts ...RegionTermIndexerOption) (*RegionTermIndexer, error) {
	cfg := defaultTermIndexerConfig()
	for _, opt := range opts {
		if opt != nil {
			opt.applyRegionTermIndexer(&cfg)
		}
	}
	if err := validateTermIndexerConfig(cfg); err != nil {
		return nil, err
	}
	if !utf8.ValidRune(cfg.marker) {
		return nil, fmt.Errorf("s2: marker %#x must be a valid UTF-8 rune", cfg.marker)
	}
	if cfg.marker == 0 || unicode.IsLetter(cfg.marker) || unicode.IsDigit(cfg.marker) {
		return nil, fmt.Errorf("s2: marker %q must be a non-zero, non-alphanumeric rune", cfg.marker)
	}
	return &RegionTermIndexer{
		configured:       true,
		minLevel:         cfg.minLevel,
		maxLevel:         cfg.maxLevel,
		levelMod:         cfg.levelMod,
		maxCells:         cfg.maxCells,
		optimizeForSpace: cfg.optimizeForSpace,
		marker:           cfg.marker,
	}, nil
}

// MinLevel returns the minimum Cell level used to approximate regions.
func (ri *RegionTermIndexer) MinLevel() int { return ri.config().minLevel }

// MaxLevel returns the maximum Cell level used to approximate regions.
func (ri *RegionTermIndexer) MaxLevel() int { return ri.config().maxLevel }

// LevelMod returns the level modulus used to approximate regions.
func (ri *RegionTermIndexer) LevelMod() int { return ri.config().levelMod }

// MaxCells returns the maximum desired number of cells when approximating each region.
func (ri *RegionTermIndexer) MaxCells() int { return ri.config().maxCells }

// OptimizeForSpace reports whether index size is prioritized over query time.
func (ri *RegionTermIndexer) OptimizeForSpace() bool { return ri.config().optimizeForSpace }

// Marker returns the non-alphanumeric rune prefixed to a subset of emitted cell tokens to distinguish
// them from plain cell tokens (default '$').
func (ri *RegionTermIndexer) Marker() rune { return ri.config().marker }

// IndexTerms converts region into a set of terms for indexing, prepending prefix to every term.
// Terms consist of lowercase ASCII letters, digits, the marker rune (default '$', configurable via
// RegionTermIndexerMarker), and the optional prefix.
// prefix distinguishes S2 terms from other terms in the index and should be kept short.
func (ri *RegionTermIndexer) IndexTerms(region Region, prefix string) []string {
	c := ri.config().coverer()
	return ri.IndexTermsForCanonicalCovering(c.Covering(region), prefix)
}

// QueryTerms converts a query region into a set of terms, prepending prefix to every term.
// prefix should match the value used when indexing.
func (ri *RegionTermIndexer) QueryTerms(region Region, prefix string) []string {
	c := ri.config().coverer()
	return ri.QueryTermsForCanonicalCovering(c.Covering(region), prefix)
}

// IndexTermsForPoint converts a single point into a set of terms for indexing, prepending prefix to every term.
// This is faster than IndexTerms when indexing a point into a region index.
func (ri *RegionTermIndexer) IndexTermsForPoint(point Point, prefix string) []string {
	cfg := ri.config()
	return indexTermsForPoint(point, prefix, cfg.minLevel, cfg.levelMod, cfg.trueMaxLevel())
}

// QueryTermsForPoint converts a single query point into a set of terms, prepending prefix to every term.
// This is faster than QueryTerms and produces the same terms as querying a single-point covering.
func (ri *RegionTermIndexer) QueryTermsForPoint(point Point, prefix string) []string {
	cfg := ri.config()
	trueMaxLevel := cfg.trueMaxLevel()
	id := cellIDFromPoint(point)
	// All trueMaxLevel cells are indexed only as ancestor terms, so no covering term is needed at trueMaxLevel.
	terms := make([]string, 0, (trueMaxLevel-cfg.minLevel)/cfg.levelMod+1)
	terms = append(terms, prefix+id.Parent(trueMaxLevel).ToToken())

	// Query covering terms for all proper ancestor cells down to minLevel.
	if level := trueMaxLevel - cfg.levelMod; level >= cfg.minLevel {
		coveringPrefix := prefix + string(cfg.marker)
		for ; level >= cfg.minLevel; level -= cfg.levelMod {
			terms = append(terms, coveringPrefix+id.Parent(level).ToToken())
		}
	}
	return terms
}

// IndexTermsForCanonicalCovering converts a precomputed CellUnion covering into a set of terms for
// indexing, prepending prefix to every term.
// covering must consist of valid cells, be sorted and non-overlapping, and have all cell levels
// satisfying MinLevel, MaxLevel, and LevelMod (for example, a covering produced by
// RegionCoverer.Covering with the same level parameters).
// Other CellUnion values can be passed directly to IndexTerms (as *CellUnion) instead.
func (ri *RegionTermIndexer) IndexTermsForCanonicalCovering(covering CellUnion, prefix string) []string {
	if len(covering) == 0 {
		return nil
	}
	cfg := ri.config()
	trueMaxLevel := cfg.trueMaxLevel()
	coveringPrefix := prefix + string(cfg.marker)
	terms := make([]string, 0, 2*len(covering))
	var prevID CellID
	for _, id := range covering {
		level := id.Level()
		token := id.ToToken()
		if level < trueMaxLevel {
			terms = append(terms, coveringPrefix+token)
		}
		if level == trueMaxLevel || !cfg.optimizeForSpace {
			terms = append(terms, prefix+token)
		}
		// Add ancestor terms for all proper ancestors down to minLevel.
		for level -= cfg.levelMod; level >= cfg.minLevel; level -= cfg.levelMod {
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
// covering must consist of valid cells, be sorted and non-overlapping, and have all cell levels
// satisfying MinLevel, MaxLevel, and LevelMod (for example, a covering produced by
// RegionCoverer.Covering with the same level parameters).
// Other CellUnion values can be passed directly to QueryTerms (as *CellUnion) instead.
func (ri *RegionTermIndexer) QueryTermsForCanonicalCovering(covering CellUnion, prefix string) []string {
	if len(covering) == 0 {
		return nil
	}
	cfg := ri.config()
	trueMaxLevel := cfg.trueMaxLevel()
	coveringPrefix := prefix + string(cfg.marker)
	terms := make([]string, 0, 2*len(covering))
	var prevID CellID
	for _, id := range covering {
		// Cells in the covering are always queried as ancestor terms.
		token := id.ToToken()
		terms = append(terms, prefix+token)

		level := id.Level()
		// When optimizing for space, non-trueMaxLevel cells are also queried as covering terms;
		// trueMaxLevel cells are indexed and queried as ancestor terms only.
		if cfg.optimizeForSpace && level < trueMaxLevel {
			terms = append(terms, coveringPrefix+token)
		}
		// Query covering terms for all proper ancestors down to minLevel.
		for level -= cfg.levelMod; level >= cfg.minLevel; level -= cfg.levelMod {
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
// Because no indexed document is larger than a single finest-level cell, marker-prefixed terms are
// omitted completely, cutting the number of query terms roughly in half compared to RegionTermIndexer.
//
// The zero value is ready to use with the default settings (MinLevel 4, MaxLevel 16, LevelMod 1,
// MaxCells 8), which are suitable for query regions ranging from about 100 meters to 3000 km across.
// To customize settings, construct an indexer with NewPointTermIndexer.
//
// MinLevel, MaxLevel, and LevelMod must have the same values for both indexing and querying, otherwise
// queries will return incorrect results.
// MaxCells may differ between queries.
//
// PointTermIndexer is immutable and safe for concurrent use by multiple goroutines.
type PointTermIndexer struct {
	// configured distinguishes a zero-value PointTermIndexer (which uses the defaults)
	// from one created by NewPointTermIndexer (where minLevel or maxLevel may be 0).
	configured bool
	minLevel   int
	maxLevel   int
	levelMod   int
	maxCells   int
}

// NewPointTermIndexer returns a PointTermIndexer configured by opts.
// Options are applied in order on top of the defaults (MinLevel 4, MaxLevel 16, LevelMod 1,
// MaxCells 8).
// It returns an error if the resulting configuration is invalid.
func NewPointTermIndexer(opts ...TermIndexerOption) (*PointTermIndexer, error) {
	cfg := defaultTermIndexerConfig()
	for _, opt := range opts {
		if opt != nil {
			opt.applyTermIndexer(&cfg)
		}
	}
	if err := validateTermIndexerConfig(cfg); err != nil {
		return nil, err
	}
	return &PointTermIndexer{
		configured: true,
		minLevel:   cfg.minLevel,
		maxLevel:   cfg.maxLevel,
		levelMod:   cfg.levelMod,
		maxCells:   cfg.maxCells,
	}, nil
}

// MinLevel returns the minimum Cell level used to index points and approximate query regions.
func (pi *PointTermIndexer) MinLevel() int { return pi.config().minLevel }

// MaxLevel returns the maximum Cell level used to index points and approximate query regions.
func (pi *PointTermIndexer) MaxLevel() int { return pi.config().maxLevel }

// LevelMod returns the level modulus used to index points and approximate query regions.
func (pi *PointTermIndexer) LevelMod() int { return pi.config().levelMod }

// MaxCells returns the maximum desired number of cells when approximating each query region.
func (pi *PointTermIndexer) MaxCells() int { return pi.config().maxCells }

// IndexTerms converts point into a set of terms for indexing, prepending prefix to every term.
// Terms consist of lowercase ASCII letters, digits, and the optional prefix.
// prefix distinguishes S2 terms from other terms in the index and should be kept short.
func (pi *PointTermIndexer) IndexTerms(point Point, prefix string) []string {
	cfg := pi.config()
	return indexTermsForPoint(point, prefix, cfg.minLevel, cfg.levelMod, cfg.trueMaxLevel())
}

// QueryTerms converts a query region into a set of terms, prepending prefix to every term.
// prefix should match the value used when indexing.
func (pi *PointTermIndexer) QueryTerms(region Region, prefix string) []string {
	c := pi.config().coverer()
	return pi.QueryTermsForCanonicalCovering(c.Covering(region), prefix)
}

// QueryTermsForPoint converts a single query point into a set of terms, prepending prefix to every term.
// This is faster than QueryTerms.
func (pi *PointTermIndexer) QueryTermsForPoint(point Point, prefix string) []string {
	cfg := pi.config()
	return []string{prefix + cellIDFromPoint(point).Parent(cfg.trueMaxLevel()).ToToken()}
}

// QueryTermsForCanonicalCovering converts a precomputed CellUnion covering into a set of query terms,
// prepending prefix to every term.
// covering must consist of valid cells, be sorted and non-overlapping, and have all cell levels
// satisfying MinLevel, MaxLevel, and LevelMod (for example, a covering produced by
// RegionCoverer.Covering with the same level parameters).
// Other CellUnion values can be passed directly to QueryTerms (as *CellUnion) instead.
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

type termIndexerConfig struct {
	minLevel         int
	maxLevel         int
	levelMod         int
	maxCells         int
	optimizeForSpace bool
	marker           rune
}

type termIndexerOptionFunc func(*termIndexerConfig)

func (f termIndexerOptionFunc) applyTermIndexer(cfg *termIndexerConfig)       { f(cfg) }
func (f termIndexerOptionFunc) applyRegionTermIndexer(cfg *termIndexerConfig) { f(cfg) }

type regionTermIndexerOptionFunc func(*termIndexerConfig)

func (f regionTermIndexerOptionFunc) applyRegionTermIndexer(cfg *termIndexerConfig) { f(cfg) }

func defaultTermIndexerConfig() termIndexerConfig {
	return termIndexerConfig{
		minLevel: defaultTermIndexerMinLevel,
		maxLevel: defaultTermIndexerMaxLevel,
		levelMod: defaultTermIndexerLevelMod,
		maxCells: defaultTermIndexerMaxCells,
		marker:   defaultTermIndexerMarker,
	}
}

func validateTermIndexerConfig(cfg termIndexerConfig) error {
	if cfg.minLevel < 0 || cfg.minLevel > MaxLevel {
		return fmt.Errorf("s2: min level %d must be in [0, %d]", cfg.minLevel, MaxLevel)
	}
	if cfg.maxLevel < 0 || cfg.maxLevel > MaxLevel {
		return fmt.Errorf("s2: max level %d must be in [0, %d]", cfg.maxLevel, MaxLevel)
	}
	if cfg.minLevel > cfg.maxLevel {
		return fmt.Errorf("s2: min level %d must not exceed max level %d", cfg.minLevel, cfg.maxLevel)
	}
	if cfg.levelMod < 1 || cfg.levelMod > 3 {
		return fmt.Errorf("s2: level mod %d must be in [1, 3]", cfg.levelMod)
	}
	if cfg.maxCells < 1 {
		return fmt.Errorf("s2: max cells %d must be at least 1", cfg.maxCells)
	}
	return nil
}

func (c termIndexerConfig) trueMaxLevel() int {
	return c.maxLevel - (c.maxLevel-c.minLevel)%c.levelMod
}

func (c termIndexerConfig) coverer() *RegionCoverer {
	return &RegionCoverer{
		MinLevel: c.minLevel,
		MaxLevel: c.maxLevel,
		LevelMod: c.levelMod,
		MaxCells: c.maxCells,
	}
}

func (ri *RegionTermIndexer) config() termIndexerConfig {
	if !ri.configured {
		return defaultTermIndexerConfig()
	}
	return termIndexerConfig{
		minLevel:         ri.minLevel,
		maxLevel:         ri.maxLevel,
		levelMod:         ri.levelMod,
		maxCells:         ri.maxCells,
		optimizeForSpace: ri.optimizeForSpace,
		marker:           ri.marker,
	}
}

func (pi *PointTermIndexer) config() termIndexerConfig {
	if !pi.configured {
		return defaultTermIndexerConfig()
	}
	return termIndexerConfig{
		minLevel: pi.minLevel,
		maxLevel: pi.maxLevel,
		levelMod: pi.levelMod,
		maxCells: pi.maxCells,
	}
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
