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
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
	"testing/iotest"
)

type plainWriter struct {
	w io.Writer
}

func (p plainWriter) Write(b []byte) (int, error) {
	return p.w.Write(b)
}

type failOnceWriter struct {
	fail bool
	err  error
	n    int
}

func (f *failOnceWriter) Write(b []byte) (int, error) {
	if f.fail {
		f.fail = false
		return 0, f.err
	}
	f.n += len(b)
	return len(b), nil
}

type failOnceByteWriter struct {
	fail        bool
	err         error
	writeCalls  int
	writeBytesN int
}

func (f *failOnceByteWriter) Write(b []byte) (int, error) {
	f.writeCalls++
	return len(b), nil
}

func (f *failOnceByteWriter) WriteByte(byte) error {
	if f.fail {
		f.fail = false
		return f.err
	}
	f.writeBytesN++
	return nil
}

// oneByteCodecReader adapts iotest.OneByteReader to byteReader so multi-byte
// io.ReadFull calls receive one byte per Read call without bufio buffering.
type oneByteCodecReader struct {
	r io.Reader
}

func (o *oneByteCodecReader) Read(p []byte) (int, error) {
	return o.r.Read(p)
}

func (o *oneByteCodecReader) ReadByte() (byte, error) {
	var b [1]byte
	for {
		n, err := o.r.Read(b[:])
		if n == 1 {
			return b[0], nil
		}
		if err != nil {
			return 0, err
		}
	}
}

func TestEncoderDecoderPrimitivesBitExact(t *testing.T) {
	bools := []bool{true, false}
	int8s := []int8{0, -42, math.MinInt8, math.MaxInt8}
	int16s := []int16{0, -12345, math.MinInt16, math.MaxInt16}
	int32s := []int32{0, -123456789, math.MinInt32, math.MaxInt32}
	int64s := []int64{0, -987654321012345, math.MinInt64, math.MaxInt64}
	uint8s := []uint8{0, 250, math.MaxUint8}
	uint32s := []uint32{0, 0xdeadbeef, math.MaxUint32}
	uint64s := []uint64{0, 0x0123456789abcdef, math.MaxUint64}
	float32s := []float32{
		0,
		float32(math.Copysign(0, -1)),
		3.25,
		math.SmallestNonzeroFloat32,
		float32(math.Inf(1)),
		float32(math.Inf(-1)),
		math.Float32frombits(0x7fc00001),
	}
	float64s := []float64{
		0,
		math.Copysign(0, -1),
		math.Pi,
		math.SmallestNonzeroFloat64,
		math.Inf(1),
		math.Inf(-1),
		math.Float64frombits(0x7ff8000000000001),
	}
	uvarints := []uint64{0, 127, 128, 300, math.MaxUint64}

	var gotBuf, wantBuf bytes.Buffer
	e := &encoder{w: &gotBuf}
	for _, v := range bools {
		e.writeBool(v)
	}
	for _, v := range int8s {
		e.writeInt8(v)
	}
	for _, v := range int16s {
		e.writeInt16(v)
	}
	for _, v := range int32s {
		e.writeInt32(v)
	}
	for _, v := range int64s {
		e.writeInt64(v)
	}
	for _, v := range uint8s {
		e.writeUint8(v)
	}
	for _, v := range uint32s {
		e.writeUint32(v)
	}
	for _, v := range uint64s {
		e.writeUint64(v)
	}
	for _, v := range float32s {
		e.writeFloat32(v)
	}
	for _, v := range float64s {
		e.writeFloat64(v)
	}
	for _, v := range uvarints {
		e.writeUvarint(v)
	}
	if e.err != nil {
		t.Fatalf("encoder err = %v, want nil", e.err)
	}

	// Build wire-format reference with encoding/binary to prove bit-exactness.
	writeRef := func(v any) {
		if err := binary.Write(&wantBuf, binary.LittleEndian, v); err != nil {
			t.Fatalf("binary.Write(%T) = %v, want nil", v, err)
		}
	}
	for _, v := range bools {
		var b int8
		if v {
			b = 1
		}
		writeRef(b)
	}
	for _, v := range int8s {
		writeRef(v)
	}
	for _, v := range int16s {
		writeRef(v)
	}
	for _, v := range int32s {
		writeRef(v)
	}
	for _, v := range int64s {
		writeRef(v)
	}
	for _, v := range uint8s {
		writeRef(v)
	}
	for _, v := range uint32s {
		writeRef(v)
	}
	for _, v := range uint64s {
		writeRef(v)
	}
	for _, v := range float32s {
		writeRef(v)
	}
	for _, v := range float64s {
		writeRef(v)
	}
	var uv [binary.MaxVarintLen64]byte
	for _, v := range uvarints {
		n := binary.PutUvarint(uv[:], v)
		wantBuf.Write(uv[:n])
	}

	if !bytes.Equal(gotBuf.Bytes(), wantBuf.Bytes()) {
		t.Fatalf("wire bytes differ:\ngot  %x\nwant %x", gotBuf.Bytes(), wantBuf.Bytes())
	}

	// Decode back every supported decoder primitive (including extrema and uvarint
	// boundaries), via both bytes.Reader and a 1-byte chunked reader.
	var decBuf bytes.Buffer
	e2 := &encoder{w: &decBuf}
	for _, v := range bools {
		e2.writeBool(v)
	}
	for _, v := range int8s {
		e2.writeInt8(v)
	}
	for _, v := range uint8s {
		e2.writeUint8(v)
	}
	for _, v := range uint32s {
		e2.writeUint32(v)
	}
	for _, v := range uint64s {
		e2.writeUint64(v)
	}
	for _, v := range float64s {
		e2.writeFloat64(v)
	}
	for _, v := range uvarints {
		e2.writeUvarint(v)
	}
	if e2.err != nil {
		t.Fatalf("encoder2 err = %v, want nil", e2.err)
	}

	readers := []struct {
		name string
		newR func() byteReader
	}{
		{
			name: "BytesReader",
			newR: func() byteReader { return bytes.NewReader(decBuf.Bytes()) },
		},
		{
			name: "OneByteReader",
			newR: func() byteReader {
				return &oneByteCodecReader{r: iotest.OneByteReader(bytes.NewReader(decBuf.Bytes()))}
			},
		},
	}

	for _, rc := range readers {
		t.Run(rc.name, func(t *testing.T) {
			d := &decoder{r: rc.newR()}
			for i, want := range bools {
				if got := d.readBool(); got != want {
					t.Errorf("readBool()[%d] = %v, want %v", i, got, want)
				}
			}
			for i, want := range int8s {
				if got := d.readInt8(); got != want {
					t.Errorf("readInt8()[%d] = %d, want %d", i, got, want)
				}
			}
			for i, want := range uint8s {
				if got := d.readUint8(); got != want {
					t.Errorf("readUint8()[%d] = %d, want %d", i, got, want)
				}
			}
			for i, want := range uint32s {
				if got := d.readUint32(); got != want {
					t.Errorf("readUint32()[%d] = %#x, want %#x", i, got, want)
				}
			}
			for i, want := range uint64s {
				if got := d.readUint64(); got != want {
					t.Errorf("readUint64()[%d] = %#x, want %#x", i, got, want)
				}
			}
			for i, want := range float64s {
				got := d.readFloat64()
				if math.Float64bits(got) != math.Float64bits(want) {
					t.Errorf("readFloat64()[%d] bits = %#016x (%v), want %#016x (%v)",
						i, math.Float64bits(got), got, math.Float64bits(want), want)
				}
			}
			for i, want := range uvarints {
				if got := d.readUvarint(); got != want {
					t.Errorf("readUvarint()[%d] = %d, want %d", i, got, want)
				}
			}
			if d.err != nil {
				t.Errorf("decoder err = %v, want nil", d.err)
			}
		})
	}
}

func TestEncoderWriteByteFallbackAndStickyError(t *testing.T) {
	// Exercise writeByte when underlying io.Writer does NOT implement io.ByteWriter.
	var buf bytes.Buffer
	e := &encoder{w: plainWriter{w: &buf}}
	e.writeBool(true)
	e.writeInt8(-1)
	e.writeUint8(0x7f)
	if e.err != nil {
		t.Fatalf("plainWriter encoder err = %v, want nil", e.err)
	}
	if want := []byte{1, 0xff, 0x7f}; !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("plainWriter bytes = %x, want %x", buf.Bytes(), want)
	}

	// Verify e.err stays sticky on a plain io.Writer that succeeds on subsequent calls.
	sentinel := errors.New("boom")
	fw := &failOnceWriter{fail: true, err: sentinel}
	e2 := &encoder{w: fw}
	e2.writeByte(1)
	if !errors.Is(e2.err, sentinel) {
		t.Fatalf("first writeByte err = %v, want %v", e2.err, sentinel)
	}
	e2.writeByte(2)
	e2.writeUint32(42)
	if !errors.Is(e2.err, sentinel) {
		t.Errorf("sticky err = %v, want %v", e2.err, sentinel)
	}
	if fw.n != 0 {
		t.Errorf("bytes written after error = %d, want 0", fw.n)
	}

	// Verify e.err captures errors from io.ByteWriter.WriteByte and stays sticky.
	bw := &failOnceByteWriter{fail: true, err: sentinel}
	e3 := &encoder{w: bw}
	e3.writeByte(0xab)
	if !errors.Is(e3.err, sentinel) {
		t.Fatalf("ByteWriter writeByte(0xab) err = %v, want %v", e3.err, sentinel)
	}
	e3.writeByte(0xcd)
	e3.writeUint32(99)
	if !errors.Is(e3.err, sentinel) {
		t.Errorf("ByteWriter sticky err = %v, want %v", e3.err, sentinel)
	}
	if bw.writeBytesN != 0 || bw.writeCalls != 0 {
		t.Errorf("ByteWriter calls after error = (WriteByte=%d, Write=%d), want (0, 0)", bw.writeBytesN, bw.writeCalls)
	}
}

func TestDecoderReadBoolNonCanonical(t *testing.T) {
	// Non-0/1 bytes in readBool preserve baseline b == 1 semantics with nil err.
	inputs := []struct {
		b    byte
		want bool
	}{
		{b: 0x02, want: false},
		{b: 0xff, want: false},
		{b: 0x01, want: true},
		{b: 0x00, want: false},
	}
	raw := make([]byte, len(inputs))
	for i, tc := range inputs {
		raw[i] = tc.b
	}
	d := &decoder{r: bytes.NewReader(raw)}
	for _, tc := range inputs {
		if got := d.readBool(); got != tc.want {
			t.Errorf("readBool(byte %#x) = %v, want %v", tc.b, got, tc.want)
		}
	}
	if d.err != nil {
		t.Errorf("readBool err = %v, want nil", d.err)
	}
}

func TestDecoderReadFloat64Errors(t *testing.T) {
	var validFloat bytes.Buffer
	ef := &encoder{w: &validFloat}
	ef.writeFloat64(math.Pi)
	if ef.err != nil {
		t.Fatalf("writeFloat64 err = %v, want nil", ef.err)
	}

	tests := []struct {
		name    string
		tail    []byte
		wantErr error
	}{
		{name: "EOFAfterValidRead", tail: nil, wantErr: io.EOF},
		{name: "Truncated", tail: []byte{1, 2, 3}, wantErr: io.ErrUnexpectedEOF},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := append(bytes.Clone(validFloat.Bytes()), tc.tail...)
			d := &decoder{r: bytes.NewReader(raw)}
			if got := d.readFloat64(); got != math.Pi || d.err != nil {
				t.Fatalf("first readFloat64() = (%v, %v), want (%v, nil)", got, d.err, math.Pi)
			}
			if got := d.readFloat64(); got != 0 || !errors.Is(d.err, tc.wantErr) {
				t.Errorf("readFloat64(tail=%x) = (%v, %v), want (0, %v)", tc.tail, got, d.err, tc.wantErr)
			}
			if got := d.readUint64(); got != 0 || !errors.Is(d.err, tc.wantErr) {
				t.Errorf("sticky readUint64() after %v = (%v, %v), want (0, %v)", tc.wantErr, got, d.err, tc.wantErr)
			}
		})
	}
}

func TestDecoderReadUintErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   []byte
		read    func(*decoder) uint64
		wantErr error
	}{
		{
			name:    "Uint32EOF",
			input:   nil,
			read:    func(d *decoder) uint64 { return uint64(d.readUint32()) },
			wantErr: io.EOF,
		},
		{
			name:    "Uint32Truncated",
			input:   []byte{1, 2},
			read:    func(d *decoder) uint64 { return uint64(d.readUint32()) },
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "Uint64EOF",
			input:   nil,
			read:    func(d *decoder) uint64 { return d.readUint64() },
			wantErr: io.EOF,
		},
		{
			name:    "Uint64Truncated",
			input:   []byte{1, 2, 3, 4, 5},
			read:    func(d *decoder) uint64 { return d.readUint64() },
			wantErr: io.ErrUnexpectedEOF,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := &decoder{r: bytes.NewReader(tc.input)}
			if got := tc.read(d); got != 0 || !errors.Is(d.err, tc.wantErr) {
				t.Errorf("%s(%x) = (%v, %v), want (0, %v)", tc.name, tc.input, got, d.err, tc.wantErr)
			}
		})
	}
}

func TestDecoderReadByteErrors(t *testing.T) {
	sentinel := errors.New("sticky")
	tests := []struct {
		name       string
		stickyByte byte
		read       func(*decoder) any
		wantZero   any
	}{
		{
			name:       "readBool",
			stickyByte: 0x01,
			read:       func(d *decoder) any { return d.readBool() },
			wantZero:   false,
		},
		{
			name:       "readInt8",
			stickyByte: 0x7f,
			read:       func(d *decoder) any { return d.readInt8() },
			wantZero:   int8(0),
		},
		{
			name:       "readUint8",
			stickyByte: 0xff,
			read:       func(d *decoder) any { return d.readUint8() },
			wantZero:   uint8(0),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := &decoder{r: bytes.NewReader(nil)}
			if got := tc.read(d); got != tc.wantZero || !errors.Is(d.err, io.EOF) {
				t.Errorf("EOF %s() = (%v, %v), want (%v, io.EOF)", tc.name, got, d.err, tc.wantZero)
			}

			dSticky := &decoder{r: bytes.NewReader([]byte{tc.stickyByte}), err: sentinel}
			if got := tc.read(dSticky); got != tc.wantZero || !errors.Is(dSticky.err, sentinel) {
				t.Errorf("sticky %s(byte %#x) = (%v, %v), want (%v, %v)", tc.name, tc.stickyByte, got, dSticky.err, tc.wantZero, sentinel)
			}
		})
	}
}
