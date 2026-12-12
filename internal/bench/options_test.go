package bench

import (
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var (
	sizesFlag         = flag.String("sizes", "1000", "comma-separated positive key counts")
	distributionsFlag = flag.String("distributions", "uniform", "sequential,uniform,clustered,sparse,skewed")
	patternsFlag      = flag.String("patterns", "mixed", "hit,miss,outside,mixed,sequential,hot,zipf")
	modesFlag         = flag.String("modes", "point", "point,chained,latency,batch,parallel,scan-short,scan-long,build")
	queriesFlag       = flag.Int("queries", 4096, "power-of-two length of the deterministic query trace")
	seedFlag          = flag.Uint64("seed", 20261212, "data set and query seed")
	batchFlag         = flag.Int("batch", 32, "power-of-two queries per batch, at most -queries")
	workersFlag       = flag.Int("workers", 0, "parallel worker count; 0 uses GOMAXPROCS")
)

func makeOptions() (o options, err error) {
	o.queries = *queriesFlag
	o.seed = *seedFlag
	o.batch = *batchFlag
	o.workers = *workersFlag

	if !isPowerOfTwo(o.queries) {
		return o, fmt.Errorf("queries must be a positive power of two")
	}
	if o.workers < 0 {
		return o, fmt.Errorf("workers must be nonnegative")
	}

	if o.modes, err = parseChoices(*modesFlag, "modes", []string{
		"point", "chained", "latency", "batch", "parallel", "scan-short", "scan-long", "build",
	}); err != nil {
		return o, err
	}
	if slices.Contains(o.modes, "batch") && (!isPowerOfTwo(o.batch) || o.batch > o.queries) {
		return o, fmt.Errorf("batch must be a positive power of two no larger than queries")
	}

	if o.distributions, err = parseChoices(*distributionsFlag, "distributions", []distribution{
		sequential, uniform, clustered, sparse, skewed,
	}); err != nil {
		return o, err
	}
	if o.patterns, err = parseChoices(*patternsFlag, "patterns", []pattern{
		hit, miss, outside, mixed, ascending, hot, zipfian,
	}); err != nil {
		return o, err
	}

	for _, raw := range strings.Split(*sizesFlag, ",") {
		var n int
		if n, err = strconv.Atoi(strings.TrimSpace(raw)); err != nil || n < 1 {
			return o, fmt.Errorf("invalid key count %q", raw)
		}
		o.sizes = append(o.sizes, n)
	}

	return o, nil
}

type options struct {
	sizes         []int
	distributions []distribution
	patterns      []pattern
	modes         []string
	queries       int
	seed          uint64
	batch         int
	workers       int
}
