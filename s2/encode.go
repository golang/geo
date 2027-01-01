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
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/golang/geo/r3"
)

const (
	// encodingVersion is the current version of the encoding
	// format that is compatible with C++ and other S2 libraries.
	encodingVersion = int8(1)

	// encodingPolygonCompressedVersion is the current version of the
	// compressed polygon format.
	encodingPolygonCompressedVersion = int8(4)

	// encodingPolylineCompressedVersion is the current version of the
	// compressed polyline format.
	encodingPolylineCompressedVersion = int8(2)

	// maxInitialDecodeCap caps the upfront slice capacity allocated from an untrusted length prefix during decoding.
	// Slices grow incrementally via append as elements are read (6 KiB for Point, 2 KiB for *Loop and CellID).
	// This bounds allocations on truncated inputs while keeping typical shapes in a single allocation.
	maxInitialDecodeCap = 256
)

// encoder handles the specifics of encoding for S2 types.
type encoder struct {
	w   io.Writer // the real writer passed to Encode
	err error
	buf []byte
}

func (e *encoder) buffer() []byte {
	if e.buf == nil {
		e.buf = make([]byte, binary.MaxVarintLen64)
	}
	return e.buf
}

func (e *encoder) writeByte(b byte) {
	if e.err != nil {
		return
	}
	if bw, ok := e.w.(io.ByteWriter); ok {
		e.err = bw.WriteByte(b)
		return
	}
	buf := e.buffer()
	buf[0] = b
	_, e.err = e.w.Write(buf[:1])
}

func (e *encoder) writeUvarint(x uint64) {
	if e.err != nil {
		return
	}
	buf := e.buffer()
	n := binary.PutUvarint(buf, x)
	_, e.err = e.w.Write(buf[:n])
}

func (e *encoder) writeBool(x bool) {
	if e.err != nil {
		return
	}
	if x {
		e.writeByte(1)
	} else {
		e.writeByte(0)
	}
}

func (e *encoder) writeInt8(x int8) {
	if e.err != nil {
		return
	}
	e.writeByte(byte(x))
}

func (e *encoder) writeInt16(x int16) {
	if e.err != nil {
		return
	}
	buf := e.buffer()[:2]
	binary.LittleEndian.PutUint16(buf, uint16(x))
	_, e.err = e.w.Write(buf)
}

func (e *encoder) writeInt32(x int32) {
	if e.err != nil {
		return
	}
	buf := e.buffer()[:4]
	binary.LittleEndian.PutUint32(buf, uint32(x))
	_, e.err = e.w.Write(buf)
}

func (e *encoder) writeInt64(x int64) {
	if e.err != nil {
		return
	}
	buf := e.buffer()[:8]
	binary.LittleEndian.PutUint64(buf, uint64(x))
	_, e.err = e.w.Write(buf)
}

func (e *encoder) writeUint8(x uint8) {
	if e.err != nil {
		return
	}
	e.writeByte(x)
}

func (e *encoder) writeUint32(x uint32) {
	if e.err != nil {
		return
	}
	buf := e.buffer()[:4]
	binary.LittleEndian.PutUint32(buf, x)
	_, e.err = e.w.Write(buf)
}

func (e *encoder) writeUint64(x uint64) {
	if e.err != nil {
		return
	}
	buf := e.buffer()[:8]
	binary.LittleEndian.PutUint64(buf, x)
	_, e.err = e.w.Write(buf)
}

func (e *encoder) writeFloat32(x float32) {
	if e.err != nil {
		return
	}
	buf := e.buffer()[:4]
	binary.LittleEndian.PutUint32(buf, math.Float32bits(x))
	_, e.err = e.w.Write(buf)
}

func (e *encoder) writeFloat64(x float64) {
	if e.err != nil {
		return
	}
	buf := e.buffer()[:8]
	binary.LittleEndian.PutUint64(buf, math.Float64bits(x))
	_, e.err = e.w.Write(buf)
}

type byteReader interface {
	io.Reader
	io.ByteReader
}

func asByteReader(r io.Reader) byteReader {
	if br, ok := r.(byteReader); ok {
		return br
	}
	return bufio.NewReader(r)
}

type decoder struct {
	r   byteReader // the real reader passed to Decode
	err error
	buf []byte
}

// Get a buffer of size 8, to avoid allocating over and over while keeping decoder on the stack.
func (d *decoder) buffer() []byte {
	if d.buf == nil {
		d.buf = make([]byte, 8)
	}
	return d.buf
}

func (d *decoder) readBool() bool {
	if d.err != nil {
		return false
	}
	b, err := d.r.ReadByte()
	if err != nil {
		d.err = err
		return false
	}
	return b == 1
}

func (d *decoder) readInt8() int8 {
	if d.err != nil {
		return 0
	}
	b, err := d.r.ReadByte()
	if err != nil {
		d.err = err
		return 0
	}
	return int8(b)
}

func (d *decoder) readUint8() (x uint8) {
	if d.err != nil {
		return
	}
	x, d.err = d.r.ReadByte()
	return
}

func (d *decoder) readUint32() uint32 {
	if d.err != nil {
		return 0
	}
	buf := d.buffer()[:4]
	if _, d.err = io.ReadFull(d.r, buf); d.err != nil {
		return 0
	}
	return binary.LittleEndian.Uint32(buf)
}

func (d *decoder) readUint64() uint64 {
	if d.err != nil {
		return 0
	}
	buf := d.buffer()
	if _, d.err = io.ReadFull(d.r, buf); d.err != nil {
		return 0
	}
	return binary.LittleEndian.Uint64(buf)
}

func (d *decoder) readFloat64() float64 {
	if d.err != nil {
		return 0
	}
	buf := d.buffer()
	if _, d.err = io.ReadFull(d.r, buf); d.err != nil {
		return 0
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(buf))
}

func (d *decoder) readUvarint() (x uint64) {
	if d.err != nil {
		return
	}
	x, d.err = binary.ReadUvarint(d.r)
	return
}

func (d *decoder) readUnitPoint() Point {
	x := d.readFloat64()
	y := d.readFloat64()
	z := d.readFloat64()
	if d.err != nil {
		return Point{}
	}
	v := Point{r3.Vector{X: x, Y: y, Z: z}}
	if !v.IsUnit() {
		d.err = errors.New("point is not unit length")
		return Point{}
	}
	return v
}
