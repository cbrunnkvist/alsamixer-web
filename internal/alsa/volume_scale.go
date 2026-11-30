package alsa

import "math"

type volumeScale struct {
	min, max  float64
	muteFloor bool
}

func selectDBScale(minDB, maxDB float64, hasRange, muteFloor bool) (volumeScale, bool) {
	return volumeScale{min: minDB, max: maxDB, muteFloor: muteFloor}, hasRange && minDB < maxDB
}

func linearFraction(value, min, max float64) float64 { return (value - min) / (max - min) }

func (s volumeScale) curved() bool { return s.muteFloor || s.max-s.min > 2400 }

func (s volumeScale) floor() float64 {
	if s.muteFloor {
		return 0
	}
	return math.Pow(10, (s.min-s.max)/6000)
}

func (s volumeScale) normalized(db float64) float64 {
	if !s.curved() {
		return linearFraction(db, s.min, s.max)
	}
	floor := s.floor()
	return (math.Pow(10, (db-s.max)/6000) - floor) / (1 - floor)
}

func (s volumeScale) target(fraction float64) float64 {
	if !s.curved() {
		return s.min + math.RoundToEven(fraction*(s.max-s.min))
	}
	floor := s.floor()
	return s.max + math.RoundToEven(6000*math.Log10(floor+fraction*(1-floor)))
}
