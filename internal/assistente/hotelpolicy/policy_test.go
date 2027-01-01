package hotelpolicy

import "testing"

func TestChildPolicy(t *testing.T) {
	for _, tc := range []struct {
		ages        []int
		free, extra int
		review      bool
	}{
		{[]int{0, 2}, 2, 0, false}, {[]int{3}, 1, 0, false}, {[]int{7}, 1, 0, false}, {[]int{8}, 0, 0, false}, {[]int{7, 4}, 1, 1, false}, {[]int{3, 3}, 1, 0, true}, {[]int{2, 7}, 2, 0, true}, {[]int{18}, 0, 0, true},
	} {
		if got := Allocate(tc.ages); got.Free != tc.free || got.Extra != tc.extra || got.Review != tc.review {
			t.Fatal(tc, got)
		}
	}
}
