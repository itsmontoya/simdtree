package bench

import (
	"slices"
	"testing"
	"unsafe"
)

func Test_levelTree_layout(t *testing.T) {
	var keys = make([]uint32, 26)
	for i := range keys {
		keys[i] = uint32(i + 1)
	}

	var widths = []int{4, 2, 8}
	var tree, err = newLevelTree(keys, widths)
	if err != nil {
		t.Fatal(err)
	}
	var want = []treeLevel{
		{base: 0, width: 4, nodes: 1},
		{base: 4, width: 2, nodes: 5},
		{base: 14, width: 8, nodes: 2},
	}
	if !slices.Equal(tree.levels, want) {
		t.Fatalf("directory %v, want %v", tree.levels, want)
	}

	var last = tree.levels[2]
	var partial = tree.nodeKeys(last, 1)
	if len(partial) != 4 || &partial[0] != &tree.keys[22] || tree.nodeKeys(last, 2) != nil {
		t.Fatalf("final level has incorrect partial-node bounds: %v", partial)
	}
	var f = tree.footprint()
	var metadata = uint64(len(want)) * uint64(unsafe.Sizeof(treeLevel{}))
	var bytes = uint64(unsafe.Sizeof(*tree)) + metadata + uint64(len(keys))*4
	if f.depth != len(want) || f.directoryBytes != metadata || f.bytes != bytes ||
		f.usedLanes != uint64(len(keys)) || f.storedLanes != f.usedLanes {
		t.Fatalf("incorrect footprint: %+v", f)
	}

	keys[0], widths[0] = 100, 100
	if value, ok := tree.lowerBound(1); value != 1 || !ok {
		t.Fatalf("caller mutation changed lookup to (%d, %t)", value, ok)
	}
}

func Test_newLevelTree_rejectsInvalidInputs(t *testing.T) {
	var cases = []struct {
		name   string
		keys   []uint64
		widths []int
	}{
		{name: "empty schedule", keys: []uint64{1}},
		{name: "zero width", widths: []int{0}},
		{name: "negative width", widths: []int{1, -1}},
		{name: "oversized width", widths: []int{1, 129}},
		{name: "descending keys", keys: []uint64{2, 1}, widths: []int{16}},
		{name: "duplicate keys", keys: []uint64{1, 1}, widths: []int{16}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := newLevelTree(c.keys, c.widths); err == nil {
				t.Fatal("expected a construction error")
			}
		})
	}
}

func Test_levelTree_lowerBound(t *testing.T) {
	// A named uint64 exercises dispatch by lane size.
	type namedKey uint64
	t.Run("uint32", checkLevelTrees[uint32])
	t.Run("uint64", checkLevelTrees[namedKey])
}

func Test_levelTree_lookupAllocations(t *testing.T) {
	t.Run("uint32", checkLevelTreeAllocations[uint32])
	t.Run("uint64", checkLevelTreeAllocations[uint64])
}
