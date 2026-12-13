package simdtree

import (
	"math"
	"slices"
	"strconv"
	"sync"
	"testing"
)

func Test_NewTree(t *testing.T) {
	t.Run("length mismatch", func(t *testing.T) {
		if tree, err := NewTree([]uint32{1}, []string{}); tree != nil || err != ErrMismatchedLengths {
			t.Fatalf("NewTree() = (%v, %v), want (nil, %v)", tree, err, ErrMismatchedLengths)
		}
	})
	t.Run("duplicate keys", func(t *testing.T) {
		if tree, err := NewTree([]uint32{1, 1}, []string{"a", "b"}); tree != nil || err != ErrUnsortedKeys {
			t.Fatalf("NewTree() = (%v, %v), want (nil, %v)", tree, err, ErrUnsortedKeys)
		}
	})
	t.Run("descending keys", func(t *testing.T) {
		if tree, err := NewTree([]uint32{2, 1}, []string{"a", "b"}); tree != nil || err != ErrUnsortedKeys {
			t.Fatalf("NewTree() = (%v, %v), want (nil, %v)", tree, err, ErrUnsortedKeys)
		}
	})
	t.Run("owns slice storage", func(t *testing.T) {
		var keys = []uint32{1, 3, 5}
		var values = []string{"one", "three", "five"}
		var tree, err = NewTree(keys, values)
		if err != nil {
			t.Fatal(err)
		}
		keys[0] = 9
		values[0] = "changed"
		if value, ok := tree.Get(1); !ok || value != "one" {
			t.Fatalf("Get(1) = (%q, %v), want (%q, true)", value, ok, "one")
		}
	})
}

func Test_Tree_ZeroValue(t *testing.T) {
	var tree Tree[uint32, string]
	if tree.Len() != 0 {
		t.Fatalf("Len() = %d, want 0", tree.Len())
	}
	if value, ok := tree.Get(0); ok || value != "" {
		t.Fatalf("Get(0) = (%q, %v), want (empty, false)", value, ok)
	}
	if key, value, ok := tree.LowerBound(0); ok || key != 0 || value != "" {
		t.Fatalf("LowerBound(0) = (%d, %q, %v), want (0, empty, false)", key, value, ok)
	}
	var count int
	for range tree.From(0) {
		count++
	}
	if count != 0 {
		t.Fatalf("From(0) yielded %d entries, want 0", count)
	}
}

func Test_Tree_NamedKeyTypesAndMaximum(t *testing.T) {
	type key32 uint32
	type key64 uint64

	t.Run("uint32 maximum", func(t *testing.T) {
		const maximum = key32(math.MaxUint32)
		var tree, err = NewTree([]key32{0, maximum}, []int{0, 1})
		if err != nil {
			t.Fatal(err)
		}
		if value, ok := tree.Get(maximum); !ok || value != 1 {
			t.Fatalf("Get(max) = (%d, %v), want (1, true)", value, ok)
		}
		if key, value, ok := tree.LowerBound(maximum - 1); !ok || key != maximum || value != 1 {
			t.Fatalf("LowerBound(max-1) = (%d, %d, %v), want (max, 1, true)", key, value, ok)
		}
	})
	t.Run("uint64 maximum", func(t *testing.T) {
		const maximum = key64(math.MaxUint64)
		var tree, err = NewTree([]key64{0, maximum}, []int{0, 1})
		if err != nil {
			t.Fatal(err)
		}
		if value, ok := tree.Get(maximum); !ok || value != 1 {
			t.Fatalf("Get(max) = (%d, %v), want (1, true)", value, ok)
		}
	})
}

func Test_Tree_ZeroData(t *testing.T) {
	var tree, err = NewTree([]uint32{2, 4}, []int{0, 7})
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := tree.Get(2); !ok || value != 0 {
		t.Fatalf("Get(2) = (%d, %v), want (0, true)", value, ok)
	}
	if key, value, ok := tree.LowerBound(1); !ok || key != 2 || value != 0 {
		t.Fatalf("LowerBound(1) = (%d, %d, %v), want (2, 0, true)", key, value, ok)
	}
}

func Test_Tree_Differential(t *testing.T) {
	for _, size := range []int{0, 1, 31, 32, 33, 1087, 1088, 1089, 3001} {
		t.Run("size="+strconv.Itoa(size), func(t *testing.T) {
			var keys = make([]uint64, size)
			var values = make([]int, size)
			for i := range keys {
				keys[i] = uint64(i*3 + 2)
				values[i] = i * 7
			}
			var tree, err = NewTree(keys, values)
			if err != nil {
				t.Fatal(err)
			}
			if tree.Len() != size {
				t.Fatalf("Len() = %d, want %d", tree.Len(), size)
			}

			var queries = make([]uint64, 0, 2*size+6)
			queries = append(queries, 0, 1, 2, 3, 4, ^uint64(0))
			for i := 0; i < size; i++ {
				queries = append(queries, keys[i])
				if i > 0 {
					queries = append(queries, keys[i]-1)
				}
			}
			for _, query := range queries {
				var index, found = slices.BinarySearch(keys, query)
				var value, ok = tree.Get(query)
				if ok != found || (ok && value != values[index]) || (!ok && value != 0) {
					t.Fatalf("Get(%d) = (%d, %v), want index %d found %v", query, value, ok, index, found)
				}

				var key, gotValue, got = tree.LowerBound(query)
				if index == len(keys) {
					if got || key != 0 || gotValue != 0 {
						t.Fatalf("LowerBound(%d) = (%d, %d, %v), want absent", query, key, gotValue, got)
					}
					continue
				}
				if !got || key != keys[index] || gotValue != values[index] {
					t.Fatalf("LowerBound(%d) = (%d, %d, %v), want (%d, %d, true)", query, key, gotValue, got, keys[index], values[index])
				}
			}

			for _, start := range queries {
				var index, _ = slices.BinarySearch(keys, start)
				for key, value := range tree.From(start) {
					if index >= size || key != keys[index] || value != values[index] {
						t.Fatalf("From(%d) returned unexpected entry (%d, %d) at %d", start, key, value, index)
					}
					index++
				}

				if index != size {
					t.Fatalf("From(%d) stopped at %d of %d", start, index, size)
				}
			}
		})
	}
}

func Test_Tree_FromStopsEarly(t *testing.T) {
	var keys = make([]uint32, 1000)
	var values = make([]int, len(keys))
	for i := range keys {
		keys[i] = uint32(i + 1)
		values[i] = i
	}
	var tree, err = NewTree(keys, values)
	if err != nil {
		t.Fatal(err)
	}
	var yielded int
	for key, value := range tree.From(1) {
		if key != uint32(yielded+1) || value != yielded {
			t.Fatalf("entry %d = (%d, %d), want (%d, %d)", yielded, key, value, yielded+1, yielded)
		}
		yielded++
		if yielded == 3 {
			break
		}
	}
	if yielded != 3 {
		t.Fatalf("yielded %d entries, want 3", yielded)
	}
}

func Test_Tree_ConcurrentReads(t *testing.T) {
	var keys = make([]uint32, 2048)
	var values = make([]int, len(keys))
	for i := range keys {
		keys[i] = uint32(i*2 + 1)
		values[i] = i
	}
	var tree, err = NewTree(keys, values)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range keys {
				var key = keys[i]
				if value, ok := tree.Get(key); !ok || value != i {
					t.Errorf("Get(%d) = (%d, %v), want (%d, true)", key, value, ok, i)
					return
				}
				if got, value, ok := tree.LowerBound(key); !ok || got != keys[i] || value != i {
					t.Errorf("LowerBound() = (%d, %d, %v), want (%d, %d, true)", got, value, ok, keys[i], i)
					return
				}
				var count int
				for range tree.From(key) {
					count++
					break
				}
				if count != 1 {
					t.Errorf("From(%d) yielded %d entries before break, want 1", key, count)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func Test_Tree_LookupAllocs(t *testing.T) {
	var tree, err = NewTree([]uint64{1, 3, 5, 7, 9}, []int{1, 3, 5, 7, 9})
	if err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(1000, func() {
		if _, ok := tree.Get(5); !ok {
			t.Fatal("Get(5) failed")
		}
		if _, _, ok := tree.LowerBound(6); !ok {
			t.Fatal("LowerBound(6) failed")
		}
	}); allocs != 0 {
		t.Fatalf("lookup allocations = %v, want 0", allocs)
	}
}

func Test_Tree_ReferenceValues(t *testing.T) {
	var values = [][]byte{{1}, nil}
	var tree, err = NewTree([]uint32{1, 2}, values)
	if err != nil {
		t.Fatal(err)
	}

	values[0][0] = 3
	values[0] = nil
	if got, ok := tree.Get(1); !ok || !slices.Equal(got, []byte{3}) {
		t.Fatalf("stored slice = %v, %t", got, ok)
	}
	if got, ok := tree.Get(2); !ok || got != nil {
		t.Fatalf("stored nil = %v, %t", got, ok)
	}
}

func FuzzTree(f *testing.F) {
	f.Add([]byte{0, 5, 1, 255}, uint64(4))
	f.Add(make([]byte, 1089), uint64(1087))
	f.Fuzz(func(t *testing.T, gaps []byte, query uint64) {
		var keys = make([]uint64, len(gaps))
		var next uint64
		for i, gap := range gaps {
			keys[i] = next
			next += uint64(gap) + 1
		}

		var tree, err = NewTree(keys, gaps)
		if err != nil {
			t.Fatal(err)
		}

		query %= next + 1
		var rank, exact = slices.BinarySearch(keys, query)
		if value, ok := tree.Get(query); ok != exact || (ok && value != gaps[rank]) || (!ok && value != 0) {
			t.Fatalf("Get(%d) = %d, %t at rank %d", query, value, ok, rank)
		}

		var key, value, found = tree.LowerBound(query)
		if rank == len(keys) {
			if found || key != 0 || value != 0 {
				t.Fatalf("unexpected lower bound for %d", query)
			}
			return
		}
		if !found || key != keys[rank] || value != gaps[rank] {
			t.Fatalf("LowerBound(%d) = %d, %d, %t at rank %d", query, key, value, found, rank)
		}
	})
}
