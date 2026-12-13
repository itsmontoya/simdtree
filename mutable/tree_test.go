package mutable

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func Test_NewTree(t *testing.T) {
	for _, width := range []int{-1, 0, 129} {
		if _, err := NewTree[uint32](width); err != ErrInvalidWidth {
			t.Fatalf("width %d returned %v", width, err)
		}
	}

	type id uint64
	var tree Tree[id]
	var high = ^id(0)
	if tree.Delete(0) || tree.Contains(0) || tree.Scan(0, nil) != 0 {
		t.Fatal("unexpected zero value result")
	}
	for _, k := range []id{high, 0, 1 << 63} {
		if !tree.Insert(k) || tree.Insert(k) || !tree.Contains(k) {
			t.Fatalf("insert %d", k)
		}
	}

	if got := slices.Collect(tree.From(1)); !slices.Equal(got, []id{1 << 63, high}) {
		t.Fatalf("From(1) = %v", got)
	}

	var count int
	for range tree.All() {
		count++
		break
	}

	if count != 1 || !tree.Delete(high) || tree.Delete(high) {
		t.Fatal("early stop or removal failed")
	}
	if got, ok := tree.LowerBound(high); ok || got != 0 {
		t.Fatalf("above maximum = %v, %t", got, ok)
	}
}

func Test_Tree_Updates(t *testing.T) {
	for _, width := range []int{1, 2, 3, 4, 7, 16, 31, 32, 128} {
		checkUpdates[uint32](t, width)
		checkUpdates[uint64](t, width)
	}
}

func checkUpdates[K Key](t *testing.T, width int) {
	t.Helper()
	var tree, err = NewTree[K](width)
	if err != nil {
		t.Fatal(err)
	}

	var rng = rand.New(rand.NewPCG(123, 456))
	var want []K
	for _, order := range [][]int{rng.Perm(2048), rng.Perm(2048)} {
		var inserting = tree.Len() == 0
		for i, v := range order {
			var key = ^K(0) - K(v*2)
			var pos, found = slices.BinarySearch(want, key)
			if inserting {
				if found || !tree.Insert(key) || tree.Insert(key) {
					t.Fatalf("width %d insert %d", width, key)
				}
				want = slices.Insert(want, pos, key)
			} else {
				if !found || !tree.Delete(key) || tree.Delete(key) {
					t.Fatalf("width %d delete %d", width, key)
				}
				want = slices.Delete(want, pos, pos+1)
			}

			checkQuery(t, tree, want, key-1)
			if i%97 == 0 || i == len(order)-1 {
				checkLayout(t, tree, want)
			}
		}
	}

	if !tree.Insert(0) || !tree.Contains(0) {
		t.Fatal("reuse after emptying")
	}
}

func checkQuery[K Key](t *testing.T, tree *Tree[K], want []K, q K) {
	t.Helper()
	var pos, exact = slices.BinarySearch(want, q)
	var key, ok = tree.LowerBound(q)
	var exists = pos < len(want)
	if ok != exists || (exists && key != want[pos]) || (!exists && key != 0) || tree.Contains(q) != exact {
		t.Fatalf("width %d query %v returned %v, %t at rank %d of %d", tree.width, q, key, ok, pos, len(want))
	}

	var buf [13]K
	var n = tree.Scan(q, buf[:])
	if !slices.Equal(buf[:n], want[pos:min(pos+len(buf), len(want))]) {
		t.Fatalf("width %d scan from %d at rank %d", tree.width, q, pos)
	}
}

func checkLayout[K Key](t *testing.T, tree *Tree[K], want []K) {
	t.Helper()
	if tree.Len() != len(want) || !slices.Equal(slices.Collect(tree.All()), want) {
		t.Fatalf("width %d incorrect contents at length %d", tree.width, len(want))
	}
	if len(want) == 0 {
		if tree.root != nil {
			t.Fatal("empty root retained")
		}
		return
	}

	var visit func(*page[K], int)
	var depth int
	visit = func(p *page[K], level int) {
		if len(p.keys) == 0 || len(p.keys) >= cap(p.keys) || !slices.IsSorted(p.keys) {
			t.Fatalf("invalid page at level %d", level)
		}
		if p != tree.root && len(p.keys) < cap(p.keys)/2 {
			t.Fatalf("underfull page at level %d", level)
		}
		if p.children == nil {
			if depth != 0 && depth != level {
				t.Fatal("unequal leaf depths")
			}
			depth = level
			return
		}

		if len(p.children) != len(p.keys) || len(p.children) < 2 {
			t.Fatal("invalid branch")
		}
		for i, child := range p.children {
			visit(child, level+1)
			if child.high() != p.keys[i] {
				t.Fatal("stale upper bound")
			}
		}
	}

	visit(tree.root, 1)
}

func FuzzTree(f *testing.F) {
	f.Add(byte(2), []byte{0, 2, 4, 6, 8, 3, 5, 7, 0, 9})
	f.Fuzz(func(t *testing.T, width byte, ops []byte) {
		var tree, err = NewTree[uint32](int(width%128) + 1)
		if err != nil {
			t.Fatal(err)
		}

		var want []uint32
		for _, op := range ops {
			var k = uint32(op >> 1)
			var i, found = slices.BinarySearch(want, k)
			if op&1 == 0 {
				if tree.Insert(k) == found {
					t.Fatal("incorrect insert result")
				}
				if !found {
					want = slices.Insert(want, i, k)
				}
			} else {
				if tree.Delete(k) != found {
					t.Fatal("incorrect delete result")
				}
				if found {
					want = slices.Delete(want, i, i+1)
				}
			}

			checkQuery(t, tree, want, k)
		}

		checkLayout(t, tree, want)
	})
}
