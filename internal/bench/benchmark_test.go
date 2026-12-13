package bench

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

var benchmarkChecksum uint64

func BenchmarkSearch(b *testing.B) {
	var o, err = makeOptions()
	if err != nil {
		b.Fatal(err)
	}

	b.Run("key=uint32", func(b *testing.B) {
		var r = runner[uint32]{options: o, implementations: searchImplementations[uint32]()}
		r.run(b)
	})
	b.Run("key=uint64", func(b *testing.B) {
		var r = runner[uint64]{options: o, implementations: searchImplementations[uint64]()}
		r.run(b)
	})
}

type runner[K key] struct {
	options         options
	implementations []implementation[K]
}

func (r *runner[K]) run(b *testing.B) {
	for _, n := range r.options.sizes {
		b.Run(fmt.Sprintf("keys=%d", n), func(b *testing.B) {
			for _, dist := range r.options.distributions {
				b.Run("dist="+string(dist), func(b *testing.B) {
					var start = time.Now()
					var keys, err = makeKeys[K](n, dist, r.options.seed)
					if err != nil {
						b.Fatal(err)
					}

					r.runModes(b, keys, time.Since(start))
				})
			}
		})
	}
}

func (r *runner[K]) runModes(b *testing.B, keys []K, generation time.Duration) {
	for _, mode := range r.options.modes {
		b.Run("mode="+mode, func(b *testing.B) {
			switch mode {
			case "build", "scan-short", "scan-long":
				for _, impl := range r.implementations {
					b.Run("impl="+impl.name, func(b *testing.B) {
						switch mode {
						case "build":
							r.build(b, impl, keys)
						case "scan-short":
							r.scan(b, impl, keys, min(16, len(keys)))
						case "scan-long":
							r.scan(b, impl, keys, min(1024, len(keys)))
						}

						b.ReportMetric(float64(generation.Nanoseconds()), "dataset-ns")
					})
				}
			default:
				r.runQueries(b, keys, mode, generation)
			}
		})
	}
}

func (r *runner[K]) runQueries(b *testing.B, keys []K, mode string, generation time.Duration) {
	for _, access := range r.options.patterns {
		b.Run("access="+string(access), func(b *testing.B) {
			var start = time.Now()
			var w, err = makeWorkload(keys, r.options.queries, access, r.options.seed^0xbb67ae8584caa73b)
			if err != nil {
				b.Fatal(err)
			}

			var queryGeneration = time.Since(start)
			var variants = r.implementations
			if mode == "batch" {
				variants = append(slices.Clip(variants), batchImplementations[K]()...)
			}
			var missLabel = ""
			if w.missKind != "" {
				missLabel = "/miss=" + w.missKind
			}

			for _, impl := range variants {
				b.Run("impl="+impl.name+missLabel, func(b *testing.B) {
					r.measureQueries(b, mode, impl, keys, w)
					reportQuerySetup(b, w, generation, queryGeneration)
				})
			}

			if mode == "point" {
				b.Run("impl=stdlib-direct"+missLabel, func(b *testing.B) {
					r.pointStandard(b, keys, w)
					reportQuerySetup(b, w, generation, queryGeneration)
				})
			}
		})
	}
}

func (r *runner[K]) measureQueries(b *testing.B, mode string, impl implementation[K], keys []K, w workload[K]) {
	var idx, err = impl.build(keys)
	if err != nil {
		b.Fatal(err)
	}
	if err = w.validate(idx.lowerBound); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	switch mode {
	case "point":
		r.point(b, idx, w.queries)
	case "chained":
		r.chained(b, idx, w)
	case "latency":
		r.latency(b, idx, w.queries)
	case "batch":
		r.batch(b, idx, w)
	case "parallel":
		r.parallel(b, idx, w.queries)
	}

	reportFootprint(b, idx.footprint(), len(keys))
}

func (r *runner[K]) point(b *testing.B, idx index[K], queries []K) {
	var (
		pos      int
		mask     = len(queries) - 1
		checksum uint64
	)

	for b.Loop() {
		var value, ok = idx.lowerBound(queries[pos&mask])
		checksum += uint64(resultKey(value, ok))
		pos++
	}

	benchmarkChecksum = checksum
	reportLookups(b, uint64(b.N))
}

func (r *runner[K]) pointStandard(b *testing.B, keys []K, w workload[K]) {
	var idx = newSorted(keys)
	if err := w.validate(idx.lowerBound); err != nil {
		b.Fatal(err)
	}

	var (
		pos      int
		mask     = len(w.queries) - 1
		checksum uint64
	)

	b.ReportAllocs()
	for b.Loop() {
		var rank, _ = slices.BinarySearch(idx.keys, w.queries[pos&mask])
		var value K
		var ok = rank < len(idx.keys)
		if ok {
			value = idx.keys[rank]
		}

		checksum += uint64(resultKey(value, ok))
		pos++
	}

	benchmarkChecksum = checksum
	reportLookups(b, uint64(b.N))
	reportFootprint(b, idx.footprint(), len(keys))
}

func (r *runner[K]) chained(b *testing.B, idx index[K], w workload[K]) {
	var (
		encoded = make([]K, len(w.queries))
		mask    = len(encoded) - 1
		initial = w.expected[mask]
		prior   = resultKey(initial.value, initial.ok)
		pos     int
	)

	for i, query := range w.queries {
		var predecessor = w.expected[(i-1)&mask]
		encoded[i] = query ^ resultKey(predecessor.value, predecessor.ok)
	}

	for b.Loop() {
		var value, ok = idx.lowerBound(encoded[pos&mask] ^ prior)
		prior = resultKey(value, ok)
		pos++
	}

	var last = w.expected[(pos-1)&mask]
	if prior != resultKey(last.value, last.ok) {
		b.Fatal("lookup chain ended with the wrong result")
	}

	benchmarkChecksum = uint64(prior)
	reportLookups(b, uint64(b.N))
}

func (r *runner[K]) latency(b *testing.B, idx index[K], queries []K) {
	const sampleLimit = 16384
	var (
		samples  = make([]int64, sampleLimit)
		pos      int
		mask     = len(queries) - 1
		checksum uint64
	)

	for b.Loop() {
		var start = time.Now()
		var value, ok = idx.lowerBound(queries[pos&mask])
		samples[pos&(sampleLimit-1)] = time.Since(start).Nanoseconds()
		checksum += uint64(resultKey(value, ok))
		pos++
	}

	benchmarkChecksum = checksum
	samples = samples[:min(pos, sampleLimit)]
	slices.Sort(samples)
	b.ReportMetric(0, "ns/op")
	b.ReportMetric(float64(len(samples)), "latency-samples")
	b.ReportMetric(float64(percentile(samples, 50)), "p50-clock-ns")
	b.ReportMetric(float64(percentile(samples, 95)), "p95-clock-ns")
	b.ReportMetric(float64(percentile(samples, 99)), "p99-clock-ns")
	b.ReportMetric(float64(timerMedian()), "timer-p50-ns")
}

func (r *runner[K]) batch(b *testing.B, idx index[K], w workload[K]) {
	var (
		size   = r.options.batch
		values = make([]K, size)
		found  = make([]bool, size)
		lookup = batchLookup(idx)
	)

	if err := validateBatches(w, values, found, lookup); err != nil {
		b.Fatal(err)
	}

	var (
		pos      int
		mask     = len(w.queries) - 1
		checksum uint64
	)

	for b.Loop() {
		var start = pos & mask
		lookup(w.queries[start:start+size], values, found)
		for i, value := range values {
			checksum += uint64(resultKey(value, found[i]))
		}

		pos += size
	}

	benchmarkChecksum = checksum
	var lookups = uint64(b.N) * uint64(size)
	reportLookups(b, lookups)
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(lookups), "ns/query")
	b.ReportMetric(float64(size), "queries/batch")
}

func (r *runner[K]) parallel(b *testing.B, idx index[K], queries []K) {
	var workers = r.options.workers
	if workers == 0 {
		workers = runtime.GOMAXPROCS(0)
	}

	var (
		start = make(chan struct{})
		mask  = len(queries) - 1
		n     = b.N
		sums  = make([]uint64, workers)
		ready sync.WaitGroup
		done  sync.WaitGroup
	)

	ready.Add(workers)
	done.Add(workers)
	for worker := range workers {
		go func() {
			defer done.Done()
			var sum uint64
			ready.Done()
			<-start
			for i := worker; i < n; i += workers {
				var value, ok = idx.lowerBound(queries[i&mask])
				sum += uint64(resultKey(value, ok))
			}

			sums[worker] = sum
		}()
	}

	ready.Wait()
	b.ResetTimer()
	close(start)
	done.Wait()
	b.StopTimer()

	var checksum uint64
	for _, sum := range sums {
		checksum += sum
	}

	benchmarkChecksum = checksum
	reportLookups(b, uint64(n))
	b.ReportMetric(float64(workers), "workers")
}

func (r *runner[K]) build(b *testing.B, impl implementation[K], keys []K) {
	var (
		idx index[K]
		err error
	)

	b.ReportAllocs()
	for b.Loop() {
		if idx, err = impl.build(keys); err != nil {
			b.Fatal(err)
		}
	}

	reportFootprint(b, idx.footprint(), len(keys))
	runtime.KeepAlive(idx)
}

func (r *runner[K]) scan(b *testing.B, impl implementation[K], keys []K, length int) {
	var idx, err = impl.build(keys)
	if err != nil {
		b.Fatal(err)
	}

	var scanner, ok = idx.(scanIndex[K])
	if !ok {
		b.Skip("scan unavailable")
	}

	r.measureScan(b, scanner, keys, length)
	reportFootprint(b, idx.footprint(), len(keys))
}

func (r *runner[K]) measureScan(b *testing.B, scanner scanIndex[K], keys []K, length int) {
	var (
		starts   = make([]K, r.options.queries)
		buf      = make([]K, length)
		rng      = seededRand(r.options.seed ^ 0x3c6ef372fe94f82b)
		pos      int
		mask     = len(starts) - 1
		checksum uint64
	)

	for i := range starts {
		var rank = rng.IntN(len(keys) - length + 1)
		starts[i] = keys[rank]
		var n = scanner.scan(starts[i], buf)
		if n != length || !slices.Equal(buf, keys[rank:rank+length]) {
			b.Fatalf("incorrect %d-key scan at rank %d", length, rank)
		}
	}

	b.ReportAllocs()
	for b.Loop() {
		var n = scanner.scan(starts[pos&mask], buf)
		checksum += uint64(buf[0]) + uint64(buf[n-1])
		pos++
	}

	benchmarkChecksum = checksum
	b.ReportMetric(float64(length), "keys/scan")
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/(float64(b.N)*float64(length)), "ns/key")
}
