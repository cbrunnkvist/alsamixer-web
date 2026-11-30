package server

import (
	"fmt"
	"io"
	"strings"
)

// layoutID is independent of the card's numeric ALSA index.
func layoutID(name string) string {
	id := strings.Trim(nonAlphaNum.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if id == "" {
		return "control"
	}
	return id
}

func layoutAliases(c controlView) []string {
	if c.VolumeID == "" {
		return []string{layoutID(c.Name)}
	}
	if c.LayoutAlias == c.VolumeID {
		return []string{c.VolumeID}
	}
	return []string{c.VolumeID, c.LayoutAlias}
}

func applyLayout(controls []controlView, ids []string) []controlView {
	byID := make(map[string]controlView, len(controls))
	for _, c := range controls {
		for _, id := range layoutAliases(c) {
			byID[id] = c
		}
	}
	result := make([]controlView, 0, len(ids))
	seen := make(map[string]bool)
	for _, id := range ids {
		if c, ok := byID[id]; ok && (c.VolumeID == "" || !seen[c.VolumeID]) {
			result = append(result, c)
			seen[c.VolumeID] = true
		}
	}
	return result
}

// ConfigureLayouts validates overrides against the currently available cards.
func (s *Server) ConfigureLayouts(raw []string) error {
	if len(raw) == 0 {
		return nil
	}
	cards := s.loadCards()
	layouts, err := parseLayouts(cards, raw)
	if err != nil {
		return err
	}
	s.layouts = layouts
	return nil
}

func parseLayouts(cards []cardView, raw []string) (map[string][]string, error) {
	if len(cards) == 0 {
		return nil, fmt.Errorf("no sound cards available")
	}
	layouts := make(map[string][]string)
	for _, spec := range raw {
		name, list, ok := strings.Cut(spec, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" || strings.TrimSpace(list) == "" {
			return nil, fmt.Errorf("expected card name=control-id,..., got %q", spec)
		}
		if _, exists := layouts[name]; exists {
			return nil, fmt.Errorf("duplicate layout for card %q", name)
		}
		var card *cardView
		for i := range cards {
			if cards[i].Name == name {
				if card != nil {
					return nil, fmt.Errorf("card name %q is ambiguous", name)
				}
				card = &cards[i]
			}
		}
		if card == nil {
			return nil, fmt.Errorf("card %q not found; use --preview-layout", name)
		}
		available := make(map[string]int)
		for _, c := range card.Controls {
			for _, id := range layoutAliases(c) {
				available[id]++
			}
		}
		used := make(map[string]bool)
		var ids []string
		for _, id := range strings.Split(list, ",") {
			id = strings.TrimSpace(id)
			if available[id] > 1 {
				return nil, fmt.Errorf("card %q has ambiguous control ID %q; use --preview-layout", name, id)
			}
			if available[id] == 0 {
				return nil, fmt.Errorf("unknown control ID %q for card %q; use --preview-layout", id, name)
			}
			if used[id] {
				return nil, fmt.Errorf("duplicate control ID %q for card %q", id, name)
			}
			used[id] = true
			ids = append(ids, id)
		}
		layouts[name] = ids
	}
	return layouts, nil
}

// PreviewLayout prints the current visual ordering and the stable IDs used by overrides.
func (s *Server) PreviewLayout(w io.Writer) error {
	cards := s.loadCards()
	if len(cards) == 0 {
		return fmt.Errorf("no sound cards available")
	}
	for _, card := range cards {
		if _, err := fmt.Fprintf(w, "Card %q (ALSA index %d)\n", card.Name, card.ID); err != nil {
			return err
		}
		counts := make(map[string]int)
		for _, c := range card.Controls {
			for _, id := range layoutAliases(c) {
				counts[id]++
			}
		}
		previewID := func(c controlView) string {
			aliases := layoutAliases(c)
			alias := aliases[len(aliases)-1]
			if counts[alias] == 1 || c.VolumeID == "" {
				return alias
			}
			return c.VolumeID
		}
		for i, c := range card.Controls {
			if _, err := fmt.Fprintf(w, "  %d. %-30s [%s] %s\n", i+1, previewID(c), c.View, c.Name); err != nil {
				return err
			}
		}
		for _, view := range []string{"playback", "capture"} {
			var names []string
			for _, c := range card.Controls {
				if c.View == view {
					names = append(names, previewID(c))
				}
			}
			if len(names) > 0 {
				if _, err := fmt.Fprintf(w, "  %s view: %s\n", view, strings.Join(names, ", ")); err != nil {
					return err
				}
			}
		}
		if len(card.Controls) == 0 {
			if _, err := fmt.Fprintln(w, "  (no visible controls)"); err != nil {
				return err
			}
		}
	}
	_, err := fmt.Fprintln(w, "\nOrder applies within each Playback, Capture and All view; screen placement depends on viewport and theme.")
	return err
}
