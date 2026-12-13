package bench

import (
	"math"
	"slices"
	"testing"
)

func Test_makeKeys(t *testing.T) {
	t.Run("uint32", testKeys[uint32])
	t.Run("uint64", testKeys[uint64])
}

func testKeys[K key](t *testing.T) {
	var distributions = []distribution{sequential, uniform, clustered, sparse, skewed}
	for _, dist := range distributions {
		t.Run(string(dist), func(t *testing.T) {
			for _, size := range []int{0, 1, 19, 1000} {
				var keys, err = makeKeys[K](size, dist, 17)
				if err != nil {
					t.Fatal(err)
				}
				if len(keys) != size {
					t.Fatalf("%s produced %d keys, want %d", dist, len(keys), size)
				}

				for i := 1; i < len(keys); i++ {
					if keys[i] <= keys[i-1] {
						t.Fatalf("%s keys %d and %d must be strictly increasing", dist, i-1, i)
					}
				}

				var repeated []K
				if repeated, err = makeKeys[K](size, dist, 17); err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(keys, repeated) {
					t.Fatal("same seed produced different data")
				}
				if size == 1000 {
					testDistribution(t, keys, dist)
				}
			}
		})
	}
}

func testDistribution[K key](t *testing.T, keys []K, dist distribution) {
	var maxKey = ^K(0)
	switch dist {
	case sequential:
		if keys[0] != 0 || uint64(keys[len(keys)-1]) != uint64(len(keys)-1) {
			t.Fatal("sequential data must be dense and start at zero")
		}
	case uniform:
		if keys[0] >= maxKey/2 || keys[len(keys)-1] <= maxKey/2 {
			t.Fatal("uniform data must exercise both sides of unsigned midpoint")
		}
	case clustered:
		var gap K
		for i := 1; i < len(keys); i++ {
			gap = max(gap, keys[i]-keys[i-1])
		}

		if gap <= maxKey/32 {
			t.Fatal("clustered data must contain wide gaps between clusters")
		}
	case sparse:
		var stride = maxKey / K(len(keys))
		for i := 1; i < len(keys); i++ {
			if keys[i]-keys[i-1] != stride {
				t.Fatal("sparse data must be evenly spaced")
			}
		}
	case skewed:
		var rank, _ = slices.BinarySearch(keys, maxKey/32)
		if rank != len(keys)-len(keys)/10 {
			t.Fatalf("got %d keys in the skewed region", rank)
		}
	}
}

func Test_makeWorkload(t *testing.T) {
	t.Run("uint32", testWorkload[uint32])
	t.Run("uint64", testWorkload[uint64])
}

func testWorkload[K key](t *testing.T) {
	var all = []struct {
		access   pattern
		exact    int
		missKind string
	}{
		{access: hit, exact: 256},
		{access: ascending, exact: 256},
		{access: hot, exact: 256},
		{access: zipfian, exact: 256},
		{access: miss, missKind: "gap"},
		{access: outside, missKind: "outside"},
		{access: mixed, exact: 128, missKind: "gap"},
	}

	var keys = []K{3, 9, ^K(0) / 2, ^K(0) - 4}
	for _, tt := range all {
		t.Run(string(tt.access), func(t *testing.T) {
			var w, err = makeWorkload(keys, 256, tt.access, 7)
			if err != nil {
				t.Fatal(err)
			}

			var exact int
			for i, query := range w.queries {
				var found = w.expected[i].exact
				switch {
				case found:
					exact++
				case tt.missKind == "gap" && (query <= keys[0] || query >= keys[len(keys)-1]):
					t.Fatalf("gap miss %d lies outside the data", query)
				case tt.missKind == "outside" && query >= keys[0] && query <= keys[len(keys)-1]:
					t.Fatalf("outside miss %d lies inside the data", query)
				}

				if tt.access == ascending && query != keys[i%len(keys)] {
					t.Fatalf("sequential query %d got %d", i, query)
				}
			}

			if exact != tt.exact || w.missKind != tt.missKind {
				t.Fatalf("got %d hits and %q misses, want %d hits and %q misses",
					exact, w.missKind, tt.exact, tt.missKind)
			}
			if err = w.validate(newSorted(keys).lowerBound); err != nil {
				t.Fatal(err)
			}

			var repeated workload[K]
			if repeated, err = makeWorkload(keys, 256, tt.access, 7); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(w.queries, repeated.queries) || !slices.Equal(w.expected, repeated.expected) {
				t.Fatal("same seed produced different queries or results")
			}
		})
	}
}

func Test_makeWorkload_boundaries(t *testing.T) {
	var tests = []struct {
		name string
		keys []uint64
	}{
		{name: "empty"},
		{name: "dense", keys: []uint64{0, 1, 2}},
		{name: "max", keys: []uint64{math.MaxUint64 - 1, math.MaxUint64}},
		{name: "singleton", keys: []uint64{math.MaxUint64}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var w, err = makeWorkload(tt.keys, 16, miss, 3)
			if err != nil {
				t.Fatal(err)
			}
			if w.missKind != "outside" {
				t.Fatalf("dense fixture must fall back to outside misses, got %s", w.missKind)
			}

			for _, query := range w.queries {
				if slices.Contains(tt.keys, query) {
					t.Fatalf("miss %d is present", query)
				}
			}
		})
	}

	var singleton, err = makeWorkload([]uint64{math.MaxUint64}, 16, zipfian, 19)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range singleton.queries {
		if q != math.MaxUint64 {
			t.Fatalf("singleton Zipf query got %d", q)
		}
	}
}

func Test_sampleGap(t *testing.T) {
	var cases = []struct {
		keys []uint64
		want []uint64
	}{
		{keys: []uint64{1, 3, 4, 7}, want: []uint64{2, 5, 6}},
		{keys: []uint64{math.MaxUint64 - 4, math.MaxUint64}, want: []uint64{
			math.MaxUint64 - 3, math.MaxUint64 - 2, math.MaxUint64 - 1,
		}},
	}

	for _, c := range cases {
		for rank, want := range c.want {
			if got := sampleGap(c.keys, uint64(rank)); got != want {
				t.Errorf("keys %v at gap rank %d got %d, want %d", c.keys, rank, got, want)
			}
		}
	}
}

func Test_workloadValidate_rejectsIncorrectResult(t *testing.T) {
	var w, err = makeWorkload([]uint32{2, 4}, 10, hit, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.validate(func(uint32) (uint32, bool) { return 0, true }); err == nil {
		t.Fatal("validation accepted an incorrect lower-bound key")
	}
}

func Test_workloadSetExpectations(t *testing.T) {
	var w = workload[uint64]{queries: []uint64{0, 1, 2, 4, 7, 10, math.MaxUint64}}
	w.setExpectations([]uint64{1, 4, 9})

	var want = []expectation[uint64]{
		{value: 1, ok: true},
		{value: 1, ok: true, exact: true},
		{value: 4, ok: true},
		{value: 4, ok: true, exact: true},
		{value: 9, ok: true},
		{},
		{},
	}

	if !slices.Equal(w.expected, want) {
		t.Fatalf("got %+v, want %+v", w.expected, want)
	}
}
