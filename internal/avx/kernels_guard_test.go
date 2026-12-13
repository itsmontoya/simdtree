//go:build amd64 && !purego && (linux || darwin)

package avx

import (
	"os"
	"slices"
	"syscall"
	"testing"
	"unsafe"
)

func TestGuardPage(t *testing.T) {
	t.Logf("AVX2 + POPCNT %t, AVX-512F + POPCNT %t", has2, has512)
	if has2 {
		t.Run("avx2-uint32", func(t *testing.T) { checkGuardPage[uint32](t, search2x32) })
		t.Run("avx2-uint64", func(t *testing.T) { checkGuardPage[uint64](t, search2x64) })
	}
	if has512 {
		t.Run("avx512-uint32", func(t *testing.T) { checkGuardPage[uint32](t, search512x32) })
		t.Run("avx512-uint64", func(t *testing.T) { checkGuardPage[uint64](t, search512x64) })
	}
}

func checkGuardPage[K key](t *testing.T, search func(unsafe.Pointer, int, int, uint64) int) {
	var page = os.Getpagesize()
	var mapping, err = syscall.Mmap(-1, 0, 2*page, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE|syscall.MAP_ANON)
	if err != nil {
		t.Fatalf("map two pages: %v", err)
	}
	t.Cleanup(func() {
		if unmapErr := syscall.Munmap(mapping); unmapErr != nil {
			t.Errorf("unmap guard pages: %v", unmapErr)
		}
	})
	if err = syscall.Mprotect(mapping[page:], syscall.PROT_NONE); err != nil {
		t.Fatalf("protect the second page: %v", err)
	}

	var item K
	var size = int(unsafe.Sizeof(item))
	for live := 1; live <= 128; live++ {
		// The last live lane ends at the protected page, even for a partial node.
		var data = unsafe.Pointer(&mapping[page-live*size])
		var keys = unsafe.Slice((*K)(data), live)
		var step = ^K(0) / K(live)
		for i := range keys {
			keys[i] = K(i)*step + 1
		}

		for _, value := range keys {
			for _, query := range [...]K{value - 1, value, value + 1, ^K(0)} {
				var want, _ = slices.BinarySearch(keys, query)
				if got := search(data, live, 128, uint64(query)); got != want {
					t.Fatalf("length %d query %d returned index %d, want %d", live, query, got, want)
				}
			}
		}
	}
}
