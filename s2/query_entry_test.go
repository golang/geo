// Copyright 2020 Google Inc. All rights reserved.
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
	"cmp"
	"math/rand"
	"slices"
	"testing"

	"github.com/golang/geo/s1"
)

func TestQueryQueueEntry(t *testing.T) {
	// This test case came from instrumenting one of the larger C++ unit tests
	// that queued up a number of cells in order to verify that this
	// priority queue implementation matches.
	var cells = []struct {
		dist distance
		cell string
	}{
		{dist: minDistance(s1.ChordAngleFromAngle(s1.Angle(0.220708))), cell: "1/3022"},
		{dist: minDistance(s1.ChordAngleFromAngle(s1.Angle(0.219459))), cell: "1/31"},
		{dist: minDistance(s1.ChordAngleFromAngle(s1.Angle(0.183294))), cell: "1/321"},
		{dist: minDistance(s1.ChordAngleFromAngle(s1.Angle(0.120563))), cell: "1/3311"},
		{dist: minDistance(s1.ChordAngleFromAngle(s1.Angle(0.0713617))), cell: "1/33103"},
		{dist: minDistance(s1.ChordAngleFromAngle(s1.Angle(0.0241046))), cell: "1/3201"},
		{dist: minDistance(s1.ChordAngleFromAngle(s1.Angle(0.119864))), cell: "1/3200"},
	}

	q := newQueryQueue()

	// Add the entries.
	for _, s := range cells {
		q.push(queryQueueEntry{
			distance:  s.dist,
			id:        CellIDFromString(s.cell),
			indexCell: nil,
		})
	}

	// Insert one new item (should end up in position 2)
	item := queryQueueEntry{
		distance:  minDistance(s1.ChordAngleFromAngle(s1.Angle(0.107601))),
		id:        CellIDFromString("1/3201003"),
		indexCell: nil,
	}
	q.push(item)

	expectedCellIDs := []CellID{
		CellIDFromString("1/3201"),
		CellIDFromString("1/33103"),
		CellIDFromString("1/3201003"),
		CellIDFromString("1/3200"),
		CellIDFromString("1/3311"),
		CellIDFromString("1/321"),
		CellIDFromString("1/31"),
		CellIDFromString("1/3022"),
	}

	if got, want := q.size(), len(expectedCellIDs); got != want {
		t.Errorf("number of elements different: got %d, want %d", got, want)
	}

	// Take the items out and verify the queue has them in the preferred order.
	for i, cid := range expectedCellIDs {
		item := q.pop()
		if item.id != cid {
			t.Errorf("element %d: got %s, want %s", i, item.id, cid)
		}
	}
}

func TestQueryQueueMinHeapExactOrderResetAndZeroing(t *testing.T) {
	// Single-element push/pop + pointer clearing on pop.
	q := newQueryQueue()
	dummyCell := &ShapeIndexCell{}
	q.push(queryQueueEntry{distance: minDistance(1), id: CellID(7), indexCell: dummyCell})
	gotSingle := q.pop()
	if gotSingle.id != CellID(7) || gotSingle.indexCell != dummyCell || q.size() != 0 {
		t.Fatalf("q.pop() = (%+v, size=%d), want (id=7, indexCell=%p, size=0)", gotSingle, q.size(), dummyCell)
	}
	if backing := q.queue[:cap(q.queue)]; backing[0] != (queryQueueEntry{}) {
		t.Errorf("backing[0] after pop = %+v, want zero queryQueueEntry", backing[0])
	}

	// Random + duplicate distances: verify popped multiset matches sorted pushes
	// exactly (not just monotonic order).
	rng := rand.New(rand.NewSource(77))
	type pair struct {
		dist s1.ChordAngle
		id   CellID
	}
	const n = 500
	want := make([]pair, n)
	for i := range n {
		var ca s1.ChordAngle
		if i%10 == 0 {
			ca = s1.ChordAngleFromAngle(0.25) // duplicate distances
		} else {
			ca = s1.ChordAngleFromAngle(s1.Angle(rng.Float64()))
		}
		id := CellID(i + 1)
		want[i] = pair{dist: ca, id: id}
		q.push(queryQueueEntry{distance: minDistance(ca), id: id, indexCell: dummyCell})
	}
	if q.size() != n {
		t.Fatalf("q.size() = %d, want %d", q.size(), n)
	}

	got := make([]pair, 0, n)
	for q.size() > 0 {
		cur := q.pop()
		got = append(got, pair{dist: cur.distance.chordAngle(), id: cur.id})
	}
	if q.size() != 0 {
		t.Fatalf("q.size() after draining = %d, want 0", q.size())
	}

	// Verify monotonic distance order first.
	for i := 1; i < len(got); i++ {
		if got[i].dist < got[i-1].dist {
			t.Errorf("pop[%d].dist = %v < pop[%d].dist = %v", i, got[i].dist, i-1, got[i-1].dist)
			break
		}
	}

	// Verify exact (dist, id) multiset equality by canonical sorting.
	cmpPair := func(a, b pair) int {
		if c := cmp.Compare(a.dist, b.dist); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	}
	slices.SortFunc(want, cmpPair)
	slices.SortFunc(got, cmpPair)
	if !slices.Equal(got, want) {
		t.Errorf("popped entries = %v, want %v", got, want)
	}

	// Verify reset clears length and zeros backing slots for GC.
	for i := range 5 {
		q.push(queryQueueEntry{distance: minDistance(s1.ChordAngle(i)), id: CellID(i + 1), indexCell: dummyCell})
	}
	q.reset()
	if q.size() != 0 {
		t.Fatalf("q.size() after reset = %d, want 0", q.size())
	}
	for i, slot := range q.queue[:cap(q.queue)] {
		if slot != (queryQueueEntry{}) {
			t.Errorf("backing[%d] after reset = %+v, want zero queryQueueEntry", i, slot)
		}
	}
}

func TestQueryQueueMaxDistance(t *testing.T) {
	q := newQueryQueue()
	angles := []float64{0.1, 1.5, 0.5, 2.0, 0.5, 0.0, 3.0}
	for i, a := range angles {
		ca := s1.ChordAngleFromAngle(s1.Angle(a))
		q.push(queryQueueEntry{distance: maxDistance(ca), id: CellID(i + 1)})
	}

	want := make([]s1.ChordAngle, len(angles))
	for i, a := range angles {
		want[i] = s1.ChordAngleFromAngle(s1.Angle(a))
	}
	slices.SortFunc(want, func(a, b s1.ChordAngle) int { return cmp.Compare(b, a) })

	got := make([]s1.ChordAngle, 0, len(angles))
	for q.size() > 0 {
		got = append(got, q.pop().distance.chordAngle())
	}
	if !slices.Equal(got, want) {
		t.Errorf("maxDistance pop order = %v, want %v", got, want)
	}
}

func TestQueryQueueInterleavedPushPop(t *testing.T) {
	rng := rand.New(rand.NewSource(12345))
	q := newQueryQueue()
	var model []s1.ChordAngle

	for step := range 400 {
		if len(model) == 0 || rng.Intn(3) != 0 {
			ca := s1.ChordAngleFromAngle(s1.Angle(rng.Float64()))
			q.push(queryQueueEntry{distance: minDistance(ca), id: CellID(step + 1)})
			model = append(model, ca)
		} else {
			slices.Sort(model)
			want := model[0]
			model = model[1:]
			got := q.pop().distance.chordAngle()
			if got != want {
				t.Fatalf("step %d: q.pop().distance = %v, want %v", step, got, want)
			}
		}
		if q.size() != len(model) {
			t.Fatalf("step %d: q.size() = %d, want %d", step, q.size(), len(model))
		}
	}

	slices.Sort(model)
	for i, want := range model {
		got := q.pop().distance.chordAngle()
		if got != want {
			t.Fatalf("drain %d: q.pop().distance = %v, want %v", i, got, want)
		}
	}
	if q.size() != 0 {
		t.Fatalf("q.size() after final drain = %d, want 0", q.size())
	}
}
