package app

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/audio"
	audiostream "github.com/nsgo-dev/nsgo/audio/stream"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/player"
)

// audioOutput uses NSGo's long-form player and stream adapter across desktop
// and Android. Each track owns its player and fade timer.
type audioOutput struct {
	cx         *core.Scope
	track      *core.Scope
	current    *audio.Player
	input      *audiostream.Input
	volume     float64
	speed      float64
	level      float64
	paused     bool
	wasPlaying bool
	stop       func() bool
}

func newAudioOutput(cx *core.Scope) *audioOutput {
	return &audioOutput{cx: cx, volume: 1, speed: 1, level: 1}
}

func (o *audioOutput) Open(source string, paused bool, events player.NativeEvents) {
	o.OpenFallbackStream(music.Stream{URL: source}, 0, paused, events)
}

func (o *audioOutput) OpenWithHeaders(source string, headers map[string]string, paused bool, events player.NativeEvents) {
	o.OpenFallbackStream(music.Stream{URL: source, Headers: headers}, 0, paused, events)
}

func (o *audioOutput) OpenFallbackStream(st music.Stream, at time.Duration, paused bool, events player.NativeEvents) {
	o.Close()
	o.cx.Run(func() { o.track = o.cx.Child() })
	src := audio.Source{URI: st.URL}
	if needsStreamAdapter(o.cx.Env().OS(), st) {
		spec := audiostream.Source{
			URI:     st.URL,
			Headers: mapToHTTPHeader(st.Headers),
		}
		if st.OpenAudio != nil && !strings.HasPrefix(st.URL, "content://") {
			spec.URI = ""
			spec.OpenReader = st.OpenAudio
			if st.Type != "" {
				spec.Name = "audio." + st.Type
			}
		}
		input, err := audiostream.Open(o.track.Context(), spec)
		if err != nil {
			o.Close()
			events.Error(err)
			return
		}
		o.input = input
		src = input.Source
	}
	var p *audio.Player
	p = audio.NewPlayer(o.track, src, audio.PlayerOptions{
		ProgressInterval: 200 * time.Millisecond,
		OnLoad:           events.Loaded,
		OnProgress: func(pos, dur time.Duration) {
			if events.Progress != nil {
				events.Progress(pos, dur)
			}
			if o.current != p || o.paused || o.stop != nil || !o.wasPlaying {
				return
			}
			if p.State() == audio.PlayerPaused {
				o.wasPlaying = false
				if dur > 0 && pos >= dur-500*time.Millisecond {
					if events.Ended != nil {
						events.Ended()
					}
				} else {
					o.paused = true
					if events.Interrupted != nil {
						events.Interrupted()
					}
				}
			}
		},
		OnBuffer: events.Buffer,
		OnEnd:    events.Ended,
		OnError:  events.Error,
	})
	o.current = p
	o.level, o.paused, o.wasPlaying = 1, paused, false
	o.applyVolume()
	o.current.SetRate(float32(o.speed))
	if at > 0 {
		o.current.Seek(at)
	}
	if paused {
		o.current.Preload()
	} else {
		o.playCurrent()
	}
}

func (o *audioOutput) playCurrent() {
	p := o.current
	if p == nil {
		return
	}
	p.Play(func(err error) {
		if err == nil && o.current == p && !o.paused {
			o.wasPlaying = true
		}
	})
}

func needsStreamAdapter(osName core.OS, st music.Stream) bool {
	if st.OpenAudio != nil && !strings.HasPrefix(st.URL, "content://") {
		return true
	}
	if len(st.Headers) > 0 {
		return true
	}
	if osName == core.OSAndroid && strings.HasPrefix(strings.ToLower(st.URL), "http://") {
		u, _ := url.Parse(st.URL)
		if u != nil && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" && u.Hostname() != "localhost" {
			return true
		}
	}
	return false
}

func mapToHTTPHeader(headers map[string]string) http.Header {
	if len(headers) == 0 {
		return nil
	}
	out := make(http.Header, len(headers))
	for k, v := range headers {
		out.Set(k, v)
	}
	return out
}

func (o *audioOutput) SetPaused(paused bool) {
	p := o.current
	if p == nil || o.paused == paused {
		return
	}
	o.paused = paused
	if paused {
		o.wasPlaying = false
	}
	o.cancelFade()
	if o.cx.Env().OS() == core.OSAndroid {
		if paused {
			p.Pause()
		} else {
			o.level = 1
			o.applyVolume()
			o.playCurrent()
		}
		return
	}
	if paused {
		if p.State() == audio.PlayerPlaying {
			o.fade(0, 180*time.Millisecond, p.Pause)
		} else {
			p.Pause()
		}
		return
	}
	if p.State() != audio.PlayerPlaying {
		o.level = 0
		o.applyVolume()
	}
	o.playCurrent()
	o.fade(1, 260*time.Millisecond, nil)
}

func (o *audioOutput) fade(to float64, duration time.Duration, done func()) {
	track := o.track
	start, from := track.Now(), o.level
	var tick func()
	tick = func() {
		fraction := min(1, float64(track.Now().Sub(start))/float64(duration))
		o.level = from + (to-from)*fraction
		o.applyVolume()
		if fraction == 1 {
			o.stop = nil
			if done != nil {
				done()
			}
			return
		}
		// Transport buttons rebuild when playRev changes. Keep the fade timer
		// on the track scope so disposing that button does not cancel pausing
		// or leave resumed audio muted.
		track.Run(func() { o.stop = track.AfterFunc(16*time.Millisecond, tick) })
	}
	tick()
}

func (o *audioOutput) cancelFade() {
	if o.stop != nil {
		o.stop()
		o.stop = nil
	}
}

func (o *audioOutput) SetVolume(volume float64) {
	o.volume = volume
	o.applyVolume()
}

func (o *audioOutput) applyVolume() {
	if o.current == nil {
		return
	}
	volume := float32(o.volume * o.level)
	// NSGo's SetVolume treats zero as the default; use the mute control.
	if volume == 0 {
		o.current.SetMuted(true)
		return
	}
	o.current.SetVolume(volume)
	o.current.SetMuted(false)
}

func (o *audioOutput) SetSpeed(speed float64) {
	o.speed = speed
	if o.current != nil {
		o.current.SetRate(float32(speed))
	}
}

func (o *audioOutput) Seek(position time.Duration) {
	if o.current != nil {
		o.current.Seek(position)
	}
}

func (o *audioOutput) Close() {
	o.cancelFade()
	o.wasPlaying = false
	if o.track != nil {
		o.track.Dispose()
		o.track, o.current = nil, nil
	}
	if o.input != nil {
		o.input.Close()
		o.input = nil
	}
}
