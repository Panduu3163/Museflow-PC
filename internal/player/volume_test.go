package player

import (
	"math"
	"testing"
)

func TestVolumeFollowsHearing(t *testing.T) {
	for volume, want := range map[float64]float64{-1: 0, 0: 0, 0.5: 0.125, 1: 1, 2: 1} {
		if got := loudness(volume); math.Abs(got-want) > 1e-9 {
			t.Fatalf("volume %v gives %v, want %v", volume, got, want)
		}
	}
}
