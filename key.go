package simdtree

// Key is a fixed-width unsigned integer supported by Tree.
type Key interface {
	~uint32 | ~uint64
}
