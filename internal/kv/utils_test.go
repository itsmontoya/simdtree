package kv

import (
	"slices"

	"github.com/dmitrydikun/bptree"
)

func makeSplitLookup[K benchmarkKey, V benchmarkValue](keys []K, values []V) (lookup benchmarkLookup[K, V], err error) {
	var tree *Tree[K, V]
	if tree, err = NewTree(keys, values); err != nil {
		return nil, err
	}

	return tree.Get, nil
}

func makeInlineLookup[K benchmarkKey, V benchmarkValue](keys []K, values []V) (lookup benchmarkLookup[K, V], err error) {
	type entry struct {
		key   K
		value V
	}

	var entries = make([]entry, len(keys))
	walkLayout(len(entries), func(index, rank, count int) {
		for i := range count {
			entries[index+i] = entry{key: keys[rank+i], value: values[rank+i]}
		}
	})

	var nodes = nodeCount(len(entries))
	return func(query K) (value V, ok bool) {
		for n := 0; n < nodes; {
			var base = n * nodeWidth
			var row = entries[base:min(base+nodeWidth, len(entries))]
			var low, high = 0, len(row)
			for low < high {
				var mid = (low + high) / 2
				switch {
				case row[mid].key < query:
					low = mid + 1
				default:
					high = mid
				}
			}

			if low < len(row) && row[low].key == query {
				return row[low].value, true
			}
			n = firstChild(n) + low
		}

		return value, false
	}, nil
}

func makeIndirectLookup[K benchmarkKey, V benchmarkValue](keys []K, values []V) (lookup benchmarkLookup[K, V], err error) {
	var backing = slices.Clone(values)
	var pointers = make([]*V, len(backing))
	for i := range pointers {
		pointers[i] = &backing[i]
	}

	var tree *Tree[K, *V]
	if tree, err = NewTree(keys, pointers); err != nil {
		return nil, err
	}

	return func(query K) (value V, ok bool) {
		if ptr, found := tree.Get(query); found {
			return *ptr, true
		}
		return value, false
	}, nil
}

func makeMapLookup[K benchmarkKey, V benchmarkValue](keys []K, values []V) (lookup benchmarkLookup[K, V], err error) {
	var entries = make(map[K]V, len(keys))
	for i, key := range keys {
		entries[key] = values[i]
	}

	return func(query K) (value V, ok bool) {
		value, ok = entries[query]
		return value, ok
	}, nil
}

func makeBPlusLookup[K benchmarkKey, V benchmarkValue](keys []K, values []V) (lookup benchmarkLookup[K, V], err error) {
	var tree = bptree.NewBPTree[K](64)
	for i, key := range keys {
		tree.Insert(key, values[i])
	}

	return func(query K) (value V, ok bool) {
		if boxed, found := tree.Find(query); found {
			return boxed.(V), true
		}
		return value, false
	}, nil
}

func makeSortedLookup[K benchmarkKey, V benchmarkValue](keys []K, values []V) (lookup benchmarkLookup[K, V], err error) {
	var sortedKeys = slices.Clone(keys)
	var sortedValues = slices.Clone(values)
	return func(query K) (value V, ok bool) {
		if index, found := slices.BinarySearch(sortedKeys, query); found {
			return sortedValues[index], true
		}
		return value, false
	}, nil
}
