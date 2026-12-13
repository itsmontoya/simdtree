package node

import "testing"

func Test_Slot(t *testing.T) {
	t.Run("uint32", checkSlots[uint32])
	t.Run("uint64", checkSlots[uint64])
}

func checkSlots[K Key](t *testing.T) {
	var keys [128]K
	var maximum = ^K(0)
	for i := range keys {
		keys[i] = maximum/2 - K(len(keys)) + K(2*i)
	}

	keys[len(keys)-1] = maximum
	for width := 0; width <= len(keys); width++ {
		var live = keys[:width]
		for _, query := range []K{0, keys[0], keys[0] + 1, maximum / 2, maximum - 1, maximum} {
			var want int
			for _, key := range live {
				if key < query {
					want++
				}
			}

			if got := Slot(live, query); got != want {
				t.Fatalf("Slot width %d query %d = %d, want %d", width, query, got, want)
			}
		}
	}
}
