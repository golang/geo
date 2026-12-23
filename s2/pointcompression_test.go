// Copyright 2017 Google Inc. All rights reserved.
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
	"errors"
	"io"
	"math"
	"reflect"
	"runtime"
	"slices"
	"testing"
)

func TestFacesIterator(t *testing.T) {
	iter := facesIterator{faces: []faceRun{{1, 1}, {2, 2}, {0, 1}}}
	var got []int
	for iter.next() {
		got = append(got, iter.curFace)
	}
	want := []int{1, 2, 2, 0}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("facesIterator produced sequence %v, want %v", got, want)
	}
}

func TestDecodePointsCompressedIdxOverflow(t *testing.T) {
	var buf bytes.Buffer
	e := &encoder{w: &buf}
	encodeFaceRun(e, faceRun{face: 0, count: 1})
	// numOffCenter: 1
	e.writeUvarint(1)
	// idx: large value
	e.writeUvarint(1 << 63)

	if e.err != nil {
		t.Fatal(e.err)
	}

	d := &decoder{r: asByteReader(&buf)}
	decodePointsCompressed(d, 0, 1)
	if d.err == nil {
		t.Fatalf("decodePointsCompressed(overflow idx) got nil error, want non-nil")
	}
}

func TestDecodePointsCompressedNumOffCenterOverflow(t *testing.T) {
	var buf bytes.Buffer
	e := &encoder{w: &buf}
	encodeFaceRun(e, faceRun{face: 0, count: 1})
	// numOffCenter: large value
	e.writeUvarint(1 << 63)

	if e.err != nil {
		t.Fatal(e.err)
	}

	d := &decoder{r: asByteReader(&buf)}
	decodePointsCompressed(d, 0, 1)
	if d.err == nil {
		t.Fatalf("decodePointsCompressed(overflow numOffCenter) got nil error, want non-nil")
	}
}

func makeSnappedPoints(nvertices int, level int) []Point {
	const radiusKM = 0.1
	center := PointFromCoords(1, 1, 1)
	pts := regularPoints(center, kmToAngle(radiusKM), nvertices)
	for i, pt := range pts {
		id := CellFromPoint(pt).ID()
		if level < id.Level() {
			pts[i] = id.Parent(level).Point()
		}
	}
	return pts
}

func TestPointsCompression(t *testing.T) {
	loop100Mixed15 := makeSnappedPoints(100, MaxLevel)
	for i := range 15 {
		loop100Mixed15[3*i] = CellFromPoint(loop100Mixed15[3*i]).ID().Parent(4).Point()
	}

	tests := []struct {
		label string
		pts   []Point
		level int
	}{
		{"loop4", makeSnappedPoints(4, MaxLevel), MaxLevel},
		{"loop4unsnapped", makeSnappedPoints(4, 4), MaxLevel},
		// Radius is 100m, so points are about 141 meters apart.
		// Snapping to level 14 will move them by < 47m.
		{"loop4Level14", makeSnappedPoints(4, 14), 14},
		{"loop100", makeSnappedPoints(100, MaxLevel), MaxLevel},
		{"loop100Unsnapped", makeSnappedPoints(100, 100), MaxLevel},
		{"loop100Mixed15", loop100Mixed15, MaxLevel},
		{"loopAboveInitialCap", makeSnappedPoints(maxInitialDecodeCap+50, MaxLevel), MaxLevel},
	}

NextTest:
	for _, tt := range tests {
		sitis := (&Loop{vertices: tt.pts}).xyzFaceSiTiVertices()
		var buf bytes.Buffer
		e := &encoder{w: &buf}
		encodePointsCompressed(e, sitis, tt.level)
		if e.err != nil {
			t.Errorf("encodePointsCompressed (%s): %v", tt.label, e.err)
			continue
		}

		d := &decoder{r: &buf}
		got := decodePointsCompressed(d, tt.level, len(tt.pts))
		if d.err != nil {
			t.Errorf("decodePointsCompressed (%s): %v", tt.label, d.err)
			continue
		}
		if len(got) != len(tt.pts) {
			t.Errorf("decodePointsCompressed (%s): got %d points, want %d", tt.label, len(got), len(tt.pts))
			continue
		}

		for i, want := range tt.pts {
			if !got[i].ApproxEqual(want) {
				t.Errorf("decodePointsCompressed(encodePointsCompressed) for %s at %d: got %v want %v", tt.label, i, got[i], want)
				continue NextTest
			}
		}
	}
}

func TestZigzag(t *testing.T) {
	tab := []struct {
		signed   int32
		unsigned uint32
	}{
		{0, 0}, {-1, 1}, {1, 2}, {-2, 3}, {2147483647, 4294967294}, {-2147483648, 4294967295},
	}
	for _, tt := range tab {
		if s := zigzagDecode(tt.unsigned); s != tt.signed {
			t.Errorf("zigzagDecode(%d) = %d, want %d", tt.unsigned, s, tt.signed)
		}
		if u := zigzagEncode(tt.signed); u != tt.unsigned {
			t.Errorf("zigzagEncode(%d) = %d, want %d", tt.signed, u, tt.unsigned)
		}
	}
}

func TestDecodeTruncatedMaxVerticesBoundedAlloc(t *testing.T) {
	encodeBytes := func(write func(e *encoder)) []byte {
		var buf bytes.Buffer
		e := &encoder{w: &buf}
		write(e)
		if e.err != nil {
			t.Fatal(e.err)
		}
		return buf.Bytes()
	}

	tests := []struct {
		name    string
		payload []byte
		decode  func([]byte) error
	}{
		{
			name: "polyline lossless",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingVersion)
				e.writeUint32(maxEncodedVertices)
			}),
			decode: func(b []byte) error {
				var p Polyline
				return p.Decode(bytes.NewReader(b))
			},
		},
		{
			name: "polyline compressed no faces",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingPolylineCompressedVersion)
				e.writeUint8(MaxLevel)
				e.writeUvarint(maxEncodedVertices)
			}),
			decode: func(b []byte) error {
				var p Polyline
				return p.Decode(bytes.NewReader(b))
			},
		},
		{
			name: "polyline compressed level 0 with face run",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingPolylineCompressedVersion)
				e.writeUint8(0)
				e.writeUvarint(maxEncodedVertices)
				encodeFaceRun(e, faceRun{face: 0, count: maxEncodedVertices})
			}),
			decode: func(b []byte) error {
				var p Polyline
				return p.Decode(bytes.NewReader(b))
			},
		},
		{
			name: "polyline compressed max level with face run",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingPolylineCompressedVersion)
				e.writeUint8(MaxLevel)
				e.writeUvarint(maxEncodedVertices)
				encodeFaceRun(e, faceRun{face: 0, count: maxEncodedVertices})
			}),
			decode: func(b []byte) error {
				var p Polyline
				return p.Decode(bytes.NewReader(b))
			},
		},
		{
			name: "loop lossless",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingVersion)
				e.writeUint32(maxEncodedVertices)
			}),
			decode: func(b []byte) error {
				var l Loop
				return l.Decode(bytes.NewReader(b))
			},
		},
		{
			name: "polygon lossless",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingVersion)
				e.writeUint8(0) // owns_loops_
				e.writeBool(false)
				e.writeUint32(1) // nloops
				e.writeInt8(encodingVersion)
				e.writeUint32(maxEncodedVertices)
			}),
			decode: func(b []byte) error {
				var p Polygon
				return p.Decode(bytes.NewReader(b))
			},
		},
		{
			name: "polygon compressed no faces",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingPolygonCompressedVersion)
				e.writeUint8(MaxLevel)
				e.writeUvarint(1) // nloops
				e.writeUvarint(maxEncodedVertices)
			}),
			decode: func(b []byte) error {
				var p Polygon
				return p.Decode(bytes.NewReader(b))
			},
		},
		{
			name: "polygon compressed level 0 with face run",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingPolygonCompressedVersion)
				e.writeUint8(0)
				e.writeUvarint(1) // nloops
				e.writeUvarint(maxEncodedVertices)
				encodeFaceRun(e, faceRun{face: 0, count: maxEncodedVertices})
			}),
			decode: func(b []byte) error {
				var p Polygon
				return p.Decode(bytes.NewReader(b))
			},
		},
		{
			name: "polygon compressed max level with face run",
			payload: encodeBytes(func(e *encoder) {
				e.writeInt8(encodingPolygonCompressedVersion)
				e.writeUint8(MaxLevel)
				e.writeUvarint(1) // nloops
				e.writeUvarint(maxEncodedVertices)
				encodeFaceRun(e, faceRun{face: 0, count: maxEncodedVertices})
			}),
			decode: func(b []byte) error {
				var p Polygon
				return p.Decode(bytes.NewReader(b))
			},
		},
	}

	const maxAllowedAlloc = 1 << 20 // 1 MiB (unpatched allocates ~1.2 GiB)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			err := tt.decode(tt.payload)
			runtime.ReadMemStats(&after)
			if err == nil {
				t.Fatalf("Decode(%x) got nil error, want non-nil", tt.payload)
			}
			if alloc := after.TotalAlloc - before.TotalAlloc; alloc > maxAllowedAlloc {
				t.Errorf("Decode(%x) allocated %d bytes, want <= %d", tt.payload, alloc, maxAllowedAlloc)
			}
		})
	}
}

func TestDecodeLosslessAboveInitialCap(t *testing.T) {
	pts := regularPoints(PointFromCoords(1, 0, 0), kmToAngle(1), maxInitialDecodeCap+50)

	loop := LoopFromPoints(pts)
	var loopBuf bytes.Buffer
	if err := loop.Encode(&loopBuf); err != nil {
		t.Fatalf("Loop.Encode: %v", err)
	}
	var gotLoop Loop
	if err := gotLoop.Decode(&loopBuf); err != nil {
		t.Fatalf("Loop.Decode: %v", err)
	}
	if !reflect.DeepEqual(gotLoop.Vertices(), loop.Vertices()) {
		t.Errorf("Loop round-trip vertices mismatch: got %d, want %d", gotLoop.NumVertices(), loop.NumVertices())
	}

	pl := Polyline(pts)
	var plBuf bytes.Buffer
	if err := pl.Encode(&plBuf); err != nil {
		t.Fatalf("Polyline.Encode: %v", err)
	}
	var gotPL Polyline
	if err := gotPL.Decode(&plBuf); err != nil {
		t.Fatalf("Polyline.Decode: %v", err)
	}
	if !reflect.DeepEqual(gotPL, pl) {
		t.Errorf("Polyline round-trip mismatch: got %d vertices, want %d", len(gotPL), len(pl))
	}
}

func TestDecodePointsLosslessRejectsNonUnit(t *testing.T) {
	for _, tc := range nonUnitPointTests {
		t.Run(tc.name, func(t *testing.T) {
			for idx := range 3 {
				pts := []Point{
					PointFromCoords(1, 0, 0),
					PointFromCoords(0, 1, 0),
					PointFromCoords(0, 0, 1),
				}
				pts[idx] = tc.point
				var buf bytes.Buffer
				e := &encoder{w: &buf}
				for _, p := range pts {
					e.writeFloat64(p.X)
					e.writeFloat64(p.Y)
					e.writeFloat64(p.Z)
				}
				if e.err != nil {
					t.Fatalf("idx=%d: encoding test fixture failed: %v", idx, e.err)
				}

				d := &decoder{r: bytes.NewReader(buf.Bytes())}
				decodePointsLossless(d, len(pts))
				if d.err == nil || errors.Is(d.err, io.EOF) || errors.Is(d.err, io.ErrUnexpectedEOF) {
					t.Errorf("decodePointsLossless(idx=%d) = %v, want non-EOF validation error", idx, d.err)
				}
			}
		})
	}
}

func TestDecodePointsCompressedRejectsNonUnitOffCenter(t *testing.T) {
	const numPoints = 3
	for _, tc := range nonUnitPointTests {
		t.Run(tc.name, func(t *testing.T) {
			for idx := range numPoints {
				var buf bytes.Buffer
				e := &encoder{w: &buf}
				encodeFaceRun(e, faceRun{face: 0, count: numPoints})
				// At level 0 the first point uses 0 bytes; write delta varints for the other two.
				e.writeUvarint(0)
				e.writeUvarint(0)
				e.writeUvarint(1) // numOffCenter
				e.writeUvarint(uint64(idx))
				e.writeFloat64(tc.point.X)
				e.writeFloat64(tc.point.Y)
				e.writeFloat64(tc.point.Z)
				if e.err != nil {
					t.Fatalf("idx=%d: encoding test fixture failed: %v", idx, e.err)
				}

				d := &decoder{r: bytes.NewReader(buf.Bytes())}
				decodePointsCompressed(d, 0, numPoints)
				if d.err == nil || errors.Is(d.err, io.EOF) || errors.Is(d.err, io.ErrUnexpectedEOF) {
					t.Errorf("decodePointsCompressed(idx=%d) = %v, want non-EOF validation error", idx, d.err)
				}
			}
		})
	}
}

func TestDecodeFacesRejectsInvalidRunCounts(t *testing.T) {
	tests := []struct {
		name        string
		numVertices int
		codedRuns   []uint64
	}{
		{name: "zero_count_face_0", numVertices: 2, codedRuns: []uint64{0}},
		{name: "zero_count_max_face", numVertices: 2, codedRuns: []uint64{NumFaces - 1}},
		{name: "exceeds_remaining_single", numVertices: 2, codedRuns: []uint64{NumFaces*3 + 0}},
		{name: "exceeds_remaining_cumulative", numVertices: 3, codedRuns: []uint64{NumFaces*2 + 0, NumFaces*2 + 1}},
		{name: "cumulative_int32_overflow", numVertices: 2, codedRuns: []uint64{NumFaces*1 + 0, NumFaces*math.MaxInt32 + 1}},
		{name: "max_int32_count", numVertices: 2, codedRuns: []uint64{NumFaces*math.MaxInt32 + 0}},
		{name: "uint32_wrap_count", numVertices: 2, codedRuns: []uint64{NumFaces*((1<<32)+2) + 0}},
		{name: "max_uint64_coded", numVertices: 2, codedRuns: []uint64{math.MaxUint64}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			e := &encoder{w: &buf}
			for _, coded := range tc.codedRuns {
				e.writeUvarint(coded)
			}
			if e.err != nil {
				t.Fatalf("encoding test fixture failed: %v", e.err)
			}

			d := &decoder{r: bytes.NewReader(buf.Bytes())}
			frs := decodeFaces(tc.numVertices, d)
			if d.err == nil || errors.Is(d.err, io.EOF) || errors.Is(d.err, io.ErrUnexpectedEOF) {
				t.Errorf("decodeFaces(%d) = %v, err = %v; want non-EOF validation error", tc.numVertices, frs, d.err)
			}
			if frs != nil {
				t.Errorf("decodeFaces(%d) = %v, want nil on error", tc.numVertices, frs)
			}
		})
	}
}

func TestDecodeFacesTruncatedReturnsEOF(t *testing.T) {
	tests := []struct {
		name        string
		numVertices int
		codedRuns   []uint64
	}{
		{name: "empty_input", numVertices: 1},
		{name: "missing_second_run", numVertices: 2, codedRuns: []uint64{NumFaces*1 + 0}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			e := &encoder{w: &buf}
			for _, coded := range tc.codedRuns {
				e.writeUvarint(coded)
			}
			if e.err != nil {
				t.Fatalf("encoding test fixture failed: %v", e.err)
			}

			d := &decoder{r: bytes.NewReader(buf.Bytes())}
			frs := decodeFaces(tc.numVertices, d)
			if !errors.Is(d.err, io.EOF) {
				t.Errorf("decodeFaces(%d) error = %v, want io.EOF", tc.numVertices, d.err)
			}
			if frs != nil {
				t.Errorf("decodeFaces(%d) = %v, want nil on error", tc.numVertices, frs)
			}
		})
	}
}

func TestDecodeFacesAcceptsExactRunCounts(t *testing.T) {
	want := []faceRun{{face: 0, count: 2}, {face: 3, count: 1}}
	var buf bytes.Buffer
	e := &encoder{w: &buf}
	encodeFaces(e, want)
	if e.err != nil {
		t.Fatalf("encodeFaces(%v) error = %v, want nil", want, e.err)
	}

	d := &decoder{r: bytes.NewReader(buf.Bytes())}
	got := decodeFaces(3, d)
	if d.err != nil {
		t.Fatalf("decodeFaces(3) error = %v, want nil", d.err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("decodeFaces(3) = %v, want %v", got, want)
	}
}
