package player

import (
	"math"

	"github.com/HengWh/woodwind-music/internal/music"
)

type ReplayGainMode string

const (
	ReplayGainOff   ReplayGainMode = "off"
	ReplayGainTrack ReplayGainMode = "track"
	ReplayGainAlbum ReplayGainMode = "album"
)

// RefreshReplayGain updates a loaded track when the user changes the mode.
func (p *Player) RefreshReplayGain() { p.applyGain() }

// Keep the existing +4 dB preamp for compatibility with the track setting.
const normPreamp = 4

func replayGain(st *music.Stream, mode ReplayGainMode) float64 {
	if st == nil || mode == ReplayGainOff {
		return 1
	}
	gain, peak := st.Gain, st.Peak
	if mode == ReplayGainAlbum && st.AlbumGain != nil {
		gain, peak = *st.AlbumGain, st.AlbumPeak
	} else if !st.GainValid && gain == 0 && peak <= 0 {
		return 1
	}
	if math.IsNaN(gain) || math.IsInf(gain, 0) {
		return 1
	}
	if math.IsNaN(peak) || math.IsInf(peak, 0) || peak <= 0 {
		// Without measured peak information, assume full-scale audio.
		peak = 1
	}
	return min(math.Pow(10, (gain+normPreamp)/20), 1/peak)
}
