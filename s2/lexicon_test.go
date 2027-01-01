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
	"math"
	"reflect"
	"slices"
	"testing"
)

func TestSequenceLexiconAdd(t *testing.T) {
	tests := []struct {
		have []int32
		want int32
	}{
		{have: []int32{}, want: 0},
		{have: []int32{5}, want: 1},
		{have: []int32{}, want: 0},
		{have: []int32{5, 5}, want: 2},
		{have: []int32{5, 0, -3}, want: 3},
		{have: []int32{5}, want: 1},
		{have: []int32{0x7fffffff}, want: 4},
		{have: []int32{5, 0, -3}, want: 3},
		{have: []int32{}, want: 0},
	}

	lex := newSequenceLexicon()
	for _, test := range tests {
		if got := lex.add(test.have); got != test.want {
			t.Errorf("lexicon.add(%v) = %v, want %v", test.have, got, test.want)
		}

	}

	if lex.size() != 5 {
		t.Errorf("lexicon.size() = %v, want 5", lex.size())
	}

	for _, test := range tests {
		if got := lex.sequence(test.want); !reflect.DeepEqual(got, test.have) {
			t.Errorf("lexicon.sequence(%v) = %v, want %v", test.want, got, test.have)
		}
	}
}

func TestSequenceLexiconClear(t *testing.T) {
	lex := newSequenceLexicon()

	if got, want := lex.add([]int32{1}), int32(0); got != want {
		t.Errorf("lex.add([]int32{1}) = %v, want %v", got, want)
	}
	if got, want := lex.add([]int32{2}), int32(1); got != want {
		t.Errorf("lex.add(sequence{2}) = %v, want %v", got, want)
	}
	lex.clear()
	if got, want := lex.add([]int32{2}), int32(0); got != want {
		t.Errorf("lex.add([]int32{2}) = %v, want %v", got, want)
	}
	if got, want := lex.add([]int32{1}), int32(1); got != want {
		t.Errorf("lex.add([]int32{1}) = %v, want %v", got, want)
	}
}

func TestIDSetLexiconSingletonSets(t *testing.T) {
	var m int32 = math.MaxInt32
	tests := []struct {
		have int32
		want int32
	}{
		{5, 5},
		{0, 0},
		{1, 1},
		{m, m},
	}

	lex := newIDSetLexicon()
	// Test adding
	for _, test := range tests {
		if got := lex.add(test.have); got != test.want {
			t.Errorf("lexicon.add(%v) = %v, want %v", test.have, got, test.want)
		}
	}

	// Test recall
	for _, test := range tests {
		if got := lex.idSet(test.want); !reflect.DeepEqual(got, []int32{test.have}) {
			t.Errorf("lexicon.idSet(%v) = %v, want %v", test.want, got, test.have)
		}
	}
}

func TestSequenceLexiconHashCollision(t *testing.T) {
	lex := newSequenceLexicon()
	seq1 := []int32{1, 2}
	seq2 := []int32{3, 4}

	id1 := lex.add(seq1)
	if id1 != 0 {
		t.Fatalf("lex.add(%v) = %d, want 0", seq1, id1)
	}

	// Simulate a hash collision by pre-seeding seq2's hash bucket with id1.
	h2 := hashSet(seq2)
	lex.idSet[h2] = append(lex.idSet[h2], id1)

	id2 := lex.add(seq2)
	if id2 != 1 {
		t.Errorf("lex.add(%v) = %d, want 1", seq2, id2)
	}
	if got := lex.add(seq2); got != id2 {
		t.Errorf("second lex.add(%v) = %d, want %d", seq2, got, id2)
	}
	if got := lex.size(); got != 2 {
		t.Errorf("lex.size() = %d, want 2", got)
	}
	if got := lex.sequence(id1); !slices.Equal(got, seq1) {
		t.Errorf("lex.sequence(%d) = %v, want %v", id1, got, seq1)
	}
	if got := lex.sequence(id2); !slices.Equal(got, seq2) {
		t.Errorf("lex.sequence(%d) = %v, want %v", id2, got, seq2)
	}
}

func TestIDSetLexiconDuplicateSingletons(t *testing.T) {
	tests := []struct {
		have []int32
		want int32
	}{
		{have: []int32{0, 0}, want: 0},
		{have: []int32{5, 5}, want: 5},
		{have: []int32{5, 5, 5}, want: 5},
		{have: []int32{math.MaxInt32, math.MaxInt32}, want: math.MaxInt32},
	}

	lex := newIDSetLexicon()
	for _, test := range tests {
		gotID := lex.add(test.have...)
		if gotID != test.want {
			t.Errorf("lex.add(%v) = %d, want %d", test.have, gotID, test.want)
		}
		if gotSet := lex.idSet(gotID); !slices.Equal(gotSet, []int32{test.want}) {
			t.Errorf("lex.idSet(%d) = %v, want [%d]", gotID, gotSet, test.want)
		}
	}
	if got := lex.idSets.size(); got != 0 {
		t.Errorf("lex.idSets.size() = %d, want 0", got)
	}
}

func TestIDSetLexiconSetsAreSorted(t *testing.T) {
	tests := []struct {
		have []int32
		want int32
	}{
		// This test relies on order of test cases to get the expected IDs.
		{
			have: []int32{2, 5},
			want: ^0,
		},
		{
			have: []int32{3, 2, 5},
			want: ^1,
		},
		{
			have: []int32{2, 2, 2, 2, 5, 2, 5},
			want: ^0,
		},
		{
			have: []int32{2, 5},
			want: ^0,
		},
		{
			have: []int32{5, 3, 2, 5},
			want: ^1,
		},
	}

	lexicon := newIDSetLexicon()
	for _, test := range tests {
		if got := lexicon.add(test.have...); got != test.want {
			t.Errorf("lexicon.addSet(%v) = %v, want %v", test.have, got, test.want)
		}
	}

	recallTests := []struct {
		have int32
		want []int32
	}{
		{
			have: ^0,
			want: []int32{2, 5},
		},
		{
			have: ^1,
			want: []int32{2, 3, 5},
		},
	}

	for _, test := range recallTests {
		if got := lexicon.idSet(test.have); !reflect.DeepEqual(got, test.want) {
			t.Errorf("lexicon.idSet(%v) = %+v, want %+v", test.have, got, test.want)
		}
	}
}

func TestIDSetLexiconClear(t *testing.T) {
	lex := newIDSetLexicon()

	if got, want := lex.add(1, 2), int32(^0); got != want {
		t.Errorf("lex.add([]int32{1, 2}) = %v, want %v", got, want)
	}
	if got, want := lex.add(3, 4), int32(^1); got != want {
		t.Errorf("lex.add(sequence{3, 4}) = %v, want %v", got, want)
	}
	lex.clear()
	if got, want := lex.add(3, 4), int32(^0); got != want {
		t.Errorf("lex.add([]int32{3, 4}) = %v, want %v", got, want)
	}
	if got, want := lex.add(1, 2), int32(^1); got != want {
		t.Errorf("lex.add([]int32{1, 2}) = %v, want %v", got, want)
	}
}

// TODO(roberts): Differences from C++
// Benchmarking methods.
