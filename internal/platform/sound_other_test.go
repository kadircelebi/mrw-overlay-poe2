//go:build !windows

package platform

import (
	"math"
	"testing"
)

func TestNormalizeVolume(t *testing.T) {
	cases := []struct {
		volume    int
		maxVolume int
		want      float64
	}{
		{0, 300, 1.0},
		{-1, 300, 1.0},
		{300, 300, 1.0},
		{500, 300, 1.0},
		{150, 0, 1.0},
		{150, 300, 0.5},
		{75, 300, 0.25},
	}
	for _, tc := range cases {
		got := normalizeVolume(tc.volume, tc.maxVolume)
		if math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("normalizeVolume(%d, %d) = %v, want %v", tc.volume, tc.maxVolume, got, tc.want)
		}
	}
}
