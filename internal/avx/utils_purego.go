//go:build !amd64 || purego

package avx

const (
	has2   = false
	has512 = false
)

// Available reports whether the host supports at least one vector kernel.
func Available() (ok bool) {
	return false
}

// Search requests the caller's scalar fallback.
func Search[K key](keys []K, width int, query K) (index int) {
	return -1
}
