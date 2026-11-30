package alsa

import (
	"encoding/base64"
	"encoding/json"
	"errors"
)

var ErrVolumeNotFound = errors.New("volume control not found")

type SimpleVolume struct {
	ID        string
	Name      string
	Index     uint
	Direction string
	Shared    bool
	Value     int
}

func newSimpleVolume(card Card, name string, index uint, direction string, shared bool) SimpleVolume {
	key, _ := json.Marshal([]any{card.Name, name, index, direction})
	return SimpleVolume{
		ID: base64.RawURLEncoding.EncodeToString(key), Name: name,
		Index: index, Direction: direction, Shared: shared,
	}
}
