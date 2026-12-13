package mutable

import (
	"slices"

	"github.com/itsmontoya/simdtree/internal/node"
)

func newPage[K Key](limit int, branch bool) (p *page[K]) {
	// The extra slot accommodates overflow until a split propagates upward.
	p = &page[K]{keys: make([]K, 0, limit+1)}
	if branch {
		p.children = make([]*page[K], 0, limit+1)
	}

	return p
}

// Leaves hold set members. Branch keys are the inclusive maxima of the
// corresponding children, so a single slot search selects the next page.
type page[K Key] struct {
	keys     []K
	children []*page[K]
	next     *page[K]
}

func (p *page[K]) high() (key K) {
	return p.keys[len(p.keys)-1]
}

func (p *page[K]) insert(key K) (right *page[K], added bool) {
	var slot = node.Slot(p.keys, key)
	if slot < len(p.keys) && p.keys[slot] == key {
		return nil, false
	}

	if p.children == nil {
		p.keys = slices.Insert(p.keys, slot, key)
	} else {
		slot = min(slot, len(p.children)-1)
		var child = p.children[slot]
		if right, added = child.insert(key); !added {
			return nil, false
		}

		p.keys[slot] = child.high()
		if right != nil {
			p.children = slices.Insert(p.children, slot+1, right)
			p.keys = slices.Insert(p.keys, slot+1, right.high())
		}
	}

	if len(p.keys) == cap(p.keys) {
		return p.split(), true
	}

	return nil, true
}

func (p *page[K]) split() (right *page[K]) {
	var mid = len(p.keys) / 2
	right = newPage[K](cap(p.keys)-1, p.children != nil)
	right.keys = append(right.keys, p.keys[mid:]...)
	p.keys = p.keys[:mid]
	if p.children == nil {
		right.next = p.next
		p.next = right
	} else {
		right.children = append(right.children, p.children[mid:]...)
		clear(p.children[mid:])
		p.children = p.children[:mid]
	}

	return right
}

func (p *page[K]) remove(key K) (removed bool) {
	var slot = node.Slot(p.keys, key)
	if slot == len(p.keys) {
		return false
	}
	if p.children == nil {
		if p.keys[slot] != key {
			return false
		}

		p.keys = slices.Delete(p.keys, slot, slot+1)
		return true
	}

	var child = p.children[slot]
	if !child.remove(key) {
		return false
	}

	if len(child.keys) < cap(child.keys)/2 {
		p.rebalance(slot)
	} else {
		p.keys[slot] = child.high()
	}

	return true
}

// A single deletion leaves a page at most one entry below half full.
// Merge adjacent pages when they fit, otherwise transfer one boundary entry.
func (p *page[K]) rebalance(slot int) {
	var i = min(slot, len(p.children)-2)
	var left, right = p.children[i], p.children[i+1]
	switch {
	case len(left.keys)+len(right.keys) < cap(left.keys):
		left.keys = append(left.keys, right.keys...)
		left.children = append(left.children, right.children...)
		left.next = right.next
		p.children = slices.Delete(p.children, i+1, i+2)
		p.keys = slices.Delete(p.keys, i+1, i+2)
		p.keys[i] = left.high()
		return
	case slot == i:
		left.take(right, 0, len(left.keys))
	default:
		right.take(left, len(left.keys)-1, 0)
	}

	p.keys[i], p.keys[i+1] = left.high(), right.high()
}

func (p *page[K]) take(src *page[K], from, to int) {
	p.keys = slices.Insert(p.keys, to, src.keys[from])
	src.keys = slices.Delete(src.keys, from, from+1)
	if p.children != nil {
		p.children = slices.Insert(p.children, to, src.children[from])
		src.children = slices.Delete(src.children, from, from+1)
	}
}
