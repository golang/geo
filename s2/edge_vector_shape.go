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

import "slices"

// Shape interface enforcement.
var _ Shape = (*EdgeVectorShape)(nil)

// EdgeVectorShape is a Shape representing an arbitrary set of edges. It is
// mainly used for testing, but it can also be useful if you have a collection
// of polylines and do not care about memory efficiency (since this type stores
// shared vertices twice).
//
// The zero value is a valid empty EdgeVectorShape of dimension 1.
type EdgeVectorShape struct {
	edges  []Edge
	hasDim bool
	dim    int
}

// EdgeVectorShapeFromPoints returns an EdgeVectorShape containing the single
// edge (a, b).
func EdgeVectorShapeFromPoints(a, b Point) *EdgeVectorShape {
	return &EdgeVectorShape{
		edges: []Edge{{a, b}},
	}
}

// EdgeVectorShapeFromEdges returns an EdgeVectorShape initialized with a copy
// of the given edges.
func EdgeVectorShapeFromEdges(edges []Edge) *EdgeVectorShape {
	return &EdgeVectorShape{edges: slices.Clone(edges)}
}

// SetDimension sets the geometric dimension of this shape (must be 0, 1, or 2).
// Panics if dim is outside [0, 2]. If not called, Dimension defaults to 1.
// Note that ReferencePoint always returns OriginReferencePoint(false), even
// when dim == 2.
//
// This method should only be called before adding the shape to a ShapeIndex.
func (e *EdgeVectorShape) SetDimension(dim int) {
	if dim < 0 || dim > 2 {
		panic("s2: EdgeVectorShape dimension must be 0, 1, or 2")
	}
	e.hasDim = true
	e.dim = dim
}

// Add appends the edge (a, b) to this shape.
//
// IMPORTANT: This method should only be called before adding the
// EdgeVectorShape to a ShapeIndex. Shapes can only be modified by removing
// them from the index, making changes, and adding them back again.
func (e *EdgeVectorShape) Add(a, b Point) {
	e.edges = append(e.edges, Edge{a, b})
}

// NumEdges returns the number of edges in this shape.
func (e *EdgeVectorShape) NumEdges() int { return len(e.edges) }

// Edge returns the edge for the given edge index.
func (e *EdgeVectorShape) Edge(id int) Edge { return e.edges[id] }

// ReferencePoint returns the default uncontained reference point.
func (e *EdgeVectorShape) ReferencePoint() ReferencePoint { return OriginReferencePoint(false) }

// NumChains returns the number of chains in this shape (one per edge).
func (e *EdgeVectorShape) NumChains() int { return len(e.edges) }

// Chain returns the edge chain for chainID.
func (e *EdgeVectorShape) Chain(chainID int) Chain { return Chain{chainID, 1} }

// ChainEdge returns the edge at the given offset within chainID (offset must be 0).
func (e *EdgeVectorShape) ChainEdge(chainID, offset int) Edge { return e.edges[chainID] }

// ChainPosition returns the chain and offset for the given edge ID.
func (e *EdgeVectorShape) ChainPosition(edgeID int) ChainPosition { return ChainPosition{edgeID, 0} }

// IsEmpty reports whether this shape contains no edges.
func (e *EdgeVectorShape) IsEmpty() bool { return defaultShapeIsEmpty(e) }

// IsFull reports whether this shape represents the full sphere (always false).
func (e *EdgeVectorShape) IsFull() bool { return defaultShapeIsFull(e) }

// Dimension returns the geometric dimension of this shape (default 1).
func (e *EdgeVectorShape) Dimension() int {
	if e.hasDim {
		return e.dim
	}
	return 1
}

func (e *EdgeVectorShape) typeTag() typeTag  { return typeTagNone }
func (e *EdgeVectorShape) privateInterface() {}
