package bench

import (
	"fmt"
	"math/rand/v2"
	"slices"
)

type distribution string

const (
	sequential distribution = "sequential"
	uniform    distribution = "uniform"
	clustered  distribution = "clustered"
	sparse     distribution = "sparse"
	skewed     distribution = "skewed"
)

type pattern string

const (
	hit       pattern = "hit"
	miss      pattern = "miss"
	outside   pattern = "outside"
	mixed     pattern = "mixed"
	ascending pattern = "sequential"
	hot       pattern = "hot"
	zipfian   pattern = "zipf"
)

type expectation[K key] struct {
	value K
	ok    bool
	exact bool
}

func makeWorkload[K key](keys []K, count int, access pattern, seed uint64) (w workload[K], err error) {
	if count < 1 {
		return w, fmt.Errorf("query count must be positive")
	}

	w.queries = make([]K, count)
	if err = w.fillQueries(keys, access, seededRand(seed)); err != nil {
		return w, err
	}

	w.setExpectations(keys)
	return w, nil
}

type workload[K key] struct {
	queries  []K
	expected []expectation[K]
	missKind string
}

func (w *workload[K]) validate(lookup func(K) (K, bool)) (err error) {
	for i, query := range w.queries {
		var value, ok = lookup(query)
		var want = w.expected[i]
		if ok != want.ok || (ok && value != want.value) {
			return fmt.Errorf("query %d (%d): got (%d, %t), want (%d, %t)",
				i, query, value, ok, want.value, want.ok)
		}
	}

	return nil
}

func (w *workload[K]) setExpectations(keys []K) {
	w.expected = make([]expectation[K], len(w.queries))
	for i, query := range w.queries {
		var rank, exact = slices.BinarySearch(keys, query)
		if rank < len(keys) {
			w.expected[i] = expectation[K]{value: keys[rank], ok: true, exact: exact}
		}
	}
}

func (w *workload[K]) fillQueries(keys []K, access pattern, rng *rand.Rand) (err error) {
	switch access {
	case hit, ascending, hot, zipfian:
		if len(keys) == 0 {
			return fmt.Errorf("%s queries require at least one key", access)
		}
		fillHits(w.queries, keys, access, rng)
	case miss, outside, mixed:
		if access == mixed && len(keys) == 0 {
			return fmt.Errorf("mixed queries require at least one key")
		}
		if w.missKind, err = fillMisses(w.queries, keys, access, rng); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown lookup pattern %q", access)
	}

	return nil
}
