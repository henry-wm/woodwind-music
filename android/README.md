# Android

Wood & Wind Music uses NSGo's standard standalone Android package with no custom Java host or custom APK builder.

## Capabilities provided by NSGo

- **Audio & gapless PCM pipeline**: `audio/sequence`, `audio/sequence/codec` (MP3, FLAC, Ogg Vorbis, AAC-LC, WAV), `audio/sequence.Equalizer` / `ReplayGain` / `VolumeRamp`, and `audio/stream` + `audio.Player` for authenticated streams and fallback formats.
- **Background playback & system media controls**: enabled via `android.background_audio: true` and `android.loopback_cleartext: true` in `nsgo.yaml`, backed by NSGo's `NowPlaying` (`MediaSession`) and `PlaybackService` (`mediaPlayback` foreground service).
- **Local library SAF grants**: persisted document trees managed through NSGo's `PickDirectories(..., Persist: true)`, `OpenDirectory`, and `ReleaseDirectory`.

## Build and install

```sh
go tool nsgo build -target android_arm64
```

Keep `.nsgo/android/debug.pem` backed up (or configure `sign.keystore` for store releases) so updates with the same app ID (`dev.oneo.nsgo.music`) and a higher `build_number` upgrade existing installations in place without losing library data, plugins, or SAF grants.

## Verification

From the repository root:

```sh
go run scripts/test-quiet.go
go tool nsgo check -target macos_arm64,windows_x64,android_arm64
```
