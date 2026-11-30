//go:build linux && cgo

package alsa

/*
#cgo LDFLAGS: -lasound
#include <alsa/asoundlib.h>
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"math"
	"unsafe"
)

func visitSimpleVolumes(card Card, visit func(SimpleVolume, *C.snd_mixer_elem_t, C.long, C.long) error) error {
	device := C.CString("hw:" + card.Name)
	defer C.free(unsafe.Pointer(device))
	var handle *C.snd_mixer_t
	if rc := C.snd_mixer_open(&handle, 0); rc < 0 {
		return mixerError("open mixer", rc)
	}
	defer C.snd_mixer_close(handle)
	if rc := C.snd_mixer_attach(handle, device); rc < 0 {
		return mixerError("attach mixer", rc)
	}
	if rc := C.snd_mixer_selem_register(handle, nil, nil); rc < 0 {
		return mixerError("register simple mixer", rc)
	}
	if rc := C.snd_mixer_load(handle); rc < 0 {
		return mixerError("load mixer", rc)
	}
	for elem := C.snd_mixer_first_elem(handle); elem != nil; elem = C.snd_mixer_elem_next(elem) {
		if C.snd_mixer_elem_get_type(elem) != C.SND_MIXER_ELEM_SIMPLE || C.snd_mixer_selem_is_active(elem) == 0 {
			continue
		}
		name := C.GoString(C.snd_mixer_selem_get_name(elem))
		index := uint(C.snd_mixer_selem_get_index(elem))
		shared := C.snd_mixer_selem_has_common_volume(elem) != 0
		for _, capture := range []bool{false, true} {
			var min, max C.long
			var rc C.int
			direction := "playback"
			if capture {
				if shared || C.snd_mixer_selem_has_capture_volume(elem) == 0 {
					continue
				}
				direction = "capture"
				rc = C.snd_mixer_selem_get_capture_volume_range(elem, &min, &max)
			} else {
				if !shared && C.snd_mixer_selem_has_playback_volume(elem) == 0 {
					continue
				}
				rc = C.snd_mixer_selem_get_playback_volume_range(elem, &min, &max)
			}
			if rc < 0 || max <= min {
				continue
			}
			volume := newSimpleVolume(card, name, index, direction, shared)
			if err := visit(volume, elem, min, max); err != nil {
				return err
			}
		}
	}
	return nil
}

func mixerError(action string, rc C.int) error {
	return fmt.Errorf("%s: %s", action, C.GoString(C.snd_strerror(rc)))
}

// Match alsa-utils alsamixer/volume_mapping.c using the directional ALSA APIs.
func simpleVolumeScale(volume SimpleVolume, elem *C.snd_mixer_elem_t) (volumeScale, bool) {
	var minDB, maxDB C.long
	var rc C.int
	if volume.Direction == "capture" {
		rc = C.snd_mixer_selem_get_capture_dB_range(elem, &minDB, &maxDB)
	} else {
		rc = C.snd_mixer_selem_get_playback_dB_range(elem, &minDB, &maxDB)
	}
	return selectDBScale(float64(minDB), float64(maxDB), rc >= 0, minDB == C.SND_CTL_TLV_DB_GAIN_MUTE)
}

func readSimpleVolume(volume SimpleVolume, elem *C.snd_mixer_elem_t, minRaw, maxRaw C.long) (int, error) {
	scale, mapped := simpleVolumeScale(volume, elem)
	for channel := C.snd_mixer_selem_channel_id_t(0); channel <= C.SND_MIXER_SCHN_LAST; channel++ {
		var value C.long
		var rc C.int
		if volume.Direction == "capture" {
			if C.snd_mixer_selem_has_capture_channel(elem, channel) == 0 {
				continue
			}
			if mapped {
				rc = C.snd_mixer_selem_get_capture_dB(elem, channel, &value)
			} else {
				rc = C.snd_mixer_selem_get_capture_volume(elem, channel, &value)
			}
		} else {
			if C.snd_mixer_selem_has_playback_channel(elem, channel) == 0 {
				continue
			}
			if mapped {
				rc = C.snd_mixer_selem_get_playback_dB(elem, channel, &value)
			} else {
				rc = C.snd_mixer_selem_get_playback_volume(elem, channel, &value)
			}
		}
		if rc < 0 {
			return 0, mixerError("read volume", rc)
		}
		var fraction float64
		if mapped {
			fraction = scale.normalized(float64(value))
		} else {
			fraction = linearFraction(float64(value), float64(minRaw), float64(maxRaw))
		}
		return int(math.RoundToEven(100 * min(1, max(0, fraction)))), nil
	}
	return 0, fmt.Errorf("no channels for %q", volume.Name)
}

func (m *Mixer) SimpleVolumes(card Card) ([]SimpleVolume, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return listSimpleVolumes(card)
}

func listSimpleVolumes(card Card) ([]SimpleVolume, error) {
	var volumes []SimpleVolume
	err := visitSimpleVolumes(card, func(v SimpleVolume, elem *C.snd_mixer_elem_t, min, max C.long) error {
		value, err := readSimpleVolume(v, elem, min, max)
		if err == nil {
			v.Value = value
			volumes = append(volumes, v)
		}
		return nil
	})
	return volumes, err
}

func (m *Mixer) SetSimpleVolume(card Card, id string, percent int, rawPercent bool) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	var value int
	err := visitSimpleVolumes(card, func(v SimpleVolume, elem *C.snd_mixer_elem_t, min, max C.long) error {
		if v.ID != id {
			return nil
		}
		found = true
		fraction := float64(percent) / 100
		scale, mapped := simpleVolumeScale(v, elem)
		var rc C.int
		if mapped && !rawPercent && percent > 0 && percent < 100 {
			db := C.long(scale.target(fraction))
			if v.Direction == "capture" {
				rc = C.snd_mixer_selem_set_capture_dB_all(elem, db, 0)
			} else {
				rc = C.snd_mixer_selem_set_playback_dB_all(elem, db, 0)
			}
		} else {
			offset := fraction * (float64(max) - float64(min))
			if rawPercent {
				offset = math.Round(offset)
			} else {
				offset = math.RoundToEven(offset)
			}
			raw := min + C.long(offset)
			if v.Direction == "capture" {
				rc = C.snd_mixer_selem_set_capture_volume_all(elem, raw)
			} else {
				rc = C.snd_mixer_selem_set_playback_volume_all(elem, raw)
			}
		}
		if rc < 0 {
			return mixerError("write volume", rc)
		}
		var err error
		value, err = readSimpleVolume(v, elem, min, max)
		return err
	})
	if err == nil && !found {
		err = ErrVolumeNotFound
	}
	return value, err
}
