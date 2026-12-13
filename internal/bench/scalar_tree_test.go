package bench

import (
	"unsafe"

	"github.com/itsmontoya/simdtree"
)

func newScalarTree[K key](keys []K, width int) (s *scalarTree[K], err error) {
	var t *simdtree.Tree[K]
	if t, err = simdtree.NewTree(keys, width); err != nil {
		return nil, err
	}

	return (*scalarTree[K])(t), nil
}

type scalarTree[K key] simdtree.Tree[K]

func (s *scalarTree[K]) lowerBound(query K) (value K, ok bool) {
	return (*simdtree.Tree[K])(s).LowerBoundScalar(query)
}

func (s *scalarTree[K]) footprint() (f footprint) {
	var stats = (*simdtree.Tree[K])(s).Stats()
	var item K
	return footprint{
		bytes:       stats.RetainedBytes,
		strideBytes: stats.NodeWidth * int(unsafe.Sizeof(item)),
		depth:       stats.Depth,
		usedLanes:   uint64(stats.UsedLanes),
		storedLanes: uint64(stats.StoredLanes),
	}
}
