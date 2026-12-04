# Android host

Wood & Wind Music plays supported formats through the shared PCM pipeline and NSGo's Android audio output. It falls back to `core.Video` for other formats. This host adds Android's `MediaSession` and a `mediaPlayback` foreground service through NSGo's public host APIs. The build stages the Java sources from the version pinned in `go.mod` and adapts audio focus and route events for this host. It also applies the Android backdrop fix for NSGo v0.5.0 so an animated panel can open while child views retain cached blur layers.

Compile the pinned host with Android SDK Platform 36 (`android/bootstrap.sh` installs it locally). The manifest continues to support Android 9 / API 28 and target API 35.

## Build and run

On macOS Apple Silicon:

```sh
./android/bootstrap.sh
go run ./cmd/android -install -run
```

The bootstrap script downloads the official Android SDK tools, D8, and an Adoptium JDK into the ignored `.tools/android/` directory. Other development hosts can provide `ANDROID_HOME`, `JAVA_HOME`, `R8_JAR`, and `ADB` instead. The Go command first builds the NSGo executable, compiles the existing NSGo Java sources together with this host (replacing the launcher activity and staging the playback adaptations), packages the manifest/resources, aligns the APK and signs it with the project's existing NSGo debug key. It also updates the APK checksum. Use `-device SERIAL` to select a phone and `-debug` to enable `run-as` inspection during development.

The public 0.3.0 release uses `build_number: 300` (following 0.2.0's `build_number: 200`), so it upgrades earlier builds with the same app ID and signing key. Keep that key private and backed up because replacing it breaks existing installs' update path. The release APK is not debuggable and disables Android backup. Third-party plugins and their account stores are loaded only from each installation's private data, never seeded from the APK. Existing installations retain their own plugins and login state on an upgrade, and new installations start without them.

Use this command for the complete Android package. A bare `go tool nsgo build -target android_arm64` produces the framework's base package, without this playback service.

## Ownership and lifecycle

- `PlaybackRuntime` retains one `NsgoView`, its Go engine and the audio outputs. A `MutableContextWrapper` points at the current activity while attached and at the application context after detaching, so a destroyed activity is not retained by the runtime's root context.
- The foreground service retains the runtime while playing. Returning to the activity reattaches the same view. Leaving the activity saves the Go session; it does not stop the music. Pausing releases the wake lock, and five minutes of pause stops the service. A detached, idle runtime is then released.
- Go owns the queue, repeat/shuffle, lyrics and desired playback state. Java owns the notification, media session, audio focus and CPU wake lock. All media-session commands pass back to Go; no independent native queue is created.
- `DocumentLibrary` bridges persisted SAF document trees (`ACTION_OPEN_DOCUMENT_TREE` with `takePersistableUriPermission`) over NSGo's host channel (`saf.pick`, `saf.walk`, `saf.open`/`read`/`close`, `saf.readFile`, `saf.stat`, `saf.release`). Go reads tags, duration, covers, lyrics and PCM input from the chosen folder without copying audio files. The fallback streams the `content://` URI via `MediaPlayer`. Removing a SAF folder releases its persisted URI permission.
- Managed `core.Video` uses the default audio-session mode because the service requests permanent `AUDIOFOCUS_GAIN` with music attributes. Unmanaged base packages retain NSGo's normal audio-session behavior.
- Temporary focus loss pauses and records whether to resume; permanent loss and a noisy route change pause without automatically resuming. An explicit user pause cancels automatic resumption.
- The service is private, and notification actions use immutable, explicitly addressed pending intents. Media-session notifications qualify for Android's media notification exemption; no startup notification-permission prompt is required.
- A user force-stop is respected. This is not a promise to survive force-stop, reboot or an OEM's explicit process termination.

## Verification

From the repository root, `go run scripts/test-quiet.go` covers queue behavior, stale callbacks, source errors, session restore, imports, the `core.Video` protocol, media commands, focus interruption and resumption, and APK resource-table packaging. APK builds also run `apksigner verify`.

On a connected phone, verify directory selection/import, real audio progress, pause/resume and seek, next/previous/repeat, media buttons, the media notification, Home/background playback, screen-off playback, returning to the same runtime, and session restoration after reopening. Hardware Bluetooth routing and incoming calls need the corresponding device/setup.

For targeted service diagnostics (Android reports the foreground-service lifecycle and media state):

```sh
.tools/android/platform-tools/adb shell dumpsys activity service dev.oneo.nsgo.music/dev.oneo.nsgo.PlaybackService
```
