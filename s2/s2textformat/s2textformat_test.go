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

package s2textformat_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/golang/geo/r3"
	"github.com/golang/geo/s1"
	"github.com/golang/geo/s2"
	"github.com/golang/geo/s2/s2textformat"
)

type errWriter struct {
	failAfter int
	writes    int
}

func (w *errWriter) Write(p []byte) (int, error) {
	if w.writes >= w.failAfter {
		return 0, errors.New("write failed")
	}
	w.writes++
	return len(p), nil
}

func TestParseAndFormatPoint(t *testing.T) {
	pt, err := s2textformat.ParsePoint("30:45")
	if err != nil {
		t.Fatalf("ParsePoint(%q) err = %v, want nil", "30:45", err)
	}
	if got, want := s2textformat.FormatPoint(pt, false), "30:45"; got != want {
		t.Errorf("FormatPoint(%v, false) = %q, want %q", pt, got, want)
	}

	// Roundtrip precision preserves extra digits and round-trips to the exact Point.
	tiny := s2.PointFromCoords(1, 6.02e-23, 0)
	if got, want := s2textformat.FormatPoint(tiny, false), "0:3.44920592668756e-21"; got != want {
		t.Errorf("FormatPoint(%v, false) = %q, want %q", tiny, got, want)
	}
	rt := s2textformat.FormatPoint(tiny, true)
	if want := "0:3.4492059266875556e-21"; rt != want {
		t.Errorf("FormatPoint(%v, true) = %q, want %q", tiny, rt, want)
	}
	parsedRT, err := s2textformat.ParsePoint(rt)
	if err != nil || parsedRT != tiny {
		t.Errorf("ParsePoint(%q) = (%v, %v), want (%v, nil)", rt, parsedRT, err, tiny)
	}

	// Equal points differing only by -0.0 vs +0.0 format identically.
	negZero := math.Copysign(0, -1)
	negZeroCases := []struct {
		name string
		pt   s2.Point
		want string
	}{
		{"x=1,y=-0", s2.Point{Vector: r3.Vector{X: 1, Y: negZero, Z: 0}}, "0:0"},
		{"x=-1,y=-0", s2.Point{Vector: r3.Vector{X: -1, Y: negZero, Z: 0}}, "0:180"},
		{"x=1,y=-0,z=-0", s2.Point{Vector: r3.Vector{X: 1, Y: negZero, Z: negZero}}, "0:0"},
	}
	for _, tc := range negZeroCases {
		if got := s2textformat.FormatPoint(tc.pt, false); got != tc.want {
			t.Errorf("FormatPoint(%s = %v, false) = %q, want %q", tc.name, tc.pt, got, tc.want)
		}
	}
}

func TestParseAndFormatPoints(t *testing.T) {
	pts, err := s2textformat.ParsePoints("0:0, 0:90, 90:0")
	if err != nil {
		t.Fatalf("ParsePoints(%q) err = %v, want nil", "0:0, 0:90, 90:0", err)
	}
	if got, want := len(pts), 3; got != want {
		t.Fatalf("len(ParsePoints(%q)) = %d, want %d", "0:0, 0:90, 90:0", got, want)
	}
	if got, want := s2textformat.FormatPoints(pts, false), "0:0, 0:90, 90:0"; got != want {
		t.Errorf("FormatPoints(%v, false) = %q, want %q", pts, got, want)
	}

	empty, err := s2textformat.ParsePoints("")
	if err != nil || len(empty) != 0 {
		t.Errorf("ParsePoints(%q) = (%v, %v), want (nil, nil)", "", empty, err)
	}
	if _, err := s2textformat.ParsePoints("bad"); err == nil {
		t.Errorf("ParsePoints(%q) err = nil, want non-nil", "bad")
	}
}

func TestParseAndFormatLatLngs(t *testing.T) {
	ll := s2.LatLngFromDegrees(-20, 150)
	if got, want := s2textformat.FormatLatLng(ll, false), "-20:150"; got != want {
		t.Errorf("FormatLatLng(%v, false) = %q, want %q", ll, got, want)
	}
	negZero := math.Copysign(0, -1)
	if got, want := s2textformat.FormatLatLng(s2.LatLngFromDegrees(negZero, negZero), false), "0:0"; got != want {
		t.Errorf("FormatLatLng(-0:-0, false) = %q, want %q", got, want)
	}

	lls, err := s2textformat.ParseLatLngs("-20:150, 10:-120")
	if err != nil {
		t.Fatalf("ParseLatLngs(%q) err = %v, want nil", "-20:150, 10:-120", err)
	}
	if got, want := s2textformat.FormatLatLngs(lls, false), "-20:150, 10:-120"; got != want {
		t.Errorf("FormatLatLngs(%v, false) = %q, want %q", lls, got, want)
	}

	spaced, err := s2textformat.ParseLatLngs(" 10 : 20 ")
	if err != nil || len(spaced) != 1 {
		t.Errorf("ParseLatLngs(%q) = (%v, %v), want 1 LatLng and nil err", " 10 : 20 ", spaced, err)
	}
	for _, empty := range []string{"", "   "} {
		got, err := s2textformat.ParseLatLngs(empty)
		if err != nil || len(got) != 0 {
			t.Errorf("ParseLatLngs(%q) = (%v, %v), want (nil, nil)", empty, got, err)
		}
	}
}

func TestWritePointsErrors(t *testing.T) {
	pt := s2.PointFromCoords(1, 0, 0)
	if err := s2textformat.WritePoint(&errWriter{failAfter: 0}, pt, false); err == nil {
		t.Errorf("WritePoint(errWriter{0}) err = nil, want non-nil")
	}
	if err := s2textformat.WritePoints(&errWriter{failAfter: 1}, []s2.Point{pt, pt}, false); err == nil {
		t.Errorf("WritePoints(errWriter{1}) err = nil, want non-nil")
	}
	if err := s2textformat.WritePoints(&errWriter{failAfter: 2}, []s2.Point{pt, pt}, false); err == nil {
		t.Errorf("WritePoints(errWriter{2}) err = nil, want non-nil")
	}
}

func TestParseRect(t *testing.T) {
	for _, emptyInput := range []string{"", "   "} {
		got, err := s2textformat.ParseRect(emptyInput)
		if err != nil {
			t.Errorf("ParseRect(%q) err = %v, want nil", emptyInput, err)
			continue
		}
		if !got.IsEmpty() {
			t.Errorf("ParseRect(%q) = %v, want EmptyRect", emptyInput, got)
		}
	}

	single, err := s2textformat.ParseRect("10:20")
	if err != nil {
		t.Fatalf("ParseRect(%q) err = %v, want nil", "10:20", err)
	}
	if !single.ContainsLatLng(s2.LatLngFromDegrees(10, 20)) || single.Area() != 0 {
		t.Errorf("ParseRect(%q) = %v, want point rect at 10:20", "10:20", single)
	}

	rect, err := s2textformat.ParseRect("1:2, 3:4")
	if err != nil {
		t.Fatalf("ParseRect(%q) err = %v, want nil", "1:2, 3:4", err)
	}
	if !rect.ContainsLatLng(s2.LatLngFromDegrees(2, 3)) {
		t.Errorf("ParseRect(%q).ContainsLatLng(2:3) = false, want true (rect=%v)", "1:2, 3:4", rect)
	}

	// Antimeridian-crossing rect spans 170..180..-170 (width 20 deg).
	anti, err := s2textformat.ParseRect("-10:170, 10:-170")
	if err != nil {
		t.Fatalf("ParseRect(%q) err = %v, want nil", "-10:170, 10:-170", err)
	}
	if !anti.ContainsLatLng(s2.LatLngFromDegrees(0, 180)) {
		t.Errorf("ParseRect(%q).ContainsLatLng(0:180) = false, want true", "-10:170, 10:-170")
	}
	if anti.ContainsLatLng(s2.LatLngFromDegrees(0, 0)) {
		t.Errorf("ParseRect(%q).ContainsLatLng(0:0) = true, want false", "-10:170, 10:-170")
	}

	if _, err := s2textformat.ParseRect("bad"); err == nil {
		t.Errorf("ParseRect(%q) err = nil, want non-nil", "bad")
	}
}

func TestParseCellUnion(t *testing.T) {
	// Empty input produces an empty CellUnion.
	empty, err := s2textformat.ParseCellUnion()
	if err != nil || len(empty) != 0 {
		t.Errorf("ParseCellUnion() = (%v, %v), want empty slice and nil err", empty, err)
	}

	// Unsorted and sibling cells should be normalized (merged + sorted).
	tokens := []string{"2/02", "2/010", "2/011", "2/012", "2/013"}
	cu, err := s2textformat.ParseCellUnion(tokens...)
	if err != nil {
		t.Fatalf("ParseCellUnion(%v) err = %v, want nil", tokens, err)
	}
	want := s2.CellUnion{s2.CellIDFromString("2/01"), s2.CellIDFromString("2/02")}
	if !slices.Equal(cu, want) {
		t.Errorf("ParseCellUnion(%v) = %v, want %v", tokens, cu, want)
	}
	if _, err := s2textformat.ParseCellUnion("invalid"); err == nil {
		t.Errorf("ParseCellUnion(%q) err = nil, want non-nil", "invalid")
	}
}

func TestParseAndFormatLoop(t *testing.T) {
	if got, want := s2textformat.FormatLoop(nil, false), "empty"; got != want {
		t.Errorf("FormatLoop(nil, false) = %q, want %q", got, want)
	}
	if got, want := s2textformat.FormatLoop(s2textformat.MustLoop("empty"), false), "empty"; got != want {
		t.Errorf("FormatLoop(MustLoop(%q), false) = %q, want %q", "empty", got, want)
	}
	if got, want := s2textformat.FormatLoop(s2textformat.MustLoop(""), false), "empty"; got != want {
		t.Errorf("FormatLoop(MustLoop(%q), false) = %q, want %q", "", got, want)
	}
	if got, want := s2textformat.FormatLoop(s2textformat.MustLoop("full"), false), "full"; got != want {
		t.Errorf("FormatLoop(MustLoop(%q), false) = %q, want %q", "full", got, want)
	}
	loop := s2textformat.MustLoop("0:0, 0:10, 10:0")
	if got, want := s2textformat.FormatLoop(loop, false), "0:0, 0:10, 10:0"; got != want {
		t.Errorf("FormatLoop(%q, false) = %q, want %q", "0:0, 0:10, 10:0", got, want)
	}

	for _, bad := range []string{",", "10:0", "-10:0", "0:0, 0:1", "bad"} {
		if got, err := s2textformat.ParseLoop(bad); err == nil {
			t.Errorf("ParseLoop(%q) = (%v, nil), want non-nil error", bad, got)
		}
	}
}

func TestParseAndFormatPolygon(t *testing.T) {
	poly := s2textformat.MustPolygon("0:0, 0:10, 10:10, 10:0; 2:2, 2:8, 8:8, 8:2", true)
	if got, want := poly.NumLoops(), 2; got != want {
		t.Fatalf("ParsePolygon(2 loops).NumLoops() = %d, want %d", got, want)
	}
	if got, want := s2textformat.FormatPolygon(poly, false), "0:0, 0:10, 10:10, 10:0; 2:2, 2:8, 8:8, 8:2"; got != want {
		t.Errorf("FormatPolygon(2 loops, false) = %q, want %q", got, want)
	}
	if got, want := s2textformat.FormatPolygon(s2textformat.MustPolygon("empty", false), false), "empty"; got != want {
		t.Errorf("FormatPolygon(empty, false) = %q, want %q", got, want)
	}
	if got, want := s2textformat.FormatPolygon(nil, false), "empty"; got != want {
		t.Errorf("FormatPolygon(nil, false) = %q, want %q", got, want)
	}
	if got, want := s2textformat.FormatPolygon(s2textformat.MustPolygon("full", false), false), "full"; got != want {
		t.Errorf("FormatPolygon(full, false) = %q, want %q", got, want)
	}

	// Multi-loop polygon string containing "empty" skips empty loops cleanly.
	polyWithEmpty := s2textformat.MustPolygon("empty; 0:0, 0:10, 10:0", true)
	if err := polyWithEmpty.Validate(); err != nil || polyWithEmpty.NumLoops() != 1 {
		t.Errorf("ParsePolygon(%q, true) = (%d loops, err=%v), want (1, nil)", "empty; 0:0, 0:10, 10:0", polyWithEmpty.NumLoops(), err)
	}

	// Clockwise loop verifies normalize=true reverses orientation while normalize=false preserves it.
	const cwSquare = "0:0, 10:0, 10:10, 0:10"
	interior := s2textformat.MustPoint("5:5")
	polyNorm, err := s2textformat.ParsePolygon(cwSquare, true)
	if err != nil {
		t.Fatalf("ParsePolygon(%q, true) err = %v, want nil", cwSquare, err)
	}
	if got, want := polyNorm.ContainsPoint(interior), true; got != want {
		t.Errorf("ParsePolygon(%q, true).ContainsPoint(5:5) = %v, want %v", cwSquare, got, want)
	}
	if got := polyNorm.Area(); got >= 2*math.Pi {
		t.Errorf("ParsePolygon(%q, true).Area() = %v, want < 2*pi", cwSquare, got)
	}

	polyRaw, err := s2textformat.ParsePolygon(cwSquare, false)
	if err != nil {
		t.Fatalf("ParsePolygon(%q, false) err = %v, want nil", cwSquare, err)
	}
	if got, want := polyRaw.ContainsPoint(interior), false; got != want {
		t.Errorf("ParsePolygon(%q, false).ContainsPoint(5:5) = %v, want %v", cwSquare, got, want)
	}
	if got := polyRaw.Area(); got <= 2*math.Pi {
		t.Errorf("ParsePolygon(%q, false).Area() = %v, want > 2*pi", cwSquare, got)
	}

	if _, err := s2textformat.ParsePolygon("0:0, 0:1", true); err == nil {
		t.Errorf("ParsePolygon(%q, true) err = nil, want non-nil", "0:0, 0:1")
	}
}

func TestParseAndFormatPolyline(t *testing.T) {
	pl := s2textformat.MustPolyline("0:0, 1:1, 2:0")
	if got, want := s2textformat.FormatPolyline(pl, false), "0:0, 1:1, 2:0"; got != want {
		t.Errorf("FormatPolyline(%q, false) = %q, want %q", "0:0, 1:1, 2:0", got, want)
	}
	if got, want := s2textformat.FormatPolyline(nil, false), ""; got != want {
		t.Errorf("FormatPolyline(nil, false) = %q, want %q", got, want)
	}
	if _, err := s2textformat.ParsePolyline("bad"); err == nil {
		t.Errorf("ParsePolyline(%q) err = nil, want non-nil", "bad")
	}
}

func TestParseAndFormatLaxPolyline(t *testing.T) {
	lpl := s2textformat.MustLaxPolyline("0:0, 1:1, 2:0")
	if got, want := s2textformat.FormatLaxPolyline(lpl, false), "0:0, 1:1, 2:0"; got != want {
		t.Errorf("FormatLaxPolyline(%q, false) = %q, want %q", "0:0, 1:1, 2:0", got, want)
	}
	if got, want := s2textformat.FormatLaxPolyline(nil, false), ""; got != want {
		t.Errorf("FormatLaxPolyline(nil, false) = %q, want %q", got, want)
	}
	if got, want := s2textformat.FormatLaxPolyline(s2textformat.MustLaxPolyline("0:0"), false), ""; got != want {
		t.Errorf("FormatLaxPolyline(1-vertex, false) = %q, want %q", got, want)
	}
	if _, err := s2textformat.ParseLaxPolyline("bad"); err == nil {
		t.Errorf("ParseLaxPolyline(%q) err = nil, want non-nil", "bad")
	}
}

func TestParseAndFormatLaxPolygon(t *testing.T) {
	lpoly := s2textformat.MustLaxPolygon("full; 0:0, 0:1, 1:0")
	if got, want := lpoly.NumChains(), 2; got != want {
		t.Errorf("ParseLaxPolygon(%q).NumChains() = %d, want %d", "full; 0:0, 0:1, 1:0", got, want)
	}
	if got, want := s2textformat.FormatLaxPolygon(lpoly, false), "full; 0:0, 0:1, 1:0"; got != want {
		t.Errorf("FormatLaxPolygon(%q, false) = %q, want %q", "full; 0:0, 0:1, 1:0", got, want)
	}
	if got, want := s2textformat.FormatLaxPolygon(nil, false), "empty"; got != want {
		t.Errorf("FormatLaxPolygon(nil, false) = %q, want %q", got, want)
	}
	if got, want := s2textformat.FormatLaxPolygon(s2textformat.MustLaxPolygon("empty"), false), "empty"; got != want {
		t.Errorf("FormatLaxPolygon(empty, false) = %q, want %q", got, want)
	}
	if got, want := s2textformat.FormatLaxPolygon(s2textformat.MustLaxPolygon("empty; full"), false), "full"; got != want {
		t.Errorf("FormatLaxPolygon(%q, false) = %q, want %q", "empty; full", got, want)
	}
	for _, bad := range []string{",", "0:0, , 1:1", "bad"} {
		if got, err := s2textformat.ParseLaxPolygon(bad); err == nil {
			t.Errorf("ParseLaxPolygon(%q) = (%v, nil), want non-nil error", bad, got)
		}
	}
}

func TestParseAndFormatShapeIndexRoundTrip(t *testing.T) {
	cases := []string{
		"# #",
		"0:0 # #",
		"0:0 | 1:0 # #",
		"# 0:0, 0:0 #",
		"# 0:0, 0:0 | 1:0, 2:0 #",
		"# # empty",
		"# # empty | full",
		"# # 0:0, 0:1, 1:0 | empty",
		"# # 0:0",
		"# # 0:0, 0:1, 1:0",
		"# # 0:0, 0:3, 3:0; 1:1, 2:1, 1:2",
		"# # full",
		"5:5 # 6:6, 7:7 # 0:0, 0:1, 1:0",
	}
	for _, want := range cases {
		idx, err := s2textformat.ParseShapeIndex(want)
		if err != nil {
			t.Errorf("ParseShapeIndex(%q) err = %v, want nil", want, err)
			continue
		}
		if got := s2textformat.FormatShapeIndex(idx, false); got != want {
			t.Errorf("FormatShapeIndex(ParseShapeIndex(%q), false) = %q, want %q", want, got, want)
		}
	}
}

func TestFormatShapeIndexSpecialCases(t *testing.T) {
	if got, want := s2textformat.FormatShapeIndex(nil, false), "# #"; got != want {
		t.Errorf("FormatShapeIndex(nil, false) = %q, want %q", got, want)
	}

	// Verify empty dim=0 and dim=1 shapes (including shapes exposing empty chains)
	// do not emit "full" or dangling separators.
	mixed := s2.NewShapeIndex()
	emptyPV := s2.PointVector(nil)
	mixed.Add(&emptyPV)
	mixed.Add(emptyChainDim1Shape{})
	mixed.Add(s2.LaxPolylineFromPoints(nil))
	mixed.Add(s2.LaxPolylineFromPoints(s2textformat.MustPoints("0:0")))
	mixed.Add(s2.LaxPolylineFromPoints(s2textformat.MustPoints("0:0, 1:1")))
	if got, want := s2textformat.FormatShapeIndex(mixed, false), "# 0:0, 1:1 #"; got != want {
		t.Errorf("FormatShapeIndex(mixed empty dim 0/1, false) = %q, want %q", got, want)
	}

	// Verify FormatShapeIndex handles removed shapes (sparse shape IDs).
	sparse := s2.NewShapeIndex()
	removed := s2.LaxPolylineFromPoints(s2textformat.MustPoints("10:10, 11:11"))
	sparse.Add(removed)
	sparse.Add(s2.LaxPolylineFromPoints(s2textformat.MustPoints("0:0, 1:1")))
	sparse.Remove(removed)
	if got, want := s2textformat.FormatShapeIndex(sparse, false), "# 0:0, 1:1 #"; got != want {
		t.Errorf("FormatShapeIndex(sparse, false) = %q, want %q", got, want)
	}

	// Verify FormatShapeIndex terminates immediately when a nil shape was added.
	withNil := s2.NewShapeIndex()
	withNil.Add(nil)
	withNil.Add(s2.LaxPolylineFromPoints(s2textformat.MustPoints("0:0, 1:1")))
	if got, want := s2textformat.FormatShapeIndex(withNil, false), "# 0:0, 1:1 #"; got != want {
		t.Errorf("FormatShapeIndex(withNil, false) = %q, want %q", got, want)
	}

	// Verify FormatShapeIndex formats LaxLoop, PointVector, Polygon, and Polyline shapes cleanly.
	laxLoop3 := s2.NewShapeIndex()
	laxLoop3.Add(s2.LaxLoopFromPoints(s2textformat.MustPoints("0:0, 0:1, 1:0")))
	if got, want := s2textformat.FormatShapeIndex(laxLoop3, false), "# # 0:0, 0:1, 1:0"; got != want {
		t.Errorf("FormatShapeIndex(3-vertex LaxLoop, false) = %q, want %q", got, want)
	}

	laxLoop1 := s2.NewShapeIndex()
	laxLoop1.Add(s2.LaxLoopFromPoints(s2textformat.MustPoints("0:0")))
	if got, want := s2textformat.FormatShapeIndex(laxLoop1, false), "# # 0:0"; got != want {
		t.Errorf("FormatShapeIndex(1-vertex LaxLoop, false) = %q, want %q", got, want)
	}

	multiShapes := s2.NewShapeIndex()
	pv := s2.PointVector(s2textformat.MustPoints("0:0, 1:2, 3:4"))
	multiShapes.Add(&pv)
	multiShapes.Add(s2textformat.MustPolyline("5:5, 6:6, 7:7"))
	// Polygon hole edges are emitted in clockwise (interior-left) order by Shape.Edge.
	multiShapes.Add(s2textformat.MustPolygon("0:0, 0:10, 10:10, 10:0; 2:2, 2:8, 8:8, 8:2", true))
	if got, want := s2textformat.FormatShapeIndex(multiShapes, false), "0:0 | 1:2 | 3:4 # 5:5, 6:6, 7:7 # 0:0, 0:10, 10:10, 10:0; 8:2, 8:8, 2:8, 2:2"; got != want {
		t.Errorf("FormatShapeIndex(PointVector+Polyline+Polygon, false) = %q, want %q", got, want)
	}
}

func TestParseLatLngsErrors(t *testing.T) {
	badInputs := []string{
		",",
		"0:0,,1:1",
		"0:0, , 1:1",
		", 0:0",
		"0:0,",
		"blah",
		"10",
		":20",
		"10:",
		"10:20:30",
		"abc:20",
		"10:xyz",
		"NaN:0",
		"0:Inf",
		"-Inf:0",
		"91:0",
		"-91:0",
		"0:181",
		"0:-181",
	}
	for _, bad := range badInputs {
		if got, err := s2textformat.ParseLatLngs(bad); err == nil {
			t.Errorf("ParseLatLngs(%q) = (%v, nil), want non-nil error", bad, got)
		}
	}
}

func TestParsePointErrors(t *testing.T) {
	for _, bad := range []string{"", "   ", "0:0, 1:1", "bad"} {
		if got, err := s2textformat.ParsePoint(bad); err == nil {
			t.Errorf("ParsePoint(%q) = (%v, nil), want non-nil error", bad, got)
		}
	}
}

func TestParseShapeIndexErrors(t *testing.T) {
	badInputs := []string{
		"0:0 # 1:1",
		"0:0 # 1:1 # 2:2 # 3:3",
		"bad # #",
		"# bad #",
		"# # bad",
		"# # ,",
	}
	for _, bad := range badInputs {
		if got, err := s2textformat.ParseShapeIndex(bad); err == nil {
			t.Errorf("ParseShapeIndex(%q) = (%v, nil), want non-nil error", bad, got)
		}
	}
}

func TestMustHelpers(t *testing.T) {
	if got := s2textformat.MustPoint("0:0"); got.Distance(s2.PointFromCoords(1, 0, 0)) > s1.Angle(1e-15) {
		t.Errorf("MustPoint(%q) = %v, want ~Point(1, 0, 0)", "0:0", got)
	}
	if got, want := len(s2textformat.MustLatLngs("0:0")), 1; got != want {
		t.Errorf("len(MustLatLngs(%q)) = %d, want %d", "0:0", got, want)
	}
	if got := s2textformat.MustRect(""); !got.IsEmpty() {
		t.Errorf("MustRect(%q).IsEmpty() = false, want true (rect=%v)", "", got)
	}
	if got, want := len(s2textformat.MustCellUnion("0/")), 1; got != want {
		t.Errorf("len(MustCellUnion(%q)) = %d, want %d", "0/", got, want)
	}
	if got, want := s2textformat.MustShapeIndex("# #").Len(), 0; got != want {
		t.Errorf("MustShapeIndex(%q).Len() = %d, want %d", "# #", got, want)
	}

	defer func() {
		if recover() == nil {
			t.Errorf("MustPoint(%q) did not panic, want panic", "invalid")
		}
	}()
	_ = s2textformat.MustPoint("invalid")
}

// emptyChainDim1Shape is a 1D test shape that exposes a single empty chain.
type emptyChainDim1Shape struct {
	*s2.LaxPolyline
}

func (emptyChainDim1Shape) NumChains() int     { return 1 }
func (emptyChainDim1Shape) Chain(int) s2.Chain { return s2.Chain{Start: 0, Length: 0} }
func (emptyChainDim1Shape) Dimension() int     { return 1 }
func (emptyChainDim1Shape) NumEdges() int      { return 0 }
func (emptyChainDim1Shape) IsEmpty() bool      { return true }
func (emptyChainDim1Shape) IsFull() bool       { return false }
