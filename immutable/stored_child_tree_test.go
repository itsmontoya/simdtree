package immutable

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/node"
)

func newStoredChildTree[K Key](tree *Tree[K]) (s *storedChildTree[K]) {
	s = &storedChildTree[K]{tree: tree, bases: make([]int, tree.nodes)}
	for index := range s.bases {
		s.bases[index] = index*(tree.width+1) + 1
	}

	return s
}

type storedChildTree[K Key] struct {
	tree  *Tree[K]
	bases []int
}

func (s *storedChildTree[K]) lowerBound(query K) (value K, ok bool) {
	var t = s.tree
	for index := 0; index < t.nodes; {
		var keys = t.liveKeys(index)
		var slot = node.ScalarSlot(keys, query)
		if slot < len(keys) {
			value, ok = keys[slot], true
			if value == query {
				return value, true
			}
		}

		index = s.bases[index] + slot
	}

	return value, ok
}

func (s *storedChildTree[K]) retainedBytes() (size uint64) {
	var base int
	return s.tree.Stats().RetainedBytes + uint64(unsafe.Sizeof(*s)) + uint64(cap(s.bases))*uint64(unsafe.Sizeof(base))
}

func Test_storedChildTree_lowerBound(t *testing.T) {
	for _, width := range [...]int{1, 7, 8, 16, 63, 128} {
		var keys = []uint64{1, 3, 5, 7, 9, 11, 13, 1 << 63, ^uint64(0) - 1}
		var tree, err = NewTree(keys, width)
		if err != nil {
			t.Fatal(err)
		}

		var stored = newStoredChildTree(tree)
		for _, query := range []uint64{0, 1, 2, 3, 4, 10, 12, 13, 14, 1 << 63, ^uint64(0)} {
			var rank, _ = slices.BinarySearch(keys, query)
			var value, ok = stored.lowerBound(query)
			if rank == len(keys) {
				if value != 0 || ok {
					t.Fatalf("width %d query %d got (%d, %t), want (0, false)", width, query, value, ok)
				}
				continue
			}

			if !ok || value != keys[rank] {
				t.Fatalf("width %d query %d got (%d, %t), want %d", width, query, value, ok, keys[rank])
			}
		}
	}
}
