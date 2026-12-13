package simdtree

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
