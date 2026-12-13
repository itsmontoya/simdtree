package immutable

// Stats describes the shape and retained storage of a Tree.
type Stats struct {
	Nodes         int
	Depth         int // Number of populated levels
	NodeWidth     int
	UsedLanes     int
	StoredLanes   int
	RetainedBytes uint64
}
