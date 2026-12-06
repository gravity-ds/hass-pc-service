//go:build cgo

package microphone

import (
	"math"
	"testing"
)

func TestLevelMapping(t *testing.T) {
	cases := []struct {
		dbfs float64
		want float64
	}{
		{-60, 0},
		{-30, 50},
		{0, 100},
	}
	for _, tc := range cases {
		got := (tc.dbfs - floorDBFS) / -floorDBFS * 100
		if math.Abs(got-tc.want) > 0.001 {
			t.Fatalf("dbfs %v => %v, want %v", tc.dbfs, got, tc.want)
		}
	}
}
