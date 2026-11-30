package server

import "testing"

func TestLegacyVolumeMatch(t *testing.T) {
	views := []controlView{
		{Name: "Pre-amp", BaseName: "Pre-amp", VolumeID: "soft"},
		{Name: "Combo Playback Volume", BaseName: "Combo", VolumeID: "out"},
		{Name: "Combo Capture Volume", BaseName: "Combo", VolumeID: "in"},
	}
	for _, tc := range []struct {
		name      string
		id        string
		ambiguous bool
	}{
		{"Pre-amp", "soft", false},
		{"Combo Capture Volume", "in", false},
		{"Combo", "", true},
		{"Missing", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if id, ambiguous := legacyVolumeMatch(views, tc.name); id != tc.id || ambiguous != tc.ambiguous {
				t.Errorf("match = %q, %t, want %q, %t", id, ambiguous, tc.id, tc.ambiguous)
			}
		})
	}
}
