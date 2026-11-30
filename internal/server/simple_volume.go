package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/user/alsamixer-web/internal/alsa"
)

func (s *Server) simpleControlViews(card alsa.Card, viewMode ViewMode) []controlView {
	volumes, err := s.mixer.SimpleVolumes(card)
	if err != nil {
		log.Printf("list volumes for %s: %v", card.Name, err)
		return nil
	}
	controls, _ := s.mixer.ListControls(card.ID)
	var result []controlView
	for _, volume := range volumes {
		if viewMode != ViewModeAll && string(viewMode) != volume.Direction {
			continue
		}
		name := volume.Name
		suffix := " Playback"
		if volume.Direction == "capture" {
			suffix = " Capture"
		}
		if volume.Index == 0 {
			for _, control := range controls {
				if control.Type == "integer" && (control.Name == volume.Name+suffix+" Volume" ||
					control.Name == volume.Name+" Volume" || control.Name == volume.Name) {
					name = control.Name
					break
				}
			}
		}
		label := volume.Name
		if volume.Index != 0 {
			label = fmt.Sprintf("%s (%d)", label, volume.Index)
		}
		var muted bool
		var switchErr error = alsa.ErrVolumeNotFound
		if volume.Index == 0 {
			switchName := volume.Name + suffix + " Switch"
			if name == volume.Name+" Volume" {
				switchName = volume.Name + " Switch"
			}
			muted, switchErr = s.mixer.GetMute(card.ID, switchName)
		}
		result = append(result, controlView{
			ID: volume.ID, VolumeID: volume.ID, LayoutAlias: layoutID(name), Label: label,
			CardID: card.ID, Name: name, BaseName: volume.Name, View: volume.Direction,
			HasVolume: true, VolumeMax: 100, VolumeStep: 1, VolumeNow: volume.Value,
			VolumeText: fmt.Sprintf("%d%%", volume.Value), VolumeAriaLabel: label + " " + volume.Direction + " volume",
			HasMute: switchErr == nil, Muted: muted, MuteAriaLabel: label + " mute",
			HasCapture:    switchErr == nil && volume.Direction == "capture",
			CaptureActive: !muted, CaptureAriaLabel: label + " capture",
		})
	}
	return result
}

func (s *Server) writeSimpleVolume(w http.ResponseWriter, card alsa.Card, id string, percent int, legacy bool) {
	value, err := s.mixer.SetSimpleVolume(card, id, min(100, max(0, percent)), legacy)
	if errors.Is(err, alsa.ErrVolumeNotFound) {
		http.Error(w, "volume control not found", http.StatusNotFound)
		return
	}
	if err != nil {
		log.Printf("write volume on %s: %v", card.Name, err)
		http.Error(w, "ALSA rejected the volume change", http.StatusInternalServerError)
		return
	}
	if s.monitor != nil {
		s.monitor.RefreshVolumes()
	}
	if legacy {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Value int `json:"value"`
	}{value})
}

func (s *Server) SimpleVolumeHandler(w http.ResponseWriter, r *http.Request) {
	cardID, err := strconv.ParseUint(r.PathValue("cardId"), 10, 0)
	if err != nil || r.ParseForm() != nil {
		http.Error(w, "invalid volume request", http.StatusBadRequest)
		return
	}
	value, err := strconv.Atoi(r.Form.Get("value"))
	if err != nil {
		http.Error(w, "invalid volume value", http.StatusBadRequest)
		return
	}
	cards, err := s.mixer.ListCards()
	if err != nil {
		http.Error(w, "could not list ALSA cards", http.StatusServiceUnavailable)
		return
	}
	for _, card := range cards {
		if card.ID == uint(cardID) {
			s.writeSimpleVolume(w, card, r.PathValue("volumeId"), value, false)
			return
		}
	}
	http.Error(w, "card not found", http.StatusNotFound)
}

// LegacyVolumeHandler accepts the historical form and path aliases.
func (s *Server) LegacyVolumeHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form data", http.StatusBadRequest)
		return
	}
	card, name := r.PathValue("cardId"), r.PathValue("controlName")
	if card == "" {
		card, name = r.Form.Get("card"), r.Form.Get("control")
	}
	raw := r.Form.Get("value")
	if raw == "" {
		raw = r.Form.Get("volume")
	}
	id, idErr := strconv.ParseUint(card, 10, 0)
	value, valueErr := strconv.Atoi(raw)
	if idErr != nil || valueErr != nil || name == "" {
		http.Error(w, "invalid volume request", http.StatusBadRequest)
		return
	}
	cards, err := s.mixer.ListCards()
	if err != nil {
		http.Error(w, "could not list ALSA cards", http.StatusServiceUnavailable)
		return
	}
	for _, card := range cards {
		if card.ID != uint(id) {
			continue
		}
		views := s.simpleControlViews(card, ViewModeAll)
		match, ambiguous := legacyVolumeMatch(views, name)
		if ambiguous {
			http.Error(w, "ambiguous volume control", http.StatusConflict)
			return
		}
		if match != "" {
			s.writeSimpleVolume(w, card, match, value, true)
			return
		}
		break
	}
	http.Error(w, "volume control not found", http.StatusNotFound)
}

func legacyVolumeMatch(views []controlView, name string) (string, bool) {
	var match string
	for _, view := range views {
		if view.Name == name || view.BaseName == name {
			if match != "" {
				return "", true
			}
			match = view.VolumeID
		}
	}
	return match, false
}
