package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/HengWh/woodwind-music/internal/player"
)

func TestReplayGainSettingsMigration(t *testing.T) {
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
}

func TestGlobalEqualizerSettingsMigration(t *testing.T) {
	bass := equalizerProfile{Preset: "bass", Gains: eqGains{7, 6, 4, 2}}
	vocal := equalizerProfile{Preset: "vocal", Gains: eqGains{-3, -2, -1, 0, 2, 4, 4, 2, 0, -1}}
	custom := equalizerProfile{Preset: "custom", Gains: eqGains{5, 6, 1}}
	flat := equalizerProfile{Preset: "flat"}

	for _, tc := range []struct {
		name   string
		legacy map[string]equalizerProfile
		global equalizerProfile
		want   equalizerProfile
	}{
		{name: "old default", legacy: map[string]equalizerProfile{"": vocal, "headphones": bass}, want: vocal},
		{name: "one old profile", legacy: map[string]equalizerProfile{"headphones": bass}, want: bass},
		{name: "same old profiles", legacy: map[string]equalizerProfile{"headphones": bass, "speakers": bass}, want: bass},
		{name: "conflicting old profiles", legacy: map[string]equalizerProfile{"headphones": bass, "speakers": vocal}, want: flat},
		{name: "saved global profile", legacy: map[string]equalizerProfile{"": vocal}, global: bass, want: bass},
		{name: "built-in preset uses catalog gains", global: equalizerProfile{Preset: "bass", Gains: eqGains{-9}}, want: bass},
		{name: "saved global custom profile", legacy: map[string]equalizerProfile{"": vocal}, global: custom, want: flat},
		{name: "old default custom profile", legacy: map[string]equalizerProfile{"": custom, "headphones": bass}, want: flat},
		{name: "unknown preset", global: equalizerProfile{Preset: "unknown", Gains: eqGains{6}}, want: flat},
		{name: "no saved preset", want: flat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			data, err := json.Marshal(struct {
				Crossfade int                         `json:"crossfadeSeconds"`
				Legacy    map[string]equalizerProfile `json:"equalizer"`
				Global    equalizerProfile            `json:"equalizerProfile,omitzero"`
			}{Crossfade: 12, Legacy: tc.legacy, Global: tc.global})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "settings.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			a := &app{set: loadSettings(dir)}
			if got := a.currentEqualizerPreset().profile(); a.set.Crossfade != 12 || got != tc.want {
				t.Fatalf("loaded crossfade=%d and equalizer=%+v, want 12 and %+v", a.set.Crossfade, got, tc.want)
			}
			a.set.save()
			a.set = loadSettings(dir)
			if got := a.currentEqualizerPreset().profile(); got != tc.want {
				t.Fatalf("equalizer after saving and reopening = %+v, want %+v", got, tc.want)
			}
		})
	}
}
