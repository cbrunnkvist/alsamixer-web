package server

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/user/alsamixer-web/internal/alsa"
	"github.com/user/alsamixer-web/internal/config"
	"github.com/user/alsamixer-web/internal/sse"
	"github.com/user/alsamixer-web/web"
)

// Server handles HTTP requests and integrates SSE hub, config, mixer, and static file serving.
type Server struct {
	config  *config.Config
	hub     *sse.Hub
	mux     *http.ServeMux
	server  *http.Server
	tmpl    *template.Template
	mixer   *alsa.Mixer
	monitor *alsa.Monitor
	layouts map[string][]string
}

type Theme string

const (
	ThemeModern       Theme = "modern"
	ThemeMuji         Theme = "muji"
	ThemeMobile       Theme = "mobile"
	ThemeNeon         Theme = "neon"
	ThemeLinuxConsole Theme = "linux-console"
	ThemeIce          Theme = "ice"
)

type ViewMode string

const (
	ViewModePlayback ViewMode = "playback"
	ViewModeCapture  ViewMode = "capture"
	ViewModeAll      ViewMode = "all"
)

const defaultTheme = ThemeLinuxConsole

var allowedThemes = map[Theme]struct{}{
	ThemeModern:       {},
	ThemeMuji:         {},
	ThemeMobile:       {},
	ThemeNeon:         {},
	ThemeLinuxConsole: {},
	ThemeIce:          {},
}

type pageData struct {
	Theme        string
	Cards        []cardView
	SelectedCard uint
	DefaultCard  uint
	AllCards     []alsa.Card
}

type cardView struct {
	ID          uint
	Name        string
	Description string
	Controls    []controlView
}

type controlView struct {
	ID               string
	CardID           uint
	Name             string
	BaseName         string
	Description      string
	HasVolume        bool
	HasMute          bool
	HasCapture       bool
	VolumeMin        int
	VolumeMax        int
	VolumeStep       int
	VolumeNow        int
	VolumeText       string
	VolumeAriaLabel  string
	MuteAriaLabel    string
	CaptureAriaLabel string
	Muted            bool
	CaptureActive    bool
	View             string
}

var nonAlphaNum = regexp.MustCompile(`[^a-z0-9]+`)

func controlID(cardID uint, controlName string) string {
	name := strings.ToLower(controlName)
	name = nonAlphaNum.ReplaceAllString(name, "-")
	name = strings.Trim(name, "-")
	if name == "" {
		name = "control"
	}
	return fmt.Sprintf("%d-%s", cardID, name)
}

func controlViewType(controlName string) string {
	name := strings.ToLower(controlName)
	if strings.Contains(name, "capture") ||
		strings.Contains(name, "mic") ||
		strings.Contains(name, "boost") ||
		strings.Contains(name, "input") ||
		strings.Contains(name, "digital") {
		return "capture"
	}
	return "playback"
}

var volumeSuffixes = []string{
	" Playback Volume",
	" Capture Volume",
	" Volume",
}

func extractBaseName(controlName string) string {
	for _, suffix := range volumeSuffixes {
		if strings.HasSuffix(controlName, suffix) {
			return strings.TrimSuffix(controlName, suffix)
		}
	}
	return controlName
}

// shouldSkipControl returns true if the control should be hidden from the UI.
// This matches alsamixer's filtering logic to show only user-relevant controls.
func shouldSkipControl(controlName, view string) bool {
	name := strings.ToLower(controlName)

	// Skip internal/low-level ALSA controls that users shouldn't manipulate
	skipPatterns := []string{
		"pcm",         // Low-level PCM controls
		"rate",        // Sample rate controls
		"clock",       // Clock source
		"iec958",      // Raw digital I/O (shown as S/PDIF in alsamixer, but only enum type)
		"channel map", // Channel mapping
		"routing",     // Signal routing
		"mux",         // Multiplexer
		"loopback",    // Loopback controls
	}

	for _, pattern := range skipPatterns {
		if strings.Contains(name, pattern) {
			// Exception: Some controls like "Pre-amp" should be shown
			if strings.Contains(name, "pre-amp") {
				return false
			}
			return true
		}
	}

	return false
}

func (s *Server) loadCards() []cardView {
	return s.loadCardsForFilter(-1, ViewModeAll)
}

func (s *Server) loadCardsForFilter(selectedCardID int, viewMode ViewMode) []cardView {
	if s.mixer == nil || !s.mixer.IsOpen() {
		return nil
	}

	cards, err := s.mixer.ListCards()
	if err != nil {
		log.Printf("failed to list cards: %v", err)
		return nil
	}

	result := make([]cardView, 0, len(cards))
	for _, card := range cards {
		if selectedCardID >= 0 && int(card.ID) != selectedCardID {
			continue
		}

		cv := cardView{ID: card.ID, Name: card.Name}

		controls, err := s.mixer.ListControls(card.ID)
		if err != nil {
			log.Printf("failed to list controls for card %d: %v", card.ID, err)
			result = append(result, cv)
			continue
		}

		for _, ctrl := range controls {
			// Only show controls that have volume (integer type with range)
			if ctrl.Type != "integer" {
				continue
			}

			// Determine view type based on actual ALSA capabilities
			hasPlaybackVol, _ := s.mixer.HasPlaybackVolume(card.ID, ctrl.Name)
			hasPlaybackSw, _ := s.mixer.HasPlaybackSwitch(card.ID, ctrl.Name)
			hasCaptureVol, _ := s.mixer.HasCaptureVolume(card.ID, ctrl.Name)
			hasCaptureSw, _ := s.mixer.HasCaptureSwitch(card.ID, ctrl.Name)

			isPlayback := hasPlaybackVol || hasPlaybackSw
			isCapture := hasCaptureVol || hasCaptureSw

			// Determine view type string
			var view string
			if isPlayback && !isCapture {
				view = "playback"
			} else if isCapture && !isPlayback {
				view = "capture"
			} else if isCapture && isPlayback {
				// Controls with both capabilities - treat as capture if name suggests it
				view = controlViewType(ctrl.Name)
			} else {
				// No recognized capabilities - skip
				continue
			}

			// Filter based on view mode (matching alsamixer logic)
			if viewMode == ViewModePlayback && view != "playback" {
				continue
			}
			if viewMode == ViewModeCapture && view != "capture" {
				continue
			}

			// Additional filtering: skip internal ALSA controls that aren't user-relevant
			// This matches alsamixer's behavior of filtering out low-level PCM controls
			if shouldSkipControl(ctrl.Name, view) {
				continue
			}

			volumes, err := s.mixer.GetVolume(card.ID, ctrl.Name)
			volumeNow := 0
			if err == nil && len(volumes) > 0 {
				volumeNow = volumes[0]
			}

			// Check if there's a corresponding mute switch (ends with " Switch")
			muteControlName := strings.Replace(ctrl.Name, " Volume", " Switch", 1)
			muted, muteErr := s.mixer.GetMute(card.ID, muteControlName)
			hasMute := muteErr == nil

			// Check if there's a corresponding capture switch (for capture controls)
			var hasCapture bool
			var captureActive bool
			if view == "capture" || isCapture {
				captureControlName := strings.Replace(ctrl.Name, " Volume", " Switch", 1)
				capMuted, capErr := s.mixer.GetMute(card.ID, captureControlName)
				hasCapture = capErr == nil
				captureActive = !capMuted // Capture active means not muted
			}

			cv.Controls = append(cv.Controls, controlView{
				ID:         controlID(card.ID, ctrl.Name),
				CardID:     card.ID,
				Name:       ctrl.Name,
				BaseName:   extractBaseName(ctrl.Name),
				HasVolume:  true,
				HasMute:    hasMute,
				HasCapture: hasCapture,
				VolumeMin:  0,
				VolumeMax:  100,
				// Calculate step as ceiling to ensure max reaches 100%
				VolumeStep:       int(math.Ceil(100.0 / float64(ctrl.Max-ctrl.Min+1))),
				VolumeNow:        volumeNow,
				VolumeText:       fmt.Sprintf("%d%%", volumeNow),
				VolumeAriaLabel:  fmt.Sprintf("%s volume", ctrl.Name),
				MuteAriaLabel:    fmt.Sprintf("%s mute", ctrl.Name),
				CaptureAriaLabel: fmt.Sprintf("%s capture", ctrl.Name),
				Muted:            muted,
				CaptureActive:    captureActive,
				View:             view,
			})
		}

		if ids, ok := s.layouts[card.Name]; ok {
			cv.Controls = applyLayout(cv.Controls, ids)
		}
		result = append(result, cv)
	}

	return result
}

func mustParseTemplates() *template.Template {
	// Use embed.TemplateFS() to get the embedded filesystem
	return template.Must(template.ParseFS(web.TemplateFS(), "base.html", "index.html", "controls.html"))
}

func (s *Server) renderControlHTML(ctrl controlView) (string, error) {
	var buf strings.Builder
	if err := s.tmpl.ExecuteTemplate(&buf, "control", ctrl); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (s *Server) getControlView(cardID uint, controlName string) *controlView {
	controls, err := s.mixer.ListControls(cardID)
	if err != nil {
		return nil
	}

	for _, ctrl := range controls {
		if ctrl.Name != controlName {
			continue
		}

		volumes, err := s.mixer.GetVolume(cardID, controlName)
		volumeNow := 0
		if err == nil && len(volumes) > 0 {
			volumeNow = volumes[0]
		}

		// Check if there's a corresponding mute switch (replace " Volume" with " Switch")
		muteControlName := strings.Replace(controlName, " Volume", " Switch", 1)
		muted, muteErr := s.mixer.GetMute(cardID, muteControlName)
		hasMute := muteErr == nil

		view := controlViewType(ctrl.Name)

		// Check if there's a corresponding capture switch (for capture controls)
		var hasCapture bool
		var captureActive bool
		if view == "capture" {
			captureControlName := strings.Replace(controlName, " Volume", " Switch", 1)
			capMuted, capErr := s.mixer.GetMute(cardID, captureControlName)
			hasCapture = capErr == nil
			captureActive = !capMuted // Capture active means not muted
		}

		return &controlView{
			ID:         controlID(cardID, ctrl.Name),
			CardID:     cardID,
			Name:       ctrl.Name,
			BaseName:   extractBaseName(ctrl.Name),
			HasVolume:  ctrl.Type == "integer",
			HasMute:    hasMute,
			HasCapture: hasCapture,
			VolumeMin:  0,
			VolumeMax:  100,
			// Calculate step as percentage step size: 100 / number_of_steps
			// For range min-max, there are (max-min+1) possible values
			VolumeStep:       int(math.Ceil(100.0 / float64(ctrl.Max-ctrl.Min+1))),
			VolumeNow:        volumeNow,
			VolumeText:       fmt.Sprintf("%d%%", volumeNow),
			VolumeAriaLabel:  fmt.Sprintf("%s volume", ctrl.Name),
			MuteAriaLabel:    fmt.Sprintf("%s mute", ctrl.Name),
			CaptureAriaLabel: fmt.Sprintf("%s capture", ctrl.Name),
			Muted:            muted,
			CaptureActive:    captureActive,
			View:             view,
		}
	}

	return nil
}

func normalizeTheme(raw string) Theme {
	if raw == "" {
		return defaultTheme
	}

	t := Theme(raw)
	if _, ok := allowedThemes[t]; !ok {
		return defaultTheme
	}

	return t
}

// NewServer creates a new HTTP server instance.
func NewServer(cfg *config.Config, hub *sse.Hub) *Server {
	s := &Server{
		config: cfg,
		hub:    hub,
		mux:    http.NewServeMux(),
		mixer:  alsa.NewMixer(),
	}

	if s.mixer == nil {
		log.Printf("ALSA mixer unavailable; continuing without monitor")
	} else if !s.mixer.IsOpen() {
		log.Printf("ALSA mixer not open; continuing without monitor")
	} else {
		s.monitor = alsa.NewMonitor(s.mixer, s.hub, cfg.MonitorFile)
	}
	s.tmpl = mustParseTemplates()

	s.setupRoutes()

	addr := fmt.Sprintf("%s:%d", cfg.BindAddr, cfg.Port)
	s.server = &http.Server{
		Addr:         addr,
		Handler:      s.loggingMiddleware(s.corsMiddleware(s.mux)),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 0, // No write timeout - needed for SSE connections
		IdleTimeout:  60 * time.Second,
	}

	return s
}

// Hub returns the SSE hub for use by the monitor
func (s *Server) Hub() *sse.Hub {
	return s.hub
}

// setupRoutes configures all HTTP routes.
func (s *Server) setupRoutes() {
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		requestedTheme := r.URL.Query().Get("theme")
		theme := normalizeTheme(requestedTheme)

		allCards, _ := s.mixer.ListCards()
		configuredDefault := alsa.GetDefaultCard()
		resolvedDefault := alsa.ResolveDefaultCard(allCards, configuredDefault)

		cardParam := r.URL.Query().Get("card")
		var selectedCardID uint
		if cardParam == "" || cardParam == "default" {
			selectedCardID = resolvedDefault
		} else if cardNum, err := strconv.ParseUint(cardParam, 10, 0); err == nil {
			selectedCardID = uint(cardNum)
			found := false
			for _, c := range allCards {
				if c.ID == selectedCardID {
					found = true
					break
				}
			}
			if !found {
				selectedCardID = resolvedDefault
			}
		} else {
			selectedCardID = resolvedDefault
		}

		data := pageData{
			Theme:        string(theme),
			Cards:        s.loadCardsForFilter(int(selectedCardID), ViewModeAll),
			SelectedCard: selectedCardID,
			DefaultCard:  resolvedDefault,
			AllCards:     allCards,
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := s.tmpl.ExecuteTemplate(w, "base", data); err != nil {
			log.Printf("failed to render index template: %v", err)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
	})

	// SSE endpoint
	s.mux.Handle("/events", s.hub)

	// Static file server (embedded)
	staticFS := http.StripPrefix("/static/", http.FileServer(http.FS(web.StaticFS())))
	s.mux.Handle("/static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/static/manifest.webmanifest" {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		staticFS.ServeHTTP(w, r)
	}))

	// Control endpoints (legacy - keep for backwards compatibility)
	s.mux.HandleFunc("POST /control/volume", s.VolumeHandler)
	s.mux.HandleFunc("POST /control/mute", s.MuteHandler)
	s.mux.HandleFunc("POST /control/capture", s.CaptureHandler)

	// RESTful API endpoints
	s.mux.HandleFunc("POST /card/{cardId}/control/{controlName}/volume", s.CardControlVolumeHandler)
	s.mux.HandleFunc("POST /card/{cardId}/control/{controlName}/mute", s.CardControlMuteHandler)
	s.mux.HandleFunc("POST /card/{cardId}/control/{controlName}/capture", s.CardControlCaptureHandler)

	// Debug endpoint
	s.mux.HandleFunc("GET /debug/controls", s.DebugControlsHandler)
}

// loggingMiddleware logs all HTTP requests.
func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Wrap ResponseWriter to capture status code
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(wrapped, r)

		duration := time.Since(start)
		log.Printf("[%s] %s %s %d %v",
			r.Method,
			r.URL.Path,
			r.RemoteAddr,
			wrapped.statusCode,
			duration,
		)
	})
}

// corsMiddleware adds CORS headers to allow all origins.
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// responseWriter wraps http.ResponseWriter to capture the status code.
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Flush() {
	if flusher, ok := rw.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (rw *responseWriter) Hijack() (interface{}, interface{}, error) {
	if hijacker, ok := rw.ResponseWriter.(http.Hijacker); ok {
		return hijacker.Hijack()
	}
	return nil, nil, fmt.Errorf("response writer does not implement http.Hijacker")
}

// Start begins the HTTP server.
func (s *Server) Start() error {
	log.Printf("Starting server on %s", s.server.Addr)
	if s.monitor != nil {
		s.monitor.Start()
	}
	return s.server.ListenAndServe()
}

// Stop gracefully shuts down the HTTP server.
func (s *Server) Stop(ctx context.Context) error {
	log.Println("Shutting down server...")
	if s.monitor != nil {
		s.monitor.Stop()
	}
	return s.server.Shutdown(ctx)
}

// DebugControlsHandler returns debug info about ALSA controls
func (s *Server) DebugControlsHandler(w http.ResponseWriter, r *http.Request) {
	if s.mixer == nil || !s.mixer.IsOpen() {
		http.Error(w, "mixer not available", http.StatusServiceUnavailable)
		return
	}

	cards, err := s.mixer.ListCards()
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list cards: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintf(w, "Cards found: %d\n", len(cards))
	for _, card := range cards {
		fmt.Fprintf(w, "\nCard %d: %s\n", card.ID, card.Name)
		controls, err := s.mixer.ListControls(card.ID)
		if err != nil {
			fmt.Fprintf(w, "  Error listing controls: %v\n", err)
			continue
		}
		fmt.Fprintf(w, "  Controls: %d\n", len(controls))
		for _, ctrl := range controls {
			fmt.Fprintf(w, "    - %s (type: %s)\n", ctrl.Name, ctrl.Type)
		}
	}
}
