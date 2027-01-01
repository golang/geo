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

// A queryQueueEntry stores CellIDs and distance from a target. It is used by the
// different S2 Query types to efficiently build their internal priority queue
// in the optimized algorithm implementations.
type queryQueueEntry struct {
	// A lower bound on the distance from the target to ID. This is the key
	// of the priority queue.
	distance distance

	// The cell being queued.
	id CellID

	// If the CellID belongs to a ShapeIndex, this field stores the
	// corresponding ShapeIndexCell. Otherwise ID is a proper ancestor of
	// one or more ShapeIndexCells and this field is nil.
	indexCell *ShapeIndexCell
}

// queryQueue is used by the optimized algorithm to maintain a priority queue of
// unprocessed CellIDs, sorted in increasing order of distance from the target.
type queryQueue struct {
	queue []queryQueueEntry
}

// newQueryQueue returns a new initialized queryQueue.
func newQueryQueue() *queryQueue {
	return &queryQueue{}
}

// push adds the given entry to this priority queue.
func (q *queryQueue) push(e queryQueueEntry) {
	items := append(q.queue, e)
	i := len(items) - 1
	for i > 0 {
		parent := (i - 1) >> 1
		if !items[i].distance.less(items[parent].distance) {
			break
		}
		items[i], items[parent] = items[parent], items[i]
		i = parent
	}
	q.queue = items
}

// pop removes and returns the minimum-distance element of this queue.
func (q *queryQueue) pop() queryQueueEntry {
	items := q.queue
	n := len(items) - 1
	top := items[0]
	items[0] = items[n]
	items[n] = queryQueueEntry{}
	items = items[:n]
	q.queue = items
	i := 0
	for {
		left := 2*i + 1
		if left >= n {
			break
		}
		best := left
		if right := left + 1; right < n && items[right].distance.less(items[left].distance) {
			best = right
		}
		if !items[best].distance.less(items[i].distance) {
			break
		}
		items[i], items[best] = items[best], items[i]
		i = best
	}
	return top
}

func (q *queryQueue) size() int {
	return len(q.queue)
}

func (q *queryQueue) reset() {
	clear(q.queue)
	q.queue = q.queue[:0]
}
