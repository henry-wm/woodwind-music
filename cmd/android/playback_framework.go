package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NSGo v0.3.0 ties Video playback and progress callbacks to the Android view.
// The packaged host opts out of the visibility pause for its service-owned
// view. Progress goes through the main looper even after the view detaches.
// The host also owns audio focus for PCM and receives its routed device.
func stagePlaybackFrameworkSource(source, stage string) (string, error) {
	name := filepath.Base(source)
	type replacement struct {
		old, new string
		count    int
	}
	var edits []replacement
	switch name {
	case "NsgoView.java":
		edits = []replacement{
			{"new AudioOutput(context.getApplicationContext(), this::write)", "new AudioOutput(context.getApplicationContext(), this::write, managesAudioOutputFocus(), this::onAudioOutputRouteChanged)", 1},
			{"    private void pauseVideos() {", `    protected boolean keepsVideosPlayingInBackground() { return false; }
    protected boolean managesAudioOutputFocus() { return true; }
    protected void onAudioOutputRouteChanged(android.media.AudioDeviceInfo route) {}

    private void pauseVideos() {
        if (keepsVideosPlayingInBackground()) return;`, 1},
		}
	case "AudioOutput.java":
		edits = []replacement{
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
	case "VideoNode.java":
		edits = []replacement{
			{"    private final Runnable progress = this::progress;", `    private final android.os.Handler progressHandler = new android.os.Handler(android.os.Looper.getMainLooper());
    private final Runnable progress = this::progress;`, 1},
			{"removeCallbacks(progress);", "progressHandler.removeCallbacks(progress);", 4},
			{"postDelayed(progress,", "progressHandler.postDelayed(progress,", 2},
			{"post(progress);", "progressHandler.post(progress);", 1},
		}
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
			return "", fmt.Errorf("NSGo Android playback patch no longer matches %s: %q", name, edit.old)
		}
		text = strings.ReplaceAll(text, edit.old, edit.new)
	}
	path := filepath.Join(stage, name)
	return path, os.WriteFile(path, []byte(text), 0600)
}
