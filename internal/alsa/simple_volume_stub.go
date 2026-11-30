//go:build !linux || !cgo

package alsa

func (m *Mixer) SimpleVolumes(card Card) ([]SimpleVolume, error) { return nil, nil }
func (m *Mixer) SetSimpleVolume(card Card, id string, percent int, rawPercent bool) (int, error) {
	return 0, ErrVolumeNotFound
}

func listSimpleVolumes(card Card) ([]SimpleVolume, error) { return nil, nil }
