//go:build arm64 && !purego && (darwin || linux)

package neon

import (
	"os"
	"syscall"
	"testing"
	"unsafe"
)

func TestGuardPage(t *testing.T) {
	t.Run("uint32", checkGuardPage[uint32])
	t.Run("uint64", checkGuardPage[uint64])
}

func checkGuardPage[K key](t *testing.T) {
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

	var sample K
	var size = int(unsafe.Sizeof(sample))
	for width := 1; width <= 128; width++ {
		// The key slice ends exactly where an extra vector load would fault.
		var keys = unsafe.Slice((*K)(unsafe.Pointer(&mapping[page-width*size])), width)
		for i := range keys {
			keys[i] = K(2*i + 1)
		}

		for _, query := range [...]K{0, K(width), ^K(0)} {
			var want = min(width, int(uint64(query)/2))
			if got := Slot(keys, query); got != want {
				t.Fatalf("slot(%d), width %d = %d, want %d", query, width, got, want)
			}
			if got := splitSlot(keys, query); got != want {
				t.Fatalf("split slot(%d), width %d = %d, want %d", query, width, got, want)
			}
			var value, ok = LowerBound(keys, width, width, 1, query)
			if want == width {
				if value != 0 || ok {
					t.Fatalf("lookup(%d), width %d = (%d, %t), want (0, false)", query, width, value, ok)
				}
				continue
			}
			if value != keys[want] || !ok {
				t.Fatalf("lookup(%d), width %d = (%d, %t), want (%d, true)", query, width, value, ok, keys[want])
			}
		}
	}
}
