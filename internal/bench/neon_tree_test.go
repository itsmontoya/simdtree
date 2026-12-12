package bench

import "github.com/itsmontoya/simdtree"

func newNEONTree[K key](keys []K, width int) (n *neonTree[K], err error) {
	var t *simdtree.Tree[K]
	if t, err = simdtree.NewTree(keys, width); err != nil {
		return nil, err
	}

	return (*neonTree[K])(t), nil
}

type neonTree[K key] simdtree.Tree[K]

func (n *neonTree[K]) lowerBound(query K) (value K, ok bool) {
	return (*simdtree.Tree[K])(n).LowerBound(query)
}

func (n *neonTree[K]) footprint() (f footprint) {
	return (*scalarTree[K])(n).footprint()
}
