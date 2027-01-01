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
	"bytes"
	"math"
	"testing"

	"github.com/golang/geo/r3"
	"github.com/golang/geo/s1"
)

func FuzzDecodeCap(f *testing.F) {
	for _, c := range []Cap{
		EmptyCap(),
		FullCap(),
		CapFromCenterAngle(PointFromCoords(1, 0, 0), s1.Angle(0.5)),
	} {
		var buf bytes.Buffer
		if err := c.Encode(&buf); err != nil {
			f.Fatalf("Cap.Encode(%v) failed: %v", c, err)
		}
		f.Add(buf.Bytes())
	}
	f.Add([]byte{})
	f.Add([]byte{0xff, 0xff, 0xff})

	f.Fuzz(func(t *testing.T, data []byte) {
		var c Cap
		if err := c.Decode(bytes.NewReader(data)); err != nil {
			return
		}
		if !c.IsValid() {
			t.Fatalf("Cap.Decode(%x) returned invalid cap %v with nil error", data, c)
		}
		if area := c.Area(); math.IsNaN(area) || area < 0 {
			t.Fatalf("Cap.Area() for %v = %v, want >= 0", c, area)
		}
		var out bytes.Buffer
		if err := c.Encode(&out); err != nil {
			t.Fatalf("Cap.Encode(%v) failed: %v", c, err)
		}
		var c2 Cap
		if err := c2.Decode(bytes.NewReader(out.Bytes())); err != nil {
			t.Fatalf("Cap.Decode(Encode(%v)) failed: %v", c, err)
		}
		if c2 != c {
			t.Fatalf("Cap roundtrip(%v) = %v, want %v", c, c2, c)
		}
	})
}

func FuzzDecodeRect(f *testing.F) {
	for _, r := range []Rect{
		EmptyRect(),
		FullRect(),
		RectFromLatLng(LatLngFromDegrees(-10, 170)).AddPoint(LatLngFromDegrees(20, -160)),
	} {
		var buf bytes.Buffer
		if err := r.Encode(&buf); err != nil {
			f.Fatalf("Rect.Encode(%v) failed: %v", r, err)
		}
		f.Add(buf.Bytes())
	}
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		var r Rect
		if err := r.Decode(bytes.NewReader(data)); err != nil {
			return
		}
		if !r.IsValid() {
			t.Fatalf("Rect.Decode(%x) returned invalid rect %v with nil error", data, r)
		}
		if area := r.Area(); math.IsNaN(area) || area < 0 {
			t.Fatalf("Rect.Area() for %v = %v, want >= 0", r, area)
		}
		var out bytes.Buffer
		if err := r.Encode(&out); err != nil {
			t.Fatalf("Rect.Encode(%v) failed: %v", r, err)
		}
		var r2 Rect
		if err := r2.Decode(bytes.NewReader(out.Bytes())); err != nil {
			t.Fatalf("Rect.Decode(Encode(%v)) failed: %v", r, err)
		}
		if r2 != r {
			t.Fatalf("Rect roundtrip(%v) = %v, want %v", r, r2, r)
		}
	})
}

func FuzzDecodeLoop(f *testing.F) {
	for _, l := range []*Loop{
		EmptyLoop(),
		FullLoop(),
		RegularLoop(PointFromCoords(1, 0, 0), s1.Angle(0.1), 8),
	} {
		var buf bytes.Buffer
		if err := l.Encode(&buf); err != nil {
			f.Fatalf("Loop.Encode(n=%d) failed: %v", l.NumVertices(), err)
		}
		f.Add(buf.Bytes())
	}
	f.Add([]byte{})
	f.Add([]byte{1, 0, 0, 0, 0})

	f.Fuzz(func(t *testing.T, data []byte) {
		var l Loop
		if err := l.Decode(bytes.NewReader(data)); err != nil {
			return
		}
		if err := l.Validate(); err != nil {
			return
		}
		if area := l.Area(); math.IsNaN(area) || area < 0 || area > 4*math.Pi+1e-9 {
			t.Fatalf("Loop.Area() for n=%d = %v, want in [0, 4*pi]", l.NumVertices(), area)
		}
		var out bytes.Buffer
		if err := l.Encode(&out); err != nil {
			t.Fatalf("Loop.Encode(n=%d) failed: %v", l.NumVertices(), err)
		}
		var l2 Loop
		if err := l2.Decode(bytes.NewReader(out.Bytes())); err != nil {
			t.Fatalf("Loop.Decode(Encode(n=%d)) failed: %v", l.NumVertices(), err)
		}
		if !l2.Equal(&l) || l2.originInside != l.originInside || l2.depth != l.depth || l2.bound != l.bound {
			t.Fatalf("Loop roundtrip(n=%d) = (n=%d, origin=%v, depth=%d, bound=%v), want (n=%d, origin=%v, depth=%d, bound=%v)",
				l.NumVertices(),
				len(l2.vertices), l2.originInside, l2.depth, l2.bound,
				len(l.vertices), l.originInside, l.depth, l.bound)
		}
	})
}

func FuzzPointCompression(f *testing.F) {
	f.Add(uint8(10), uint8(8), uint16(0), 1.0, 0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 1.0)
	f.Add(uint8(30), uint8(12), uint16(0x02a), 1.0, 1e-6, 0.0, 1.0, 2e-6, 1e-6, 1.0, 0.0, 2e-6)
	f.Add(uint8(20), uint8(6), uint16(0x15), 1.0, 0.5, 0.0, -0.5, 1.0, 0.2, 0.0, -0.5, 1.0)
	f.Add(uint8(0), uint8(1), uint16(1), 1.0, 0.0, 0.0, -1.0, 0.0, 0.0, 0.0, 1.0, 0.0)
	f.Add(uint8(15), uint8(0), uint16(0), 1.0, 0.0, 0.0, 0.0, 1.0, 0.0, 0.0, 0.0, 1.0)

	f.Fuzz(func(t *testing.T, lvl, countRaw uint8, unsnapMask uint16, x1, y1, z1, x2, y2, z2, x3, y3, z3 float64) {
		level := int(lvl % (MaxLevel + 1))
		p1, ok1 := fuzzCodecPoint(x1, y1, z1)
		p2, ok2 := fuzzCodecPoint(x2, y2, z2)
		p3, ok3 := fuzzCodecPoint(x3, y3, z3)
		if !ok1 || !ok2 || !ok3 {
			return
		}

		// Generate 0..12 points along a piecewise trajectory p1 -> p2 -> p3 so
		// multi-step counts (n > 4) exercise second-order derivative prediction
		// as well as cross-face transitions and off-center fallbacks.
		n := int(countRaw % 13)
		pts := make([]Point, n)
		for i := range n {
			var base Point
			if n <= 3 {
				base = [3]Point{p1, p2, p3}[i]
			} else {
				u := 2 * float64(i) / float64(n-1)
				var a, b Point
				var frac float64
				if u <= 1 {
					a, b, frac = p1, p2, u
				} else {
					a, b, frac = p2, p3, u-1
				}
				base = Point{a.Mul(1 - frac).Add(b.Mul(frac)).Normalize()}
				if !base.IsUnit() {
					base = a
				}
			}
			if (unsnapMask>>i)&1 == 0 {
				pts[i] = cellIDFromPoint(base).Parent(level).Point()
			} else {
				pts[i] = base
			}
		}

		verts := make([]xyzFaceSiTi, len(pts))
		for i, p := range pts {
			verts[i].xyz = p
			verts[i].face, verts[i].si, verts[i].ti, verts[i].level = xyzToFaceSiTi(p)
		}
		var buf bytes.Buffer
		e := &encoder{w: &buf}
		encodePointsCompressed(e, verts, level)
		if e.err != nil {
			t.Fatalf("encodePointsCompressed(level=%d, n=%d) failed: %v", level, n, e.err)
		}
		d := &decoder{r: bytes.NewReader(buf.Bytes())}
		got := decodePointsCompressed(d, level, len(pts))
		if d.err != nil {
			t.Fatalf("decodePointsCompressed(level=%d, n=%d) failed: %v", level, n, d.err)
		}
		if len(got) != len(pts) {
			t.Fatalf("decodePointsCompressed(level=%d, n=%d) len = %d, want %d", level, n, len(got), len(pts))
		}
		for i := range pts {
			if got[i] != pts[i] {
				t.Fatalf("decodePointsCompressed(level=%d, n=%d)[%d] = %v, want %v", level, n, i, got[i], pts[i])
			}
		}
	})
}

func FuzzDecodePointsCompressed(f *testing.F) {
	// Seed valid multi-point compressed streams.
	for _, seed := range []struct {
		level int
		count int
	}{
		{level: 15, count: 6},
		{level: MaxLevel, count: 1},
	} {
		verts := make([]xyzFaceSiTi, seed.count)
		loop := RegularLoop(PointFromCoords(1, 0, 0), s1.Angle(0.05), max(seed.count, 3))
		for i := range seed.count {
			p := cellIDFromPoint(loop.Vertex(i)).Parent(seed.level).Point()
			if seed.count == 1 {
				p = loop.Vertex(0) // off-center seed
			}
			verts[i].xyz = p
			verts[i].face, verts[i].si, verts[i].ti, verts[i].level = xyzToFaceSiTi(p)
		}
		var buf bytes.Buffer
		e := &encoder{w: &buf}
		encodePointsCompressed(e, verts, seed.level)
		if e.err != nil {
			f.Fatalf("encodePointsCompressed(level=%d, count=%d) failed: %v", seed.level, seed.count, e.err)
		}
		f.Add(int8(seed.level), uint32(seed.count), buf.Bytes())
	}

	// Malformed inputs: empty, truncated varint, invalid numOffCenter,
	// out-of-range off-center index, invalid levels, and huge count.
	f.Add(int8(10), uint32(0), []byte{})
	f.Add(int8(10), uint32(4), []byte{0x80, 0x80})
	f.Add(int8(10), uint32(1), []byte{6, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0x01})
	f.Add(int8(0), uint32(1), []byte{6, 1, 99})
	f.Add(int8(-1), uint32(2), []byte{12, 0, 0})
	f.Add(int8(MaxLevel+1), uint32(2), []byte{12, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Add(int8(64), uint32(1), []byte{6, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Add(int8(10), uint32(maxEncodedVertices), []byte{0x80, 0xc0, 0x9b, 0x8f, 0x01})

	f.Fuzz(func(t *testing.T, levelRaw int8, countRaw uint32, data []byte) {
		if countRaw > maxEncodedVertices || len(data) > 4096 {
			return
		}
		level := int(levelRaw)
		count := int(countRaw)
		d := &decoder{r: bytes.NewReader(data)}
		got := decodePointsCompressed(d, level, count)
		if d.err != nil {
			return
		}
		if len(got) != count {
			t.Fatalf("decodePointsCompressed(level=%d, count=%d) len = %d, want %d", level, count, len(got), count)
		}
		if level >= 0 && level <= MaxLevel {
			for i, p := range got {
				if !p.IsUnit() {
					t.Fatalf("decodePointsCompressed(level=%d, count=%d)[%d] = %v, want unit point", level, count, i, p)
				}
			}
		}
	})
}

func allFiniteCoords(vals ...float64) bool {
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func fuzzCodecPoint(x, y, z float64) (Point, bool) {
	if !allFiniteCoords(x, y, z) {
		return Point{}, false
	}
	v := r3.Vector{X: x, Y: y, Z: z}
	n2 := v.Norm2()
	if !(n2 >= 1e-100 && n2 <= 1e100) {
		return Point{}, false
	}
	p := Point{v.Normalize()}
	if !p.IsUnit() {
		return Point{}, false
	}
	return p, true
}
