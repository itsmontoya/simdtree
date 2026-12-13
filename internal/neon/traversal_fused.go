//go:build !simdtree_neon_slot && arm64 && !purego

package neon

const useSlotTraversal = false
