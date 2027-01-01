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
	"testing"
)

// TODO: replace remaining edgeVectorShape test references and remove alias.
type edgeVectorShape = EdgeVectorShape

func edgeVectorShapeFromPoints(a, b Point) *EdgeVectorShape {
	return EdgeVectorShapeFromPoints(a, b)
}

func TestEdgeVectorShapeEmpty(t *testing.T) {
	var shape EdgeVectorShape
	if got, want := shape.NumEdges(), 0; got != want {
		t.Errorf("shape.NumEdges() = %d, want %d", got, want)
	}
	if got, want := shape.NumChains(), 0; got != want {
		t.Errorf("shape.NumChains() = %d, want %d", got, want)
	}
	if got, want := shape.Dimension(), 1; got != want {
		t.Errorf("shape.Dimension() = %d, want %d", got, want)
	}
	if got, want := shape.IsEmpty(), true; got != want {
		t.Errorf("shape.IsEmpty() = %v, want %v", got, want)
	}
	if got, want := shape.IsFull(), false; got != want {
		t.Errorf("shape.IsFull() = %v, want %v", got, want)
	}
	if got, want := shape.ReferencePoint().Contained, false; got != want {
		t.Errorf("shape.ReferencePoint().Contained = %v, want %v", got, want)
	}
}

func TestEdgeVectorShapeSingletonConstructor(t *testing.T) {
	a := PointFromCoords(1, 0, 0)
	b := PointFromCoords(0, 1, 0)

	var shape Shape = EdgeVectorShapeFromPoints(a, b)
	if got, want := shape.NumEdges(), 1; got != want {
		t.Errorf("shape.NumEdges() = %d, want %d", got, want)
	}
	if got, want := shape.NumChains(), 1; got != want {
		t.Errorf("shape.NumChains() = %d, want %d", got, want)
	}
	edge := shape.Edge(0)
	if got, want := edge.V0, a; got != want {
		t.Errorf("shape.Edge(0).V0 = %v, want %v", got, want)
	}
	if got, want := edge.V1, b; got != want {
		t.Errorf("shape.Edge(0).V1 = %v, want %v", got, want)
	}
	if got, want := shape.IsEmpty(), false; got != want {
		t.Errorf("shape.IsEmpty() = %v, want %v", got, want)
	}
	if got, want := shape.IsFull(), false; got != want {
		t.Errorf("shape.IsFull() = %v, want %v", got, want)
	}
	if got, want := shape.Dimension(), 1; got != want {
		t.Errorf("shape.Dimension() = %d, want %d", got, want)
	}
}

func TestEdgeVectorShapeEdgeAccess(t *testing.T) {
	const numEdges = 100
	var shape EdgeVectorShape
	want := make([]Edge, numEdges)
	for i := range numEdges {
		a := randomPoint()
		b := randomPoint()
		shape.Add(a, b)
		want[i] = Edge{a, b}
	}

	if got := shape.NumEdges(); got != numEdges {
		t.Fatalf("shape.NumEdges() = %d, want %d", got, numEdges)
	}
	if got := shape.NumChains(); got != numEdges {
		t.Fatalf("shape.NumChains() = %d, want %d", got, numEdges)
	}
	for i := range numEdges {
		if got := shape.Edge(i); got != want[i] {
			t.Errorf("shape.Edge(%d) = %v, want %v", i, got, want[i])
		}
		if got, wantChain := shape.Chain(i), (Chain{Start: i, Length: 1}); got != wantChain {
			t.Errorf("shape.Chain(%d) = %v, want %v", i, got, wantChain)
		}
		if got := shape.ChainEdge(i, 0); got != want[i] {
			t.Errorf("shape.ChainEdge(%d, 0) = %v, want %v", i, got, want[i])
		}
		if got, wantPos := shape.ChainPosition(i), (ChainPosition{ChainID: i, Offset: 0}); got != wantPos {
			t.Errorf("shape.ChainPosition(%d) = %v, want %v", i, got, wantPos)
		}
	}
}

func TestEdgeVectorShapeFromEdges(t *testing.T) {
	a := PointFromCoords(1, 0, 0)
	b := PointFromCoords(0, 1, 0)
	c := PointFromCoords(0, 0, 1)

	in := []Edge{{a, b}, {b, c}}
	shape := EdgeVectorShapeFromEdges(in)
	// Mutate caller slice to verify EdgeVectorShapeFromEdges made a defensive copy.
	in[0] = Edge{c, a}

	if got, want := shape.NumEdges(), 2; got != want {
		t.Fatalf("EdgeVectorShapeFromEdges(in).NumEdges() = %d, want %d", got, want)
	}
	if got, want := shape.Edge(0), (Edge{a, b}); got != want {
		t.Errorf("EdgeVectorShapeFromEdges(in).Edge(0) = %v, want %v", got, want)
	}
	if got, want := shape.Edge(1), (Edge{b, c}); got != want {
		t.Errorf("EdgeVectorShapeFromEdges(in).Edge(1) = %v, want %v", got, want)
	}

	empty := EdgeVectorShapeFromEdges(nil)
	if got, want := empty.IsEmpty(), true; got != want {
		t.Errorf("EdgeVectorShapeFromEdges(nil).IsEmpty() = %v, want %v", got, want)
	}
	if got, want := empty.Dimension(), 1; got != want {
		t.Errorf("EdgeVectorShapeFromEdges(nil).Dimension() = %d, want %d", got, want)
	}
}

func TestEdgeVectorShapeDimension(t *testing.T) {
	var shape EdgeVectorShape
	if got, want := shape.Dimension(), 1; got != want {
		t.Errorf("shape.Dimension() = %d, want %d", got, want)
	}

	for _, dim := range []int{0, 2, 1} {
		shape.SetDimension(dim)
		if got := shape.Dimension(); got != dim {
			t.Errorf("after SetDimension(%d), shape.Dimension() = %d, want %d", dim, got, dim)
		}
	}

	// Verify an empty shape with dimension 2 remains empty, non-full, and uncontained.
	var empty EdgeVectorShape
	empty.SetDimension(2)
	if got, want := empty.Dimension(), 2; got != want {
		t.Errorf("empty.Dimension() after SetDimension(2) = %d, want %d", got, want)
	}
	if got, want := empty.IsEmpty(), true; got != want {
		t.Errorf("empty.IsEmpty() after SetDimension(2) = %v, want %v", got, want)
	}
	if got, want := empty.IsFull(), false; got != want {
		t.Errorf("empty.IsFull() after SetDimension(2) = %v, want %v", got, want)
	}
	if got, want := empty.ReferencePoint().Contained, false; got != want {
		t.Errorf("empty.ReferencePoint().Contained after SetDimension(2) = %v, want %v", got, want)
	}

	for _, bad := range []int{-1, 3} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("empty.SetDimension(%d) did not panic, want panic", bad)
				}
			}()
			empty.SetDimension(bad)
		}()
	}
}

func TestEdgeVectorShapeInShapeIndex(t *testing.T) {
	a := PointFromCoords(1, 0, 0)
	b := PointFromCoords(0, 1, 0)
	c := PointFromCoords(0, 0, 1)

	shape := EdgeVectorShapeFromEdges([]Edge{{a, b}, {b, c}})
	idx := NewShapeIndex()
	idx.Add(shape)
	idx.Build()
	if got, want := idx.NumEdges(), 2; got != want {
		t.Errorf("ShapeIndex.NumEdges() = %d, want %d", got, want)
	}
}
