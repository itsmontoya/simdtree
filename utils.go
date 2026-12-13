package simdtree

const nodeWidth = 32

func nodeCount(length int) (count int) {
	if length == 0 {
		return 0
	}

	return (length-1)/nodeWidth + 1
}

func firstChild(n int) (child int) {
	return n*(nodeWidth+1) + 1
}

// walkLayout visits each contiguous run of physical slots in sorted key order.
func walkLayout(length int, visit func(index, rank, count int)) {
	var nodes = nodeCount(length)
	if nodes > 0 {
		walkNode(length, nodes, 0, 0, visit)
	}
}

func walkNode(length, nodes, n, rank int, visit func(index, rank, count int)) (next int) {
	var base = n * nodeWidth
	var count = min(nodeWidth, length-base)
	var child = firstChild(n)
	if child >= nodes {
		visit(base, rank, count)
		return rank + count
	}

	for slot := range count {
		if child+slot < nodes {
			rank = walkNode(length, nodes, child+slot, rank, visit)
		}
		visit(base+slot, rank, 1)
		rank++
	}

	if child+count < nodes {
		return walkNode(length, nodes, child+count, rank, visit)
	}

	return rank
}
