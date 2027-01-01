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

	"github.com/golang/geo/r3"
	"github.com/golang/geo/s1"
)

// PolylineSimplifier is a helper for simplifying polylines. It computes a
// maximal edge that intersects a sequence of discs and optionally avoids a
// different sequence of discs. The results are conservative in that the edge is
// guaranteed to intersect or avoid the specified discs using exact arithmetic.
//
// Init must be called before using a zero-value PolylineSimplifier (or use
// NewPolylineSimplifier).
//
// Example usage to simplify a polyline into edges within maxError of the
// original vertices:
//
//	var s PolylineSimplifier
//	s.Init(v[0])
//	for i := 1; i < len(v); i++ {
//		if !s.Extend(v[i]) {
//			outputEdge(s.Src(), v[i-1])
//			s.Init(v[i-1])
//		}
//		s.TargetDisc(v[i], maxError)
//	}
//	outputEdge(s.Src(), v[len(v)-1])
//
// Note that points targeted by TargetDisc do not need to be the same as
// candidate endpoints passed to Extend (for example, endpoints may be snapped
// to E7 coordinates or CellID centers).
//
// Constraints should be added in increasing order of distance from Src because
// PolylineSimplifier tracks acceptable bearings rather than distances to discs.
type PolylineSimplifier struct {
	src            Point       // Output edge source vertex.
	xDir, yDir     Point       // Orthogonal frame (unnormalized, equal length) at src.
	window         s1.Interval // Allowable range of bearings; always full, empty, or length < pi.
	excludedRanges []s1.Interval
	rangesToAvoid  []rangeToAvoid
}

// rangeToAvoid stores an avoided disc's angular range until window is
// constrained to less than 180 degrees by TargetDisc.
type rangeToAvoid struct {
	interval s1.Interval
	onLeft   bool
}

// NewPolylineSimplifier returns a PolylineSimplifier initialized with src.
func NewPolylineSimplifier(src Point) *PolylineSimplifier {
	var s PolylineSimplifier
	s.Init(src)
	return &s
}

// Init starts a new simplified edge at src.
func (s *PolylineSimplifier) Init(src Point) {
	s.src = src
	s.window = s1.FullInterval()
	s.excludedRanges = s.excludedRanges[:0]
	s.rangesToAvoid = s.rangesToAvoid[:0]

	// Precompute basis vectors for the tangent space at src. This is similar to
	// getFrame except we do not normalize the vectors; both basis vectors
	// below have the same magnitude (up to Point.Normalize length error).
	//
	// We define yDir as the cross product of src and the basis vector for the
	// axis i whose component magnitude in src is smallest, and xDir as
	// yDir.Cross(src).
	ax, ay, az := math.Abs(src.X), math.Abs(src.Y), math.Abs(src.Z)
	switch {
	case ax < ay && ax < az:
		s.yDir = Point{r3.Vector{X: 0, Y: src.Z, Z: -src.Y}}
		s.xDir = Point{r3.Vector{X: src.Y*src.Y + src.Z*src.Z, Y: -src.Y * src.X, Z: -src.Z * src.X}}
	case ay < az:
		s.yDir = Point{r3.Vector{X: -src.Z, Y: 0, Z: src.X}}
		s.xDir = Point{r3.Vector{X: -src.X * src.Y, Y: src.Z*src.Z + src.X*src.X, Z: -src.Z * src.Y}}
	default:
		s.yDir = Point{r3.Vector{X: src.Y, Y: -src.X, Z: 0}}
		s.xDir = Point{r3.Vector{X: -src.X * src.Z, Y: -src.Y * src.Z, Z: src.X*src.X + src.Y*src.Y}}
	}
}

// Src returns the source vertex of the current simplified output edge.
func (s *PolylineSimplifier) Src() Point {
	return s.src
}

// Extend reports whether the edge (Src(), dst) satisfies all targeting and
// avoidance constraints added so far. Returns false if the edge would be longer
// than 90 degrees (such edges are not supported).
func (s *PolylineSimplifier) Extend(dst Point) bool {
	// Limit maximum edge length to 90 degrees to simplify error bounds.
	if ChordAngleBetweenPoints(s.src, dst) > s1.RightChordAngle {
		return false
	}

	dir := s.direction(dst)
	if !s.window.Contains(dir) {
		return false
	}

	for _, excl := range s.excludedRanges {
		if excl.Contains(dir) {
			return false
		}
	}

	for _, r := range s.rangesToAvoid {
		if r.interval.Contains(dir) {
			return false
		}
	}
	return true
}

// TargetDisc requires that the output edge pass through the disc of radius r
// centered at p. Returns true if it is still possible to satisfy all
// constraints added so far, or if wide (>= 180-degree) target exclusions are
// deferred until window is constrained to less than 180 degrees.
func (s *PolylineSimplifier) TargetDisc(p Point, r s1.ChordAngle) bool {
	if r < 0 {
		s.clearWindow()
		return false
	}
	if s.window.IsEmpty() {
		return false
	}
	// Shrink the target interval by the maximum error from all sources.
	semiwidth, _ := s.semiwidth(p, r, -1 /* round down */)
	if semiwidth >= math.Pi {
		// The target disc contains src (or is intersected by every 90-degree
		// ray from src), so there is nothing to constrain.
		return true
	}
	if semiwidth < 0 {
		s.clearWindow()
		return false
	}

	center := s.direction(p)
	target := s1.IntervalFromEndpoints(center, center).Expanded(semiwidth)
	if target.IsFull() {
		return true
	}

	// Maintain the invariant that window is always full, empty, or of length
	// < pi. Intersecting a >= pi target directly via s1.Interval.Intersection
	// would take the convex hull when the true intersection has two disjoint arcs
	// (including opposite pi-length semicircles).
	if semiwidth >= math.Pi/2 || target.Length() >= math.Pi {
		excl := target.Complement()
		if s.window.IsFull() {
			s.excludedRanges = append(s.excludedRanges, excl)
			return true
		}
		keep, shrunk, ok := s.clipExcludedRange(excl)
		if !ok {
			return false
		}
		if keep {
			s.excludedRanges = append(s.excludedRanges, excl)
		}
		if shrunk && len(s.excludedRanges) > 0 && !s.applyExcludedRanges() {
			return false
		}
		return true
	}

	s.window = s.window.Intersection(target)
	if s.window.IsEmpty() {
		s.clearWindow()
		return false
	}

	// Any deferred discs to avoid can now be applied since window.Length() < pi
	// (avoidRange assumes window.Length() < pi).
	for _, ra := range s.rangesToAvoid {
		s.avoidRange(ra.interval, ra.onLeft)
	}
	s.rangesToAvoid = s.rangesToAvoid[:0]
	if s.window.IsEmpty() {
		s.clearWindow()
		return false
	}

	if len(s.excludedRanges) > 0 && !s.applyExcludedRanges() {
		return false
	}
	return true
}

// AvoidDisc requires that the output edge avoid the disc of radius r centered
// at p. discOnLeft specifies whether the disc must lie to the left or right of
// the output edge AB, allowing the simplified edge to preserve topology with
// respect to nearby points.
//
// More precisely, let AB be the output edge and P be the center of the disc of
// radius r. Then AvoidDisc ensures that:
//
//	(1) Distance(AB, P) > r, and
//	(2) if Dot(AB, AP) > 0, then Sign(A, B, P) is true iff discOnLeft is true.
//
// Condition (2) means that discOnLeft has an effect if and only if P is not
// behind the source vertex A with respect to the direction AB.
//
// When simplifying a polyline ABCDE that already avoids points X_i, after
// adding ABC and extending to D, find the points X_i near edge CD and discard
// those with AX_i <= AC or AX_i >= AD. Then X_i is to the left of the polyline
// iff OrderedCCW(A, D, X_i, C) is true (simply testing Sign(C, D, X_i) or
// Sign(A, D, X_i) does not handle all cases).
//
// Returns true if the disc can still be avoided given previous constraints, or
// if avoidance is deferred until window is constrained to less than 180 degrees.
func (s *PolylineSimplifier) AvoidDisc(p Point, r s1.ChordAngle, discOnLeft bool) bool {
	if r < 0 {
		return !s.window.IsEmpty()
	}
	if s.window.IsEmpty() {
		return false
	}
	// Expand the avoided interval by the maximum error from all sources.
	semiwidth, sideErr := s.semiwidth(p, r, 1 /* round up */)
	if semiwidth >= math.Pi-machineEpsilon64 {
		// The disc to avoid contains src or covers all bearings, so it cannot
		// be avoided.
		s.clearWindow()
		return false
	}
	if semiwidth < 0 {
		// Every point in the disc is strictly beyond 90 degrees from src and
		// antipodal, so any edge accepted by Extend automatically avoids it.
		return true
	}

	// Compute the disallowed range of bearings: at least semiwidth on both
	// sides (to satisfy Distance(AB, P) > r even when semiwidth > pi/2) and at
	// least pi/2 + sideErr on the discOnLeft side (to satisfy condition (2)
	// conservatively despite directional error in direction(p) and direction(dst)).
	center := s.direction(p)
	sideHalf := max(semiwidth, math.Pi/2+sideErr)
	discHalf := semiwidth
	dleft, dright := discHalf, sideHalf
	if discOnLeft {
		dleft, dright = sideHalf, discHalf
	}
	if dleft+dright >= 2*math.Pi-2*machineEpsilon64 {
		s.clearWindow()
		return false
	}
	avoidInterval := s1.IntervalFromEndpoints(
		math.Remainder(center-dright, 2*math.Pi),
		math.Remainder(center+dleft, 2*math.Pi),
	)
	if avoidInterval.IsFull() || avoidInterval.Length() < dleft+dright-1e-12 {
		s.clearWindow()
		return false
	}

	if s.window.IsFull() {
		// Discs to avoid cannot be collapsed into a single interval until
		// window is reduced to less than 180 degrees by TargetDisc.
		s.rangesToAvoid = append(s.rangesToAvoid, rangeToAvoid{
			interval: avoidInterval,
			onLeft:   discOnLeft,
		})
		return true
	}
	s.avoidRange(avoidInterval, discOnLeft)
	if s.window.IsEmpty() {
		s.clearWindow()
		return false
	}
	if len(s.excludedRanges) > 0 && !s.applyExcludedRanges() {
		return false
	}
	return true
}

func (s *PolylineSimplifier) clearWindow() {
	s.window = s1.EmptyInterval()
	s.excludedRanges = s.excludedRanges[:0]
	s.rangesToAvoid = s.rangesToAvoid[:0]
}

// clipExcludedRange applies a single excluded interval against a non-empty,
// non-full window (length < pi). It returns:
//   - keep: whether excl must remain in excludedRanges (strictly interior or
//     touching window only at an endpoint without shrinking it),
//   - shrunk: whether window was strictly narrowed,
//   - ok: false if window became empty (in which case clearWindow was called).
func (s *PolylineSimplifier) clipExcludedRange(excl s1.Interval) (keep, shrunk, ok bool) {
	if excl.ContainsInterval(s.window) {
		s.clearWindow()
		return false, false, false
	}
	if !s.window.Intersects(excl) {
		return false, false, true
	}
	if s.window.InteriorContainsInterval(excl) {
		return true, false, true
	}
	var next s1.Interval
	switch {
	case excl.Lo == s.window.Lo:
		next = s1.IntervalFromEndpoints(excl.Hi, s.window.Hi)
	case excl.Hi == s.window.Hi:
		next = s1.IntervalFromEndpoints(s.window.Lo, excl.Lo)
	default:
		next = s.window.Intersection(excl.Complement())
	}
	if next.IsEmpty() {
		s.clearWindow()
		return false, false, false
	}
	if next != s.window {
		s.window = next
		return false, true, true
	}
	// excl only touches window at an endpoint (without shrinking it); keep it
	// so Extend still rejects that exact boundary bearing.
	return true, false, true
}

// applyExcludedRanges re-filters deferred obtuse TargetDisc exclusions against
// the narrowed window (length < pi), clipping endpoints where possible and
// keeping any exclusion strictly contained inside (or endpoint-touching) window.
func (s *PolylineSimplifier) applyExcludedRanges() bool {
	for {
		shrunk := false
		kept := s.excludedRanges[:0]
		for _, excl := range s.excludedRanges {
			keep, clipped, ok := s.clipExcludedRange(excl)
			if !ok {
				return false
			}
			if clipped {
				shrunk = true
			}
			if keep {
				kept = append(kept, excl)
			}
		}
		s.excludedRanges = kept
		if !shrunk || len(s.excludedRanges) == 0 {
			return !s.window.IsEmpty()
		}
	}
}

func (s *PolylineSimplifier) avoidRange(avoidInterval s1.Interval, discOnLeft bool) {
	// If avoidInterval is a proper subset of window, discard the subinterval
	// pointing away from the disc (it cannot contain an acceptable edge
	// direction given window is less than 180 degrees and discOnLeft is computed
	// relative to the input polyline).
	if s.window.ContainsInterval(avoidInterval) {
		if discOnLeft {
			s.window = s1.IntervalFromEndpoints(s.window.Lo, avoidInterval.Lo)
		} else {
			s.window = s1.IntervalFromEndpoints(avoidInterval.Hi, s.window.Hi)
		}
	} else {
		s.window = s.window.Intersection(avoidInterval.Complement())
	}
}

func (s *PolylineSimplifier) direction(p Point) float64 {
	return math.Atan2(p.Dot(s.yDir.Vector), p.Dot(s.xDir.Vector))
}

// semiwidth computes half the angle in radians subtended from src by a disc of
// radius r centered at p, rounding conservatively up (roundDirection == +1) or
// down (roundDirection == -1). It also returns sideErr, the directional error
// margin needed on the pi/2 side of AvoidDisc's condition (2) exclusion.
func (s *PolylineSimplifier) semiwidth(p Point, r s1.ChordAngle, roundDirection float64) (float64, float64) {
	const dblErr = 0.5 * machineEpsilon64

	// Using spherical trigonometry, sin(semiwidth) = sin(r) / sin(a), where:
	//   sin^2(r) = r2 * (1 - 0.25 * r2)
	//   sin^2(a) = a2 * (1 - 0.25 * a2)
	// a2 has a relative error up to 5*dblErr plus an absolute error up to
	// 64*dblErr^2 (from unit-length tolerance of src and p).
	r2 := float64(r)
	ca := ChordAngleBetweenPoints(s.src, p)
	a2 := float64(ca)

	if a2 > float64(s1.RightChordAngle) {
		// For a > 90 degrees (and a > r), a geodesic ray from src of length
		// d <= 90 degrees reaches the disc iff
		//   cos(a)*cos(d) + sin(a)*sin(d)*cos(theta) >= cos(r).
		// Since cos(a) < 0 and cos(a) < cos(r), the maximum over d in [0, pi/2]
		// is attained at d = pi/2, giving sin(a)*cos(theta) >= cos(r).
		a2Err := ca.MaxPointError()
		if roundDirection > 0 && a2-a2Err <= r2 {
			return math.Pi, 0
		}
		if roundDirection < 0 && (a2+a2Err <= r2 || r2 >= float64(s1.StraightChordAngle)) {
			return math.Pi, 0
		}

		cosR := 1 - 0.5*r2
		// 0.5*r2 is exact in IEEE 754; 1 - 0.5*r2 has rounding error <= dblErr*|cosR|.
		// Include a 1*dblErr floor so boundary ties (e.g. cosR == 0 at RightChordAngle)
		// round strictly conservatively.
		cosRErr := dblErr * (1 + math.Abs(cosR))
		cosREff := cosR - roundDirection*cosRErr

		// sin(a) is strictly decreasing on (pi/2, pi], so a2Lo gives an upper
		// bound on sin(a) and a2Hi gives a lower bound on sin(a).
		a2Lo := max(float64(s1.RightChordAngle), a2-a2Err)
		a2Hi := min(float64(s1.StraightChordAngle), a2+a2Err)
		sinAHi := math.Sqrt(max(0.0, a2Lo*(1-0.25*a2Lo))) * (1 + 4*dblErr)
		sinALo := math.Sqrt(max(0.0, a2Hi*(1-0.25*a2Hi))) * (1 - 4*dblErr)

		// Near the antipode (sinALo <= 8*dblErr), true a may be pi (sin(a) == 0)
		// and direction(p) has unbounded angular error, so do not rely on center.
		if sinALo <= 8*dblErr {
			if roundDirection > 0 {
				if cosREff <= sinAHi {
					return math.Pi, 0
				}
				return math.Inf(-1), 0
			}
			if cosREff <= -sinAHi {
				return math.Pi, 0
			}
			return math.Inf(-1), 0
		}

		// Pick the conservative sin(a) bound for x = cosREff / sinABound.
		// acos(x) is decreasing in x, so roundDirection > 0 wants smaller x
		// and roundDirection < 0 wants larger x.
		sinABound := sinALo
		if (cosREff >= 0) == (roundDirection > 0) {
			sinABound = sinAHi
		}

		// Fold division rounding error into x BEFORE math.Acos so the singular
		// 1/sqrt(1-x^2) derivative near |x| == 1 is accounted for conservatively.
		x := cosREff / sinABound
		x -= roundDirection * 2 * dblErr * (1 + math.Abs(x))

		// Account for direction(p) error (O(dblErr/sin(a)) near the antipode),
		// direction(dst) error (10*dblErr), acos rounding (2*dblErr), and
		// center +/- semiwidth endpoint rounding (4*dblErr).
		dirPErr := 10 * dblErr / sinALo
		errBound := dirPErr + (10+6)*dblErr

		if x >= 1 {
			if roundDirection > 0 {
				// No ray <= 90 deg enters the disc, but direction(p) is well-defined
				// so still enforce condition (2) (discOnLeft) conservatively.
				return errBound, errBound
			}
			return math.Inf(-1), 0
		}
		if x <= -1 {
			return math.Pi, 0
		}

		sw := math.Acos(x)
		return sw + roundDirection*errBound, errBound
	}

	a2 -= 64 * dblErr * dblErr * roundDirection
	if a2 <= r2 {
		return math.Pi, 0 // The given disc contains src.
	}

	sin2R := r2 * (1 - 0.25*r2)
	sin2A := a2 * (1 - 0.25*a2)
	if sin2A <= 0 || sin2R >= sin2A {
		return math.Pi, 0
	}
	sw := math.Asin(math.Sqrt(sin2R / sin2A))

	// Total conservative error bound across semiwidth, direction(p),
	// direction(dst) in Extend, and (center +/- semiwidth) rounding:
	//   2*10*dblErr (two direction calls) + 4*dblErr (endpoint add/sub) +
	//   17*dblErr*sw (a2, sin2R, sin2A, sqrt/asin relative error).
	const sideErr = (2*10 + 4) * dblErr
	errBound := sideErr + 17*dblErr*sw
	return sw + roundDirection*errBound, sideErr
}
