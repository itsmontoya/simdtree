package kv_test

import (
	"fmt"

	"github.com/itsmontoya/simdtree/internal/kv"
)

func ExampleTree() {
	var keys = []uint64{10, 20, 30}
	var values = []string{"ten", "twenty", "thirty"}
	var index, err = kv.NewTree(keys, values)
	if err != nil {
		panic(err)
	}

	fmt.Println(index.Get(20))
	fmt.Println(index.LowerBound(15))
	for key, value := range index.From(15) {
		fmt.Println(key, value)
	}

	// Output:
	// twenty true
	// 20 twenty true
	// 20 twenty
	// 30 thirty
}
