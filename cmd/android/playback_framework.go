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
// packaged host still owns audio focus for PCM.
func stagePlaybackFrameworkSource(source, stage string) (string, error) {
	name := filepath.Base(source)
	var edits []frameworkEdit
	switch name {
	case "NsgoView.java":
		edits = []frameworkEdit{
			{"new AudioOutput(context.getApplicationContext(), this::write)", "new AudioOutput(context.getApplicationContext(), this::write, managesAudioOutputFocus())", 1},
			{"    private void pauseHiddenVideos() {", `    protected boolean managesAudioOutputFocus() { return true; }

    private void pauseHiddenVideos() {`, 1},
		}
	case "AudioOutput.java":
		edits = []frameworkEdit{
			{"    private final Writer out;", `    private final Writer out;
    private final boolean managesFocus;`, 1},
			{"    AudioOutput(Context context, Writer out) {", `    AudioOutput(Context context, Writer out, boolean managesFocus) {
        this.managesFocus = managesFocus;`, 1},
			{"        private void requestFocus(int gen) {", `        private void requestFocus(int gen) {
            if (!managesFocus) return;`, 1},
			{"            if (!hearsNoisy) {", "            if (managesFocus && !hearsNoisy) {", 1},
			{"AudioDeviceInfo routed = track.getRoutedDevice();", "AudioDeviceInfo routed = managesFocus ? track.getRoutedDevice() : null;", 1},
			{"if (track != null && routingListener == null)", "if (managesFocus && track != null && routingListener == null)", 1},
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
