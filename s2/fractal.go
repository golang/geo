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
	"math/rand/v2"

	"github.com/golang/geo/r2"
	"github.com/golang/geo/r3"
	"github.com/golang/geo/s1"
)

const (
	// minDimensionForMinRadiusAtLevel1 is -log(4)/log((2 + cbrt(2) - cbrt(4))/6),
	// the threshold dimension above which the minimum radius is attained at a
	// vertex created by the first subdivision step rather than the original
	// triangle incircle.
	minDimensionForMinRadiusAtLevel1 = 1.0852230903040407
)

var (
	// defaultFractalDimension is log(4)/log(3) (~1.26), corresponding to the
	// standard Koch curve.
	defaultFractalDimension = math.Log(4) / math.Log(3)
)

// Fractal generates "Koch snowflake" fractal loops on the unit sphere with
// configurable fractal dimension (in [1.0, 2.0)) and subdivision levels.
//
// The fractal starts with an equilateral triangle and recursively subdivides
// each edge into four segments of equal length, yielding 3*(4**n) edges at
// level n. Multi-level fractals are supported by setting MinLevel to a
// non-negative value less than MaxLevel.
//
// The zero value of Fractal is ready to use with default settings (MaxLevel 0,
// MinLevel -1, standard Koch dimension log(4)/log(3), and a default
// deterministic PRNG). Use NewFractal to supply a custom random generator.
// Fractal instances are not safe for concurrent use because MakeLoop and
// MakeLoopForFrame mutate the underlying random generator.
type Fractal struct {
	initialized    bool
	rng            *rand.Rand
	maxLevel       int
	minLevelArg    int
	minLevel       int
	dimension      float64
	edgeFraction   float64
	offsetFraction float64
}

// NewFractal returns a new Fractal using rng for multi-level subdivision
// choices. If rng is nil, a default deterministic generator is used.
func NewFractal(rng *rand.Rand) *Fractal {
	if rng == nil {
		rng = rand.New(rand.NewPCG(1, 2))
	}
	f := &Fractal{
		initialized: true,
		rng:         rng,
		maxLevel:    0,
		minLevelArg: -1,
		minLevel:    0,
		dimension:   defaultFractalDimension,
	}
	f.computeOffsets()
	return f
}

func (f *Fractal) ensureInit() {
	if f.initialized {
		return
	}
	f.initialized = true
	if f.rng == nil {
		f.rng = rand.New(rand.NewPCG(1, 2))
	}
	f.maxLevel = 0
	f.minLevelArg = -1
	f.minLevel = 0
	f.dimension = defaultFractalDimension
	f.computeOffsets()
}

// SetMaxLevel sets the maximum subdivision level.
// Negative values are clamped to 0.
func (f *Fractal) SetMaxLevel(maxLevel int) {
	f.ensureInit()
	if maxLevel < 0 {
		maxLevel = 0
	}
	f.maxLevel = maxLevel
	f.computeMinLevel()
}

// MaxLevel returns the configured maximum subdivision level (default 0).
func (f *Fractal) MaxLevel() int {
	if !f.initialized {
		return 0
	}
	return f.maxLevel
}

// SetMinLevel sets the minimum subdivision level. A value of -1 (the default)
// causes the effective minimum level to equal MaxLevel. Values less than -1
// are clamped to -1.
//
// Calling SetMinLevel before SetMaxLevel preserves the requested value so it
// takes effect once SetMaxLevel raises the maximum level; when MinLevel exceeds
// MaxLevel, the effective minimum level is clamped to MaxLevel.
func (f *Fractal) SetMinLevel(minLevel int) {
	f.ensureInit()
	if minLevel < -1 {
		minLevel = -1
	}
	f.minLevelArg = minLevel
	f.computeMinLevel()
}

// MinLevel returns the configured minimum subdivision level (default -1).
func (f *Fractal) MinLevel() int {
	if !f.initialized {
		return -1
	}
	return f.minLevelArg
}

// SetLevelForApproxMinEdges sets the minimum subdivision level to produce
// approximately minEdges edges, rounded to a nearby value of 3*(4**n).
// Values less than 3 are clamped to level 0.
func (f *Fractal) SetLevelForApproxMinEdges(minEdges int) {
	if minEdges < 3 {
		f.SetMinLevel(0)
		return
	}
	f.SetMinLevel(int(math.Round(0.5 * math.Log2(float64(minEdges)/3))))
}

// SetLevelForApproxMaxEdges sets the maximum subdivision level to produce
// approximately maxEdges edges, rounded to a nearby value of 3*(4**n).
// Values less than 3 are clamped to level 0.
func (f *Fractal) SetLevelForApproxMaxEdges(maxEdges int) {
	if maxEdges < 3 {
		f.SetMaxLevel(0)
		return
	}
	f.SetMaxLevel(int(math.Round(0.5 * math.Log2(float64(maxEdges)/3))))
}

// SetFractalDimension sets the fractal dimension in [1.0, 2.0).
// The default is log(4)/log(3) (~1.26), corresponding to the standard Koch curve.
// Panics if dimension is outside [1.0, 2.0) or NaN.
func (f *Fractal) SetFractalDimension(dimension float64) {
	f.ensureInit()
	if !(dimension >= 1.0 && dimension < 2.0) {
		panic("s2: fractal dimension must be in [1.0, 2.0)")
	}
	f.dimension = dimension
	f.computeOffsets()
}

// FractalDimension returns the configured fractal dimension (default log(4)/log(3)).
func (f *Fractal) FractalDimension() float64 {
	if !f.initialized {
		return defaultFractalDimension
	}
	return f.dimension
}

// MinRadiusFactor returns a lower bound on the ratio (Rmin / R), where R is
// the nominal radius passed to MakeLoop and Rmin is the minimum distance from
// the fractal boundary to its center (measured in the tangent plane).
func (f *Fractal) MinRadiusFactor() float64 {
	dim, edgeFrac := f.dimension, f.edgeFraction
	if !f.initialized {
		dim = defaultFractalDimension
		edgeFrac = math.Pow(4.0, -1.0/dim)
	}
	if dim >= minDimensionForMinRadiusAtLevel1 {
		return math.Sqrt(1 + 3*edgeFrac*(edgeFrac-1))
	}
	return 0.5
}

// MaxRadiusFactor returns the ratio (Rmax / R), where R is the nominal radius
// passed to MakeLoop and Rmax is the maximum distance from the fractal
// boundary to its center (measured in the tangent plane).
func (f *Fractal) MaxRadiusFactor() float64 {
	offsetFrac := f.offsetFraction
	if !f.initialized {
		edgeFrac := math.Pow(4.0, -1.0/defaultFractalDimension)
		offsetFrac = math.Sqrt(edgeFrac - 0.25)
	}
	return math.Max(1.0, offsetFrac*sqrt3+0.5)
}

// MakeLoop returns a fractal loop centered at center with the given nominal
// radius.
//
// To avoid self-intersections, the fractal is first drawn in the 2D tangent
// plane to the unit sphere at center with radius nominalRadius.Radians() and
// then projected onto the sphere. This tangent-plane projection slightly
// shrinks the resulting spherical loop relative to nominalRadius; callers
// should pass a positive nominalRadius well below pi/2 radians to limit
// projection distortion.
func (f *Fractal) MakeLoop(center Point, nominalRadius s1.Angle) *Loop {
	f.ensureInit()
	frame := getFrame(center)
	return f.makeLoopFromMatrix(frame, nominalRadius)
}

// MakeLoopForFrame returns a fractal loop centered around zAxis with the first
// vertex in the direction of the positive xAxis. The vectors (xAxis, yAxis,
// zAxis) must form a right-handed orthonormal frame.
//
// As with MakeLoop, the fractal is drawn in the 2D tangent plane at zAxis with
// radius nominalRadius.Radians() and projected onto the unit sphere; callers
// should pass a positive nominalRadius well below pi/2 radians to limit
// projection distortion.
func (f *Fractal) MakeLoopForFrame(xAxis, yAxis, zAxis Point, nominalRadius s1.Angle) *Loop {
	f.ensureInit()
	var frame matrix3x3
	frame.setCol(0, xAxis)
	frame.setCol(1, yAxis)
	frame.setCol(2, zAxis)
	return f.makeLoopFromMatrix(frame, nominalRadius)
}

func (f *Fractal) makeLoopFromMatrix(frame matrix3x3, nominalRadius s1.Angle) *Loop {
	r2pts := f.r2Vertices()
	verts := make([]Point, 0, len(r2pts))
	r := nominalRadius.Radians()
	for _, pt := range r2pts {
		p := Point{r3.Vector{X: pt.X * r, Y: pt.Y * r, Z: 1}}
		verts = append(verts, Point{fromFrame(frame, p).Normalize()})
	}
	return LoopFromPoints(verts)
}

func (f *Fractal) computeMinLevel() {
	if f.minLevelArg >= 0 && f.minLevelArg <= f.maxLevel {
		f.minLevel = f.minLevelArg
	} else {
		f.minLevel = f.maxLevel
	}
}

func (f *Fractal) computeOffsets() {
	f.edgeFraction = math.Pow(4.0, -1.0/f.dimension)
	f.offsetFraction = math.Sqrt(f.edgeFraction - 0.25)
}

func (f *Fractal) r2Vertices() []r2.Point {
	var capHint int
	if f.minLevel >= 0 && f.minLevel <= 14 {
		capHint = 3 << (2 * f.minLevel)
	}
	vertices := make([]r2.Point, 0, capHint)
	v0 := r2.Point{X: 1.0, Y: 0.0}
	v1 := r2.Point{X: -0.5, Y: sqrt3 / 2}
	v2 := r2.Point{X: -0.5, Y: -sqrt3 / 2}
	f.r2VerticesHelper(v0, v1, 0, &vertices)
	f.r2VerticesHelper(v1, v2, 0, &vertices)
	f.r2VerticesHelper(v2, v0, 0, &vertices)
	return vertices
}

func (f *Fractal) r2VerticesHelper(v0, v4 r2.Point, level int, vertices *[]r2.Point) {
	levelsRemaining := f.maxLevel - level + 1
	if level >= f.minLevel && (levelsRemaining <= 1 || f.rng.IntN(levelsRemaining) == 0) {
		*vertices = append(*vertices, v0)
		return
	}

	dir := v4.Sub(v0)
	v1 := v0.Add(dir.Mul(f.edgeFraction))
	v2 := v0.Add(v4).Mul(0.5).Sub(dir.Ortho().Mul(f.offsetFraction))
	v3 := v4.Sub(dir.Mul(f.edgeFraction))

	f.r2VerticesHelper(v0, v1, level+1, vertices)
	f.r2VerticesHelper(v1, v2, level+1, vertices)
	f.r2VerticesHelper(v2, v3, level+1, vertices)
	f.r2VerticesHelper(v3, v4, level+1, vertices)
}
