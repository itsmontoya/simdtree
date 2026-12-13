// Package node provides shared key constraints and sorted node search.
package node

// Key is a fixed-width unsigned integer supported by node search.
type Key interface {
	~uint32 | ~uint64
}
