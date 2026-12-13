package immutable

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"unsafe"

	"github.com/itsmontoya/simdtree/internal/node"
)

func Test_Tree_From(t *testing.T) {
	t.Run("uint32", checkIteration[uint32])
	t.Run("uint64", checkIteration[uint64])
}

func checkIteration[K Key](t *testing.T) {
	var empty Tree[K]
	if len(slices.Collect(empty.All())) != 0 {
		t.Fatal("zero tree yielded keys")
	}
	var maximum = ^K(0)
	for _, n := range []int{0, 1, 15, 17, 89, 273, 1003} {
		var keys = make([]K, n)
		for i := range keys {
			keys[i] = K(i * 3)
		}

		if n > 0 {
			keys[n-1] = maximum
		}
		for _, width := range []int{1, 2, 7, 16, 128} {
			var tree, err = NewTree(keys, width)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(slices.Collect(tree.All()), keys) {
				t.Fatalf("length %d width %d: incorrect full traversal", n, width)
			}
			for _, start := range []K{0, 1, 3, 6, 18, 255, maximum - 1, maximum} {
				var rank, _ = slices.BinarySearch(keys, start)
				var buf [17]K
				var copied = tree.Scan(start, buf[:])
				if !slices.Equal(buf[:copied], keys[rank:min(rank+len(buf), n)]) || tree.Scan(start, nil) != 0 {
					t.Fatalf("length %d width %d start %d: incorrect scan", n, width, start)
				}
				var seq = tree.From(start)
				var count int
				for key := range seq {
					if rank+count >= n || key != keys[rank+count] {
						t.Fatalf("length %d width %d start %d unexpected key %d", n, width, start, key)
					}
					count++
					if count == 5 {
						break
					}
				}

				if count != min(n-rank, 5) || !slices.Equal(slices.Collect(seq), keys[rank:]) {
					t.Fatalf("length %d width %d start %d: incorrect suffix", n, width, start)
				}
			}
		}
	}
}

func TestNewTree(t *testing.T) {
	var cases = []struct {
		name  string
		keys  []uint32
		width int
		want  error
	}{
		{name: "negative width", width: -1, want: ErrInvalidWidth},
		{name: "zero width", want: ErrInvalidWidth},
		{name: "wide node", width: 129, want: ErrInvalidWidth},
		{name: "duplicate", keys: []uint32{0, 0}, width: 2, want: ErrUnsortedKeys},
		{name: "descending", keys: []uint32{1, 3, 2}, width: 2, want: ErrUnsortedKeys},
		{name: "empty", width: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var idx, err = NewTree(tc.keys, tc.width)
			if err != tc.want {
				t.Fatalf("NewTree error = %v, want %v", err, tc.want)
			}
			if err == nil && idx.Len() != 0 {
				t.Fatalf("empty tree length = %d", idx.Len())
			}
		})
	}
}

func Test_treeNodes(t *testing.T) {
	var largest = math.MaxInt / 8
	var nodes, err = treeNodes[uint64](largest, 1)
	if err != nil || nodes != largest {
		t.Fatalf("treeNodes = (%d, %v), want (%d, nil)", nodes, err, largest)
	}
	if _, err = treeNodes[uint64](largest, 128); err != ErrTreeTooLarge {
		t.Fatalf("treeNodes with padding error = %v, want %v", err, ErrTreeTooLarge)
	}
	if _, err = treeNodes[uint64](largest+1, 1); err != ErrTreeTooLarge {
		t.Fatalf("treeNodes too large error = %v, want %v", err, ErrTreeTooLarge)
	}
}

func Test_Tree_Stats(t *testing.T) {
	var keys = []uint32{0, 1, 2, 3, 4, 5, 6}
	var idx, err = NewTree(keys, 2)
	if err != nil {
		t.Fatal(err)
	}

	var want = Stats{
		Nodes:         4,
		Depth:         2,
		NodeWidth:     2,
		UsedLanes:     7,
		StoredLanes:   8,
		RetainedBytes: uint64(unsafe.Sizeof(*idx)) + 32,
	}
	if got := idx.Stats(); got != want {
		t.Fatalf("Stats = %+v, want %+v", got, want)
	}

	// The root separators partition three lower nodes with the last node partial.
	var layout = []uint32{2, 5, 0, 1, 3, 4, 6, math.MaxUint32}
	if !slices.Equal(idx.keys, layout) {
		t.Fatalf("layout = %v, want %v", idx.keys, layout)
	}

	clear(keys)
	if !idx.Contains(6) || idx.Contains(math.MaxUint32) {
		t.Fatal("lookup lost ownership or returned padding as a key")
	}
}

func Test_Tree_LowerBound(t *testing.T) {
	type narrow uint32
	type wide uint64

	t.Run("uint32", checkTreeShapes[narrow])
	t.Run("uint64", checkTreeShapes[wide])
}

func Test_Tree_AllWidths(t *testing.T) {
	t.Run("uint32", checkTreeWidths[uint32])
	t.Run("uint64", checkTreeWidths[uint64])
}

func Test_Tree_Zero(t *testing.T) {
	var idx Tree[uint32]
	checkTreeQuery(t, &idx, nil, 0)
	checkTreeQuery(t, &idx, nil, math.MaxUint32)
	if stats := idx.Stats(); stats.Depth != 0 || stats.Nodes != 0 || stats.StoredLanes != 0 {
		t.Fatalf("zero tree Stats = %+v", stats)
	}
}

func Test_Tree_ConcurrentReads(t *testing.T) {
	var keys = []uint64{0, 10, 20, 30, 40, 50, 1 << 63, math.MaxUint64}
	var idx, err = NewTree(keys, 3)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				var value, ok = idx.LowerBound(21)
				if value != 30 || !ok || !idx.Contains(math.MaxUint64) {
					t.Errorf("concurrent lookup = (%d, %t)", value, ok)
					return
				}
			}
		}()
	}

	wg.Wait()
}

func Test_Tree_LookupAllocations(t *testing.T) {
	t.Run("uint32", checkTreeAllocs[uint32])
	t.Run("uint64", checkTreeAllocs[uint64])
}

func FuzzTree32(f *testing.F) {
	fuzzTree[uint32](f)
}

func FuzzTree64(f *testing.F) {
	fuzzTree[uint64](f)
}

func checkTreeShapes[K Key](t *testing.T) {
	var rng = rand.New(rand.NewPCG(239, 431))
	var maximum = ^K(0)
	var highBit = maximum/2 + 1
	for _, width := range []int{1, 2, 3, 4, 7, 8, 15, 16, 31, 32, 63, 64, 128} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var twoLevels = width * (width + 2)
			for _, n := range []int{0, 1, width, width + 1, twoLevels - 1, twoLevels, twoLevels + 1, 1139} {
				var keys = make([]K, n)
				for i := range keys {
					keys[i] = K(rng.Uint64())
				}

				if n >= 4 {
					keys[0], keys[1], keys[2], keys[3] = 0, highBit-1, highBit, maximum
				}
				slices.Sort(keys)
				keys = slices.Compact(keys)
				checkTreeKeys(t, keys, width, rng)
			}
		})
	}
}

func checkTreeWidths[K Key](t *testing.T) {
	var keys [2 * node.MaxWidth]K
	for i := range keys {
		keys[i] = ^K(0)/2 - node.MaxWidth + K(2*i)
	}

	keys[len(keys)-1] = ^K(0)
	for width := 1; width <= node.MaxWidth; width++ {
		for tail := 1; tail <= width; tail++ {
			var live = keys[:width+tail]
			var idx, err = NewTree(live, width)
			if err != nil {
				t.Fatal(err)
			}
			for _, query := range [...]K{
				0, live[0], live[tail-1], live[tail-1] + 1, live[len(live)-1], live[len(live)-1] + 1, ^K(0),
			} {
				checkTreeQuery(t, idx, live, query)
			}
		}
	}
}

func checkTreeKeys[K Key](t *testing.T, keys []K, width int, rng *rand.Rand) {
	t.Helper()

	var idx, err = NewTree(keys, width)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Len() != len(keys) {
		t.Fatalf("Len = %d, want %d", idx.Len(), len(keys))
	}

	for _, key := range keys {
		checkTreeQuery(t, idx, keys, key)
		checkTreeQuery(t, idx, keys, key-1)
		checkTreeQuery(t, idx, keys, key+1)
		checkTreeQuery(t, idx, keys, K(rng.Uint64()))
	}

	checkTreeQuery(t, idx, keys, 0)
	checkTreeQuery(t, idx, keys, ^K(0))
}

func checkTreeQuery[K Key](t *testing.T, idx *Tree[K], sorted []K, query K) {
	t.Helper()

	var rank, exact = slices.BinarySearch(sorted, query)
	var want K
	var found = rank < len(sorted)
	if found {
		want = sorted[rank]
	}
	if value, ok := idx.LowerBound(query); value != want || ok != found {
		t.Fatalf("lower bound(%d) = (%d, %t), want (%d, %t), width %d, length %d",
			query, value, ok, want, found, idx.width, len(sorted))
	}
	if value, ok := idx.LowerBoundScalar(query); value != want || ok != found {
		t.Fatalf("scalar lower bound(%d) = (%d, %t), want (%d, %t), width %d, length %d",
			query, value, ok, want, found, idx.width, len(sorted))
	}
	if got := idx.Contains(query); got != exact {
		t.Fatalf("contains(%d) = %t, want %t", query, got, exact)
	}
}

func checkTreeAllocs[K Key](t *testing.T) {
	var idx, err = NewTree([]K{0, 2, 4, 6, 8, 10, 12, 14, 16}, 8)
	if err != nil {
		t.Fatal(err)
	}
	var (
		value K
		found bool
		exact bool
	)

	var allocs = testing.AllocsPerRun(1000, func() {
		value, found = idx.LowerBound(7)
		exact = idx.Contains(8)
	})
	if allocs != 0 || value != 8 || !found || !exact {
		t.Fatalf("lookup = (%d, %t, %t), allocations = %g", value, found, exact, allocs)
	}
}

func fuzzTree[K Key](f *testing.F) {
	f.Add([]byte{}, uint8(1), uint64(0))
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 128, 255, 255, 255, 255, 255, 255, 255, 255}, uint8(2), uint64(1<<63))
	f.Fuzz(func(t *testing.T, data []byte, widthByte uint8, query uint64) {
		var word K
		var size = int(unsafe.Sizeof(word))
		var keys = make([]K, min(len(data)/size, 1024))
		for i := range keys {
			var offset = i * size
			switch size {
			case 4:
				keys[i] = K(binary.LittleEndian.Uint32(data[offset:]))
			default:
				keys[i] = K(binary.LittleEndian.Uint64(data[offset:]))
			}
		}

		slices.Sort(keys)
		keys = slices.Compact(keys)
		var idx, err = NewTree(keys, int(widthByte)%node.MaxWidth+1)
		if err != nil {
			t.Fatal(err)
		}
		checkTreeQuery(t, idx, keys, K(query))
		for _, key := range keys {
			checkTreeQuery(t, idx, keys, key)
		}
	})
}
