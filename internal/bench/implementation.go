package bench

type implementation[K key] struct {
	name  string
	build func([]K) (index[K], error)
}

type index[K key] interface {
	lowerBound(K) (K, bool)
	footprint() footprint
}

type batchIndex[K key] interface {
	lookupBatch(queries, values []K, found []bool)
}

type scanIndex[K key] interface {
	scan(start K, dst []K) (count int)
}
