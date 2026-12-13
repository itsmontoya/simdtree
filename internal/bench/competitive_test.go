package bench

import (
	"fmt"
	"runtime"
	"slices"
	"testing"

	"github.com/itsmontoya/simdtree/internal/avx"
	"github.com/itsmontoya/simdtree/internal/neon"
)

func BenchmarkCompetitive(b *testing.B) {
	var o, err = makeOptions()
	if err != nil {
		b.Fatal(err)
	}
	if slices.Contains(o.modes, "batch") {
		b.Fatal("competitive benchmarks do not support batch mode")
	}

	b.Run("key=uint32", func(b *testing.B) {
		var r competitive[uint32]
		r.options = o
		r.run(b)
	})
	b.Run("key=uint64", func(b *testing.B) {
		var r competitive[uint64]
		r.options = o
		r.run(b)
	})
}

type competitive[K uint32 | uint64] struct {
	runner[K]
}

func (r *competitive[K]) run(b *testing.B) {
	for _, n := range r.options.sizes {
		b.Run(fmt.Sprintf("keys=%d", n), func(b *testing.B) {
			for _, dist := range r.options.distributions {
				b.Run("dist="+string(dist), func(b *testing.B) {
					var keys, err = makeKeys[K](n, dist, r.options.seed)
					if err != nil {
						b.Fatal(err)
					}

					r.compare(b, keys)
				})
			}
		})
	}
}

func (r *competitive[K]) compare(b *testing.B, keys []K) {
	r.benchmark(b, keys, "map", makeMapCompetitor[K])
	r.benchmark(b, keys, "mutable-w32", makeMutableCompetitor[K])
	r.benchmark(b, keys, "google", makeBTreeCompetitor[K])
	r.benchmark(b, keys, "bplus", makeBPlusCompetitor[K])
	for _, width := range []int{16, 32} {
		r.benchmark(b, keys, fmt.Sprintf("scalar-w%d", width), func(keys []K) (competitor[K], error) {
			return makeTreeCompetitor(keys, width, true)
		})

		var kernel = avx.Name[K](width)
		if neon.Available {
			kernel = "neon"
		}
		if kernel != "" {
			r.benchmark(b, keys, fmt.Sprintf("%s-w%d", kernel, width), func(keys []K) (competitor[K], error) {
				return makeTreeCompetitor(keys, width, false)
			})
		}
	}
}

func (r *competitive[K]) benchmark(b *testing.B, keys []K, name string, build func([]K) (competitor[K], error)) {
	b.Run("impl="+name, func(b *testing.B) {
		var modes = r.options.modes
		if slices.Contains(modes, "build") {
			b.Run("mode=build", func(b *testing.B) {
				r.measureBuild(b, keys, build)
			})
			if len(modes) == 1 {
				return
			}
		}

		// Construct once outside the timed leaves so -count repetitions,
		// access patterns and query modes all share the same immutable index.
		var idx, err = build(keys)
		if err != nil {
			b.Fatal(err)
		}

		var queries bool
		for _, mode := range modes {
			switch mode {
			case "build":
			case "scan-short", "scan-long":
				if idx.read == nil {
					continue
				}
				b.Run("op=scan/mode="+mode, func(b *testing.B) {
					var length = 16
					if mode == "scan-long" {
						length = 1024
					}
					r.measureScan(b, &idx, keys, min(length, len(keys)))
				})
			default:
				queries = true
			}
		}

		if !queries {
			if idx.read == nil {
				b.Skip("scan unavailable")
			}
			return
		}

		b.Run("op=membership", func(b *testing.B) {
			r.lookups(b, keys, competitor[K]{contains: idx.contains})
		})
		if idx.bound != nil {
			b.Run("op=lower", func(b *testing.B) {
				r.lookups(b, keys, idx)
			})
		}
	})
}

func (r *competitive[K]) lookups(b *testing.B, keys []K, idx competitor[K]) {
	for _, access := range r.options.patterns {
		var w, err = makeWorkload(keys, r.options.queries, access, r.options.seed^0xbb67ae8584caa73b)
		if err != nil {
			b.Fatal(err)
		}
		if idx.bound == nil {
			for i, query := range w.queries {
				w.expected[i].value = query
				w.expected[i].ok = w.expected[i].exact
			}
		}
		if err = w.validate(idx.lowerBound); err != nil {
			b.Fatal(err)
		}

		var suffix = "/access=" + string(access)
		if w.missKind != "" {
			suffix += "/miss=" + w.missKind
		}

		for _, mode := range r.options.modes {
			if mode == "build" || mode == "scan-short" || mode == "scan-long" {
				continue
			}
			b.Run("mode="+mode+suffix, func(b *testing.B) {
				b.ReportAllocs()
				switch mode {
				case "point":
					r.point(b, &idx, w.queries)
				case "chained":
					r.chained(b, &idx, w)
				case "parallel":
					r.parallel(b, &idx, w.queries)
				case "latency":
					r.latency(b, &idx, w.queries)
				}
			})
		}
	}
}

func (r *competitive[K]) measureBuild(b *testing.B, keys []K, build func([]K) (competitor[K], error)) {
	var (
		before, after runtime.MemStats
		idx           competitor[K]
		err           error
	)

	b.ReportAllocs()
	runtime.GC()
	runtime.ReadMemStats(&before)
	for b.Loop() {
		if idx, err = build(keys); err != nil {
			b.Fatal(err)
		}
	}

	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(keys)
	runtime.KeepAlive(idx)
	var retained = float64(after.HeapAlloc) - float64(before.HeapAlloc)
	b.ReportMetric(retained, "retained-bytes")
	b.ReportMetric(retained/float64(len(keys)), "retained-B/key")
}
