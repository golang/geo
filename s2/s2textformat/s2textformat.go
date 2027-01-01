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

// Package s2textformat converts S2 geometry types to and from a human-readable
// text format intended for testing and debugging (modeled on C++ s2textformat).
//
// The text format is not designed to preserve exact bit-level precision by
// default (pass roundtripPrecision=true to formatters when full float64
// precision is needed), and should not be used for compact data storage.
//
// Most functions use comma-separated latitude:longitude pairs in degrees:
//
//	""                                 // no points
//	"-20:150"                          // one point
//	"-20:150, 10:-120, 0.123:-170.652" // three points
//
// Intentional differences from C++ s2textformat:
//   - ParseCellUnion accepts variadic CellID token arguments rather than a
//     single comma-separated string.
//   - FormatLaxPolyline formats a 1-vertex LaxPolyline as "" because Go's
//     s2.LaxPolyline stores only edges (0 edges for < 2 vertices).
//   - FormatLaxPolygon formats empty or nil LaxPolygons as "empty" (matching
//     FormatPolygon and ParseLaxPolygon) rather than "".
//   - FormatShapeIndex emits "empty" for empty 2D shapes and omits empty 0D/1D
//     shapes so empty polygons round-trip cleanly.
package s2textformat

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/golang/geo/r3"
	"github.com/golang/geo/s2"
)

// WriteLatLng formats ll as "lat:lng" in degrees and writes it to w.
// If roundtripPrecision is true, coordinates are formatted with %.17g so
// float64 values round-trip cleanly; otherwise %.15g is used.
// Negative zero values are canonicalized to 0.
func WriteLatLng(w io.Writer, ll s2.LatLng, roundtripPrecision bool) error {
	format := "%.15g:%.15g"
	if roundtripPrecision {
		format = "%.17g:%.17g"
	}
	lat := ll.Lat.Degrees() + 0
	lng := ll.Lng.Degrees() + 0
	_, err := fmt.Fprintf(w, format, lat, lng)
	return err
}

// WritePoint formats p as "lat:lng" in degrees and writes it to w.
// Negative zero coordinates are canonicalized so equal points format
// identically (for example, Point{1, -0.0, 0} formats as "0:0" and
// Point{-1, -0.0, 0} as "0:180").
func WritePoint(w io.Writer, p s2.Point, roundtripPrecision bool) error {
	p = s2.Point{Vector: r3.Vector{X: p.X + 0, Y: p.Y + 0, Z: p.Z + 0}}
	return WriteLatLng(w, s2.LatLngFromPoint(p), roundtripPrecision)
}

// WritePoints formats pts as comma-separated "lat:lng" coordinates and writes
// them to w.
func WritePoints(w io.Writer, pts []s2.Point, roundtripPrecision bool) error {
	for i, pt := range pts {
		if i > 0 {
			if _, err := io.WriteString(w, ", "); err != nil {
				return err
			}
		}
		if err := WritePoint(w, pt, roundtripPrecision); err != nil {
			return err
		}
	}
	return nil
}

// FormatLatLng returns the text format of ll.
func FormatLatLng(ll s2.LatLng, roundtripPrecision bool) string {
	var buf bytes.Buffer
	_ = WriteLatLng(&buf, ll, roundtripPrecision)
	return buf.String()
}

// FormatLatLngs returns the comma-separated text format of lls.
func FormatLatLngs(lls []s2.LatLng, roundtripPrecision bool) string {
	var buf bytes.Buffer
	for i, ll := range lls {
		if i > 0 {
			buf.WriteString(", ")
		}
		_ = WriteLatLng(&buf, ll, roundtripPrecision)
	}
	return buf.String()
}

// FormatPoint returns the text format of p.
func FormatPoint(p s2.Point, roundtripPrecision bool) string {
	var buf bytes.Buffer
	_ = WritePoint(&buf, p, roundtripPrecision)
	return buf.String()
}

// FormatPoints returns the comma-separated text format of pts.
func FormatPoints(pts []s2.Point, roundtripPrecision bool) string {
	var buf bytes.Buffer
	_ = WritePoints(&buf, pts, roundtripPrecision)
	return buf.String()
}

// FormatLoop returns the text format of l ("empty", "full", or comma-separated
// vertices).
func FormatLoop(l *s2.Loop, roundtripPrecision bool) string {
	if l == nil || l.IsEmpty() {
		return "empty"
	}
	if l.IsFull() {
		return "full"
	}
	return FormatPoints(l.Vertices(), roundtripPrecision)
}

// FormatPolyline returns the text format of p.
func FormatPolyline(p *s2.Polyline, roundtripPrecision bool) string {
	if p == nil {
		return ""
	}
	return FormatPoints(*p, roundtripPrecision)
}

// FormatLaxPolyline returns the text format of l.
// Because Go's s2.LaxPolyline only represents edges, a nil, empty, or
// single-vertex LaxPolyline has 0 edges and formats as "".
func FormatLaxPolyline(l *s2.LaxPolyline, roundtripPrecision bool) string {
	if l == nil || l.NumEdges() == 0 {
		return ""
	}
	var buf bytes.Buffer
	_ = WritePoint(&buf, l.Edge(0).V0, roundtripPrecision)
	for i := range l.NumEdges() {
		buf.WriteString(", ")
		_ = WritePoint(&buf, l.Edge(i).V1, roundtripPrecision)
	}
	return buf.String()
}

// FormatPolygon returns the text format of p ("empty", "full", or
// semicolon-separated loops).
func FormatPolygon(p *s2.Polygon, roundtripPrecision bool) string {
	if p == nil || p.IsEmpty() {
		return "empty"
	}
	if p.IsFull() {
		return "full"
	}
	var buf bytes.Buffer
	for i := range p.NumLoops() {
		if i > 0 {
			buf.WriteString("; ")
		}
		buf.WriteString(FormatLoop(p.Loop(i), roundtripPrecision))
	}
	return buf.String()
}

// FormatLaxPolygon returns the text format of p ("empty", "full", or
// semicolon-separated loops). Unlike C++ s2textformat (which formats an empty
// S2LaxPolygonShape as ""), this returns "empty" for nil or empty shapes to
// match FormatPolygon and ParseLaxPolygon.
func FormatLaxPolygon(p *s2.LaxPolygon, roundtripPrecision bool) string {
	if p == nil || p.NumChains() == 0 {
		return "empty"
	}
	var buf bytes.Buffer
	for c := range p.NumChains() {
		if c > 0 {
			buf.WriteString("; ")
		}
		chain := p.Chain(c)
		if chain.Length == 0 {
			buf.WriteString("full")
			continue
		}
		_ = WritePoint(&buf, p.ChainEdge(c, 0).V0, roundtripPrecision)
		for j := range chain.Length - 1 {
			buf.WriteString(", ")
			_ = WritePoint(&buf, p.ChainEdge(c, j).V1, roundtripPrecision)
		}
	}
	return buf.String()
}

// FormatShapeIndex formats the contents of index as:
//
//	point1 | point2 # line1 | line2 # polygon1 | polygon2
//
// Shapes are grouped by dimension (0, 1, 2) and ordered by shape ID within
// each dimension. Empty 2D shapes are formatted as "empty" (diverging from C++
// so empty polygons round-trip through ParseShapeIndex), while empty 0D and 1D
// shapes are omitted.
func FormatShapeIndex(index *s2.ShapeIndex, roundtripPrecision bool) string {
	if index == nil {
		return "# #"
	}
	numIDs := index.NumShapeIDs()
	shapes := make([]s2.Shape, 0, index.Len())
	for id := int32(0); id < numIDs; id++ {
		if shape := index.Shape(id); shape != nil {
			shapes = append(shapes, shape)
		}
	}

	var buf bytes.Buffer
	for dim := 0; dim <= 2; dim++ {
		if dim > 0 {
			buf.WriteByte('#')
		}
		var count int
		for _, shape := range shapes {
			if shape.Dimension() != dim {
				continue
			}
			if shape.NumChains() == 0 {
				if dim != 2 {
					continue
				}
				if count > 0 {
					buf.WriteString(" | ")
				} else {
					buf.WriteByte(' ')
				}
				buf.WriteString("empty")
				count++
				continue
			}
			emitted := false
			for c := range shape.NumChains() {
				chain := shape.Chain(c)
				if dim != 2 && chain.Length == 0 {
					continue
				}
				if !emitted {
					if count > 0 {
						buf.WriteString(" | ")
					} else if dim > 0 {
						buf.WriteByte(' ')
					}
					emitted = true
				} else if dim == 2 {
					buf.WriteString("; ")
				} else {
					buf.WriteString(" | ")
				}
				if chain.Length == 0 {
					buf.WriteString("full")
				} else {
					_ = WritePoint(&buf, shape.Edge(chain.Start).V0, roundtripPrecision)
					limit := chain.Length
					if dim != 1 {
						limit--
					}
					for j := range limit {
						buf.WriteString(", ")
						_ = WritePoint(&buf, shape.Edge(chain.Start+j).V1, roundtripPrecision)
					}
				}
				count++
			}
		}
		if dim == 1 || (dim == 0 && count > 0) {
			buf.WriteByte(' ')
		}
	}
	return buf.String()
}

// ParseLatLngs parses comma-separated "lat:lng" degree pairs into a slice of
// LatLng values. Returns nil, nil for empty or whitespace-only input.
// Empty comma-separated tokens (such as "," or "0:0, , 1:1") return an error.
func ParseLatLngs(s string) ([]s2.LatLng, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}

	var lls []s2.LatLng
	for piece := range strings.SplitSeq(s, ",") {
		piece = strings.TrimSpace(piece)
		if piece == "" {
			return nil, fmt.Errorf("s2textformat: empty lat:lng token in %q", s)
		}
		latStr, lngStr, ok := strings.Cut(piece, ":")
		if !ok || strings.Contains(lngStr, ":") {
			return nil, fmt.Errorf("s2textformat: invalid lat:lng %q", piece)
		}
		lat, err := strconv.ParseFloat(strings.TrimSpace(latStr), 64)
		if err != nil || math.IsNaN(lat) || math.IsInf(lat, 0) {
			return nil, fmt.Errorf("s2textformat: invalid latitude %q in %q", latStr, piece)
		}
		lng, err := strconv.ParseFloat(strings.TrimSpace(lngStr), 64)
		if err != nil || math.IsNaN(lng) || math.IsInf(lng, 0) {
			return nil, fmt.Errorf("s2textformat: invalid longitude %q in %q", lngStr, piece)
		}
		ll := s2.LatLngFromDegrees(lat, lng)
		if !ll.IsValid() {
			return nil, fmt.Errorf("s2textformat: out-of-range lat:lng %q", piece)
		}
		lls = append(lls, ll)
	}
	return lls, nil
}

// ParsePoint parses a single "lat:lng" string into a unit-length Point.
func ParsePoint(s string) (s2.Point, error) {
	lls, err := ParseLatLngs(s)
	if err != nil {
		return s2.Point{}, err
	}
	if len(lls) != 1 {
		return s2.Point{}, fmt.Errorf("s2textformat: expected 1 point in %q, got %d", s, len(lls))
	}
	return s2.PointFromLatLng(lls[0]), nil
}

// ParsePoints parses comma-separated "lat:lng" pairs into unit-length Points.
func ParsePoints(s string) ([]s2.Point, error) {
	lls, err := ParseLatLngs(s)
	if err != nil {
		return nil, err
	}
	if len(lls) == 0 {
		return nil, nil
	}
	pts := make([]s2.Point, len(lls))
	for i, ll := range lls {
		pts[i] = s2.PointFromLatLng(ll)
	}
	return pts, nil
}

// ParseRect parses comma-separated "lat:lng" pairs and returns the minimal
// bounding Rect containing all parsed points. Returns s2.EmptyRect() on empty
// input.
func ParseRect(s string) (s2.Rect, error) {
	lls, err := ParseLatLngs(s)
	if err != nil {
		return s2.EmptyRect(), err
	}
	if len(lls) == 0 {
		return s2.EmptyRect(), nil
	}
	rect := s2.RectFromLatLng(lls[0])
	for _, ll := range lls[1:] {
		rect = rect.AddPoint(ll)
	}
	return rect, nil
}

// ParseCellUnion parses variadic CellID token strings (e.g., "0/", "2/010")
// into a normalized CellUnion. Unlike C++ s2textformat, tokens are passed as
// separate arguments rather than a single comma-separated string.
func ParseCellUnion(tokens ...string) (s2.CellUnion, error) {
	cu := make(s2.CellUnion, 0, len(tokens))
	for _, tok := range tokens {
		id := s2.CellIDFromString(tok)
		if !id.IsValid() {
			return nil, fmt.Errorf("s2textformat: invalid CellID string %q", tok)
		}
		cu = append(cu, id)
	}
	cu.Normalize()
	return cu, nil
}

// ParseLoop parses a Loop from s. The strings "empty" (or "") and "full"
// construct the empty and full loops respectively; any other input must
// contain at least 3 vertices.
func ParseLoop(s string) (*s2.Loop, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || trimmed == "empty" {
		return s2.EmptyLoop(), nil
	}
	if trimmed == "full" {
		return s2.FullLoop(), nil
	}
	pts, err := ParsePoints(trimmed)
	if err != nil {
		return nil, err
	}
	if len(pts) < 3 {
		return nil, fmt.Errorf("s2textformat: loop requires at least 3 vertices, got %d in %q", len(pts), s)
	}
	return s2.LoopFromPoints(pts), nil
}

// ParsePolygon parses semicolon-separated loops into a Polygon. If normalize
// is true, non-full loops are normalized to enclose at most half of the sphere.
func ParsePolygon(s string, normalize bool) (*s2.Polygon, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || trimmed == "empty" {
		return s2.PolygonFromLoops(nil), nil
	}
	var loops []*s2.Loop
	for part := range strings.SplitSeq(trimmed, ";") {
		part = strings.TrimSpace(part)
		if part == "" || part == "empty" {
			continue
		}
		loop, err := ParseLoop(part)
		if err != nil {
			return nil, err
		}
		if normalize && !loop.IsFull() {
			loop.Normalize()
		}
		loops = append(loops, loop)
	}
	return s2.PolygonFromLoops(loops), nil
}

// ParsePolyline parses a Polyline from comma-separated "lat:lng" pairs.
func ParsePolyline(s string) (*s2.Polyline, error) {
	pts, err := ParsePoints(s)
	if err != nil {
		return nil, err
	}
	p := s2.Polyline(pts)
	return &p, nil
}

// ParseLaxPolyline parses a LaxPolyline from comma-separated "lat:lng" pairs.
func ParseLaxPolyline(s string) (*s2.LaxPolyline, error) {
	pts, err := ParsePoints(s)
	if err != nil {
		return nil, err
	}
	return s2.LaxPolylineFromPoints(pts), nil
}

// ParseLaxPolygon parses semicolon-separated loops into a LaxPolygon.
// "full" denotes the full loop; "" or "empty" produces an empty LaxPolygon.
func ParseLaxPolygon(s string) (*s2.LaxPolygon, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || trimmed == "empty" {
		return s2.LaxPolygonFromPoints(nil), nil
	}
	var loops [][]s2.Point
	for part := range strings.SplitSeq(trimmed, ";") {
		part = strings.TrimSpace(part)
		if part == "" || part == "empty" {
			continue
		}
		if part == "full" {
			loops = append(loops, []s2.Point{})
			continue
		}
		pts, err := ParsePoints(part)
		if err != nil {
			return nil, err
		}
		loops = append(loops, pts)
	}
	return s2.LaxPolygonFromPoints(loops), nil
}

// ParseShapeIndex parses a ShapeIndex from the debug format:
//
//	point1 | point2 | ... # line1 | line2 | ... # polygon1 | polygon2 | ...
func ParseShapeIndex(s string) (*s2.ShapeIndex, error) {
	fields := strings.Split(s, "#")
	if len(fields) != 3 {
		return nil, fmt.Errorf("s2textformat: ShapeIndex string must contain exactly 2 '#' separators: %q", s)
	}

	index := s2.NewShapeIndex()

	var points []s2.Point
	for p := range strings.SplitSeq(fields[0], "|") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		pt, err := ParsePoint(p)
		if err != nil {
			return nil, err
		}
		points = append(points, pt)
	}
	if len(points) > 0 {
		pv := s2.PointVector(points)
		index.Add(&pv)
	}

	for p := range strings.SplitSeq(fields[1], "|") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		pl, err := ParseLaxPolyline(p)
		if err != nil {
			return nil, err
		}
		index.Add(pl)
	}

	for p := range strings.SplitSeq(fields[2], "|") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		poly, err := ParseLaxPolygon(p)
		if err != nil {
			return nil, err
		}
		index.Add(poly)
	}

	return index, nil
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// MustLatLngs parses s with ParseLatLngs and panics on error.
func MustLatLngs(s string) []s2.LatLng { return must(ParseLatLngs(s)) }

// MustPoint parses s with ParsePoint and panics on error.
func MustPoint(s string) s2.Point { return must(ParsePoint(s)) }

// MustPoints parses s with ParsePoints and panics on error.
func MustPoints(s string) []s2.Point { return must(ParsePoints(s)) }

// MustRect parses s with ParseRect and panics on error.
func MustRect(s string) s2.Rect { return must(ParseRect(s)) }

// MustCellUnion parses tokens with ParseCellUnion and panics on error.
func MustCellUnion(tokens ...string) s2.CellUnion { return must(ParseCellUnion(tokens...)) }

// MustLoop parses s with ParseLoop and panics on error.
func MustLoop(s string) *s2.Loop { return must(ParseLoop(s)) }

// MustPolygon parses s with ParsePolygon and panics on error.
func MustPolygon(s string, normalize bool) *s2.Polygon { return must(ParsePolygon(s, normalize)) }

// MustPolyline parses s with ParsePolyline and panics on error.
func MustPolyline(s string) *s2.Polyline { return must(ParsePolyline(s)) }

// MustLaxPolyline parses s with ParseLaxPolyline and panics on error.
func MustLaxPolyline(s string) *s2.LaxPolyline { return must(ParseLaxPolyline(s)) }

// MustLaxPolygon parses s with ParseLaxPolygon and panics on error.
func MustLaxPolygon(s string) *s2.LaxPolygon { return must(ParseLaxPolygon(s)) }

// MustShapeIndex parses s with ParseShapeIndex and panics on error.
func MustShapeIndex(s string) *s2.ShapeIndex { return must(ParseShapeIndex(s)) }
