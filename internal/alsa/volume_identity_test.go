package alsa

import "testing"

func TestSimpleVolumeIdentity(t *testing.T) {
	name := "PCM / O'Brien, 50% — Volume"
	card := Card{ID: 1, Name: "PCH"}
	playback := newSimpleVolume(card, name, 0, "playback", false)
	for _, other := range []SimpleVolume{
		newSimpleVolume(card, name, 1, "playback", false),
		newSimpleVolume(card, name, 0, "capture", false),
		newSimpleVolume(Card{ID: 1, Name: "USB"}, name, 0, "playback", false),
		newSimpleVolume(card, name+" ", 0, "playback", false),
	} {
		if other.ID == playback.ID {
			t.Errorf("duplicate identity for %+v", other)
		}
	}
	if playback.Name != name {
		t.Errorf("volume name changed to %q", playback.Name)
	}
	card.ID = 2
	if newSimpleVolume(card, name, 0, "playback", false).ID != playback.ID {
		t.Error("card renumbering changed the control identity")
	}
}
