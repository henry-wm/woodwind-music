package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type frameworkEdit struct {
	old, new string
	count    int
}

// NSGo v0.5.0 includes native background video playback support, while the
// packaged host still owns audio focus for PCM and receives its routed device.
func stagePlaybackFrameworkSource(source, stage string) (string, error) {
	name := filepath.Base(source)
	var edits []frameworkEdit
	switch name {
	case "NsgoView.java":
		edits = []frameworkEdit{
			{"new AudioOutput(context.getApplicationContext(), this::write)", "new AudioOutput(context.getApplicationContext(), this::write, managesAudioOutputFocus(), this::onAudioOutputRouteChanged)", 1},
			{"    private void pauseHiddenVideos() {", `    protected boolean managesAudioOutputFocus() { return true; }
    protected void onAudioOutputRouteChanged(android.media.AudioDeviceInfo route) {}

    private void pauseHiddenVideos() {`, 1},
		}
	case "AudioOutput.java":
		edits = []frameworkEdit{
			{"    private final Writer out;", `    private final Writer out;
    private final boolean managesFocus;
    private final java.util.function.Consumer<AudioDeviceInfo> routeChanged;`, 1},
			{"    AudioOutput(Context context, Writer out) {", `    AudioOutput(Context context, Writer out, boolean managesFocus, java.util.function.Consumer<AudioDeviceInfo> routeChanged) {
        this.managesFocus = managesFocus;
        this.routeChanged = routeChanged;`, 1},
			{"        private void requestFocus(int gen) {", `        private void requestFocus(int gen) {
            if (!managesFocus) return;`, 1},
			{"            if (!hearsNoisy) {", "            if (managesFocus && !hearsNoisy) {", 1},
			{"                routedDeviceId = routed.getId();", `                routedDeviceId = routed.getId();
                mainHandler.post(() -> routeChanged.accept(routed));`, 1},
			{"                    int devId = dev.getId();", `                    int devId = dev.getId();
                    routeChanged.accept(dev);`, 1},
			{"                        scheduleInterrupt(generation, \"audio output route changed\", false);", "                        if (managesFocus) scheduleInterrupt(generation, \"audio output route changed\", false);", 2},
		}
	case "Backdrop.java":
		edits = backdropFrameworkEdits
	default:
		return source, nil
	}

	raw, err := os.ReadFile(source)
	if err != nil {
		return "", err
	}
	text := string(raw)
	for _, edit := range edits {
		if strings.Count(text, edit.old) != edit.count {
			anchor, _, _ := strings.Cut(edit.old, "\n")
			return "", fmt.Errorf("NSGo Android patch no longer matches %s: %q", name, strings.TrimSpace(anchor))
		}
		text = strings.ReplaceAll(text, edit.old, edit.new)
	}
	path := filepath.Join(stage, name)
	return path, os.WriteFile(path, []byte(text), 0600)
}
