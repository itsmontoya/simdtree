package simdtree_test

import (
	"testing"

	"github.com/itsmontoya/simdtree"
	"github.com/itsmontoya/simdtree/immutable"
)

func Test_NewTree(t *testing.T) {
	type id uint32
	var tree *simdtree.Tree[id]
	var err error
	if tree, err = simdtree.NewTree([]id{1, 3, 5}, 2); err != nil {
		t.Fatal(err)
	}

	var index *immutable.Tree[id] = tree
	var stats simdtree.Stats = index.Stats()
	if stats.UsedLanes != 3 || !tree.Contains(3) {
		t.Fatalf("unexpected index with stats %+v", stats)
	}
	if _, err = simdtree.NewTree[id](nil, 0); err != simdtree.ErrInvalidWidth {
		t.Fatalf("invalid width returned %v", err)
	}
	if _, err = simdtree.NewTree([]id{2, 1}, 2); err != simdtree.ErrUnsortedKeys {
		t.Fatalf("unsorted keys returned %v", err)
	}
	if simdtree.ErrTreeTooLarge != immutable.ErrTreeTooLarge {
		t.Fatal("tree size errors differ")
	}
}
