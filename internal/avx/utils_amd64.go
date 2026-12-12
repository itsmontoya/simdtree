//go:build !purego

package avx

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

// x/sys checks OS support for saving vector state before setting the AVX flags.
var (
	has2   = cpu.X86.HasAVX2 && cpu.X86.HasPOPCNT
	has512 = cpu.X86.HasAVX512F && cpu.X86.HasPOPCNT
)

// Available reports whether the host supports at least one vector kernel.
func Available() (ok bool) {
	return has2 || has512
}

// Search returns the physical candidate index or len(keys) on a miss.
// Negative results request scalar fallback for short or unsupported nodes.
func Search[K key](keys []K, width int, query K) (index int) {
	var data = unsafe.Pointer(unsafe.SliceData(keys))
	var narrow = unsafe.Sizeof(query) == 4
	switch Name[K](width) {
	case "avx512":
		if narrow {
			return search512x32(data, len(keys), width, uint64(query))
		}
		return search512x64(data, len(keys), width, uint64(query))
	case "avx2":
		if narrow {
			return search2x32(data, len(keys), width, uint64(query))
		}
		return search2x64(data, len(keys), width, uint64(query))
	default:
		return -1
	}
}

//go:noescape
func search2x32(data unsafe.Pointer, length, width int, query uint64) (index int)

//go:noescape
func search2x64(data unsafe.Pointer, length, width int, query uint64) (index int)

//go:noescape
func search512x32(data unsafe.Pointer, length, width int, query uint64) (index int)

//go:noescape
func search512x64(data unsafe.Pointer, length, width int, query uint64) (index int)
