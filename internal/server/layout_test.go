package server

import (
	"reflect"
	"strings"
	"testing"
)

func TestLayoutOverrides(t *testing.T) {
	cards := []cardView{{Name: "PCH", Controls: []controlView{{Name: "Master Playback Volume", View: "playback"}, {Name: "Capture Volume", View: "capture"}, {Name: "Pre-amp", View: "playback"}}}, {Name: "USB", Controls: []controlView{{Name: "Speaker Volume", View: "playback"}}}}
	layouts, err := parseLayouts(cards, []string{"PCH=pre-amp,master-playback-volume", "USB=speaker-volume"})
	if err != nil {
		t.Fatal(err)
	}
	got := applyLayout(cards[0].Controls, layouts["PCH"])
	if len(got) != 2 || got[0].Name != "Pre-amp" || got[1].Name != "Master Playback Volume" {
		t.Fatalf("unexpected layout: %#v", got)
	}
	if !reflect.DeepEqual(layouts["USB"], []string{"speaker-volume"}) {
		t.Fatal(layouts)
	}
	for _, spec := range []string{"PCH=", "PCH=unknown", "PCH=pre-amp,pre-amp", "Missing=pre-amp", "PCH=pre-amp,"} {
		if _, err := parseLayouts(cards, []string{spec}); err == nil {
			t.Errorf("accepted %q", spec)
		}
	}
	if _, err := parseLayouts(cards, []string{"PCH=pre-amp", "PCH=pre-amp"}); err == nil {
		t.Error("accepted duplicate card")
	}
	collision := []cardView{{Name: "PCH", Controls: []controlView{{Name: "A/B"}, {Name: "A B"}}}}
	if _, err := parseLayouts(collision, []string{"PCH=a-b"}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("collision error: %v", err)
	}
}
