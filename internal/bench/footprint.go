package bench

type footprint struct {
	bytes          uint64
	directoryBytes uint64
	strideBytes    int
	depth          int
	usedLanes      uint64
	storedLanes    uint64
}
