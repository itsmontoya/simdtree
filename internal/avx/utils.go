// Package avx provides feature-gated AMD64 traversal of breadth-first key arrays.
package avx

import "unsafe"

type key interface {
	~uint32 | ~uint64
}

// Name returns the kernel selected for a node, or "" for scalar traversal.
func Name[K key](width int) (name string) {
	var item K
	var bytes = width * int(unsafe.Sizeof(item))
	switch {
	case has512 && bytes >= 64:
		return "avx512"
	case has2 && bytes >= 32:
		return "avx2"
	default:
		return ""
	}
}
