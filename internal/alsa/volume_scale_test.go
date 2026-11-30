package alsa

import (
	"math"
	"testing"
)

func TestVolumeScale(t *testing.T) {
	for _, tc := range []struct {
		name         string
		scale        volumeScale
		db, fraction float64
		curved       bool
	}{
		{"24 dB", volumeScale{-2400, 0, false}, -1200, .5, false},
		{"over 24 dB", volumeScale{-2401, 0, false}, -1200, .38691024175, true},
		{"lemox Master", volumeScale{-7400, 0, false}, -3700, .1946331945, true},
		{"mute floor", volumeScale{-9999999, 0, true}, -6000, .1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.scale.normalized(tc.db)
			if tc.scale.curved() != tc.curved || math.Abs(got-tc.fraction) > .001 {
				t.Fatalf("normalized = %f, want %f", got, tc.fraction)
			}
			if result := tc.scale.target(got); result != tc.db {
				t.Errorf("inverse = %v, want %v", result, tc.db)
			}
			if tc.scale.normalized(tc.scale.min) != 0 || tc.scale.normalized(tc.scale.max) != 1 {
				t.Error("endpoints must normalize to 0 and 1")
			}
		})
	}
}

func TestRawVolumeFallback(t *testing.T) {
	for _, tc := range []struct {
		min, max float64
		ok       bool
	}{
		{-7400, 0, false},
		{0, 0, true},
		{0, -7400, true},
	} {
		if _, mapped := selectDBScale(tc.min, tc.max, tc.ok, false); mapped {
			t.Fatalf("selected an unusable dB range: %+v", tc)
		}
	}
	if got := linearFraction(1010, 10, 4010); got != .25 {
		t.Errorf("raw fraction = %v, want .25", got)
	}
}
