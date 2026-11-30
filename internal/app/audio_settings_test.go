package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/HengWh/woodwind-music/internal/pcmplay"
	"github.com/HengWh/woodwind-music/internal/player"
)

func TestAudioSettingsMigrationAndProfiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "settings.json")
	for value, want := range map[string]player.ReplayGainMode{
		`{"normalize":false}`:                      player.ReplayGainOff,
		`{"normalize":true}`:                       player.ReplayGainTrack,
		`{"normalize":false,"replayGain":"album"}`: player.ReplayGainAlbum,
	} {
		if err := os.WriteFile(file, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		if got := loadSettings(dir).ReplayGain; got != want {
			t.Errorf("settings %s: ReplayGain %q, want %q", value, got, want)
		}
	}
	s := loadSettings(dir)
	bass := equalizerProfile{Preset: "bass", Gains: pcmplay.Gains{7, 6, 4, 2}}
	vocal := equalizerProfile{Preset: "vocal", Gains: pcmplay.Gains{0, 0, 0, 0, 2, 4}}
	s.Crossfade, s.Equalizer = 12, map[string]equalizerProfile{"headphones": bass, "speakers": vocal}
	s.save()
	a := &app{set: loadSettings(dir), audioRoute: "headphones"}
	if a.set.Crossfade != 12 || a.equalizerProfile() != bass {
		t.Fatalf("headphone settings: %d, %+v", a.set.Crossfade, a.equalizerProfile())
	}
	a.audioRoute = "speakers"
	if a.equalizerProfile() != vocal {
		t.Fatalf("speaker settings: %+v", a.equalizerProfile())
	}
	a.audioRoute = "other"
	if p := a.equalizerProfile(); p.Preset != "flat" || p.Gains != (pcmplay.Gains{}) {
		t.Fatalf("unconfigured output: %+v", p)
	}
}
