package bench

import "github.com/itsmontoya/simdtree"

func newNativeTree[K key](keys []K, width int) (n *nativeTree[K], err error) {
	var t *simdtree.Tree[K]
	if t, err = simdtree.NewTree(keys, width); err != nil {
		return nil, err
	}

	return (*nativeTree[K])(t), nil
}

type nativeTree[K key] simdtree.Tree[K]

func (n *nativeTree[K]) lowerBound(query K) (value K, ok bool) {
	return (*simdtree.Tree[K])(n).LowerBound(query)
}

func (n *nativeTree[K]) footprint() (f footprint) {
	return (*scalarTree[K])(n).footprint()
}

func (n *nativeTree[K]) scan(start K, dst []K) (count int) {
	return (*simdtree.Tree[K])(n).Scan(start, dst)
}
