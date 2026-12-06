package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/HengWh/woodwind-music/internal/app"
	"github.com/HengWh/woodwind-music/internal/local"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/player"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// syncsafe is an ID3 size.
func syncsafe(n int) []byte {
	return []byte{byte(n>>21) & 0x7f, byte(n>>14) & 0x7f, byte(n>>7) & 0x7f, byte(n) & 0x7f}
}

// id3Frame is an ID3v2.3 frame.
func id3Frame(id string, data []byte) []byte {
	var b bytes.Buffer
	b.WriteString(id)
	binary.Write(&b, binary.BigEndian, uint32(len(data)))
	b.Write([]byte{0, 0})
	b.Write(data)
	return b.Bytes()
}

// id3Text is an ID3 text frame in UTF-8.
func id3Text(id, s string) []byte { return id3Frame(id, append([]byte{3}, []byte(s)...)) }

// albumArt draws an original, layered landscape from a small color palette.
func albumArt(seed int) []byte {
	type coverPalette struct {
		sky, horizon, sun, far, near color.RGBA
	}
	palettes := []coverPalette{
		{color.RGBA{30, 53, 92, 255}, color.RGBA{153, 168, 192, 255}, color.RGBA{251, 222, 181, 255}, color.RGBA{52, 81, 105, 255}, color.RGBA{19, 41, 57, 255}},
		{color.RGBA{91, 53, 84, 255}, color.RGBA{224, 147, 117, 255}, color.RGBA{255, 221, 162, 255}, color.RGBA{113, 63, 87, 255}, color.RGBA{51, 32, 56, 255}},
		{color.RGBA{64, 101, 96, 255}, color.RGBA{190, 202, 153, 255}, color.RGBA{245, 234, 180, 255}, color.RGBA{78, 119, 100, 255}, color.RGBA{34, 68, 62, 255}},
		{color.RGBA{57, 48, 105, 255}, color.RGBA{175, 148, 191, 255}, color.RGBA{247, 215, 209, 255}, color.RGBA{87, 77, 129, 255}, color.RGBA{37, 34, 68, 255}},
	}
	p := palettes[seed%len(palettes)]
	mix := func(a, b color.RGBA, f float64) color.RGBA {
		blend := func(x, y uint8) uint8 { return uint8(float64(x)*(1-f) + float64(y)*f) }
		return color.RGBA{blend(a.R, b.R), blend(a.G, b.G), blend(a.B, b.B), 255}
	}
	const size = 440
	im := image.NewRGBA(image.Rect(0, 0, size, size))
	phase := float64(seed) * .9
	for x := range size {
		u := float64(x) / size
		far := .62 + .07*math.Sin(u*9+phase) + .035*math.Cos(u*18-phase)
		middle := .74 + .06*math.Sin(u*7-phase) + .03*math.Cos(u*20+phase)
		near := .86 + .06*math.Sin(u*8+phase) + .025*math.Cos(u*23)
		for y := range size {
			v := float64(y) / size
			pixel := mix(p.sky, p.horizon, min(1, v*1.45))
			distance := math.Hypot(u-(.32+float64(seed%3)*.15), v-.36)
			if distance < .113 {
				pixel = mix(p.sun, pixel, max(0, (distance-.110)/.003))
			}
			switch {
			case v > near:
				pixel = p.near
			case v > middle:
				pixel = mix(p.far, p.near, .52)
			case v > far:
				pixel = mix(p.far, p.horizon, .16)
			}
			im.SetRGBA(x, y, pixel)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	return b.Bytes()
}

// taggedWAV writes two minutes of silence and an ID3 cover for the local scanner.
func taggedWAV(t *testing.T, path, title, artist, album string, art []byte) {
	t.Helper()
	var frames bytes.Buffer
	frames.Write(id3Text("TIT2", title))
	frames.Write(id3Text("TPE1", artist))
	frames.Write(id3Text("TALB", album))
	apic := append([]byte{0}, []byte("image/png\x00")...)
	apic = append(apic, 3, 0)
	apic = append(apic, art...)
	frames.Write(id3Frame("APIC", apic))

	var tag bytes.Buffer
	tag.WriteString("ID3\x03\x00\x00")
	tag.Write(syncsafe(frames.Len()))
	tag.Write(frames.Bytes())

	const rate = 8000
	const silentBytes = rate * 2 * 120
	var wav bytes.Buffer
	wav.WriteString("RIFF")
	binary.Write(&wav, binary.LittleEndian, uint32(36+silentBytes+8+tag.Len()+tag.Len()%2))
	wav.WriteString("WAVEfmt ")
	for _, field := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		binary.Write(&wav, binary.LittleEndian, field)
	}
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(silentBytes))
	wav.Write(make([]byte, silentBytes))
	wav.WriteString("id3 ")
	binary.Write(&wav, binary.LittleEndian, uint32(tag.Len()))
	wav.Write(tag.Bytes())
	if tag.Len()%2 != 0 {
		wav.WriteByte(0)
	}
	if err := os.WriteFile(path, wav.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lrc writes timed lyrics beside a track.
func lrc(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestShots captures the public README with an isolated, original local catalog.
func TestShots(t *testing.T) {
	if os.Getenv("WOOD_WIND_SHOTS") == "" {
		t.Skip("set WOOD_WIND_SHOTS=1 to save screenshots")
	}
	for _, phone := range []bool{false, true} {
		name := "desktop"
		if phone {
			name = "phone"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", screenshotLibrary(t))
			width, height := core.Points(1180), core.Points(780)
			if phone {
				width, height = 390, 844
			}
			ui := nsgotest.Start(t, app.Root, nsgotest.Size(width, height))
			if phone && runtime.GOOS != "android" {
				ui.SetEnvironment(core.Environment{OS: core.OSAndroid, Locale: "zh-CN", ReduceMotion: true, SafeArea: core.Edges{Top: 24, Bottom: 24}})
			}
			ui.WaitUntil(6*time.Second, func() bool { return ui.Exists("text:雾散之前") })
			ui.Advance(750 * time.Millisecond)
			if !phone {
				ui.Screenshot("home")
				return
			}
			ui.Screenshot("android-home")
			ui.Press("id:bar-open")
			ui.Find("id:phone-toggle-lyrics")
			ui.Advance(500 * time.Millisecond)
			ui.Screenshot("android-player")
			ui.Press("id:phone-toggle-lyrics")
			ui.WaitUntil(5*time.Second, func() bool { return ui.Exists("text:山风把树影吹向河面") })
			ui.Advance(500 * time.Millisecond)
			ui.Screenshot("android-lyrics")
		})
	}
}

func screenshotLibrary(t *testing.T) string {
	t.Helper()
	data, folder := t.TempDir(), t.TempDir()
	albums := []struct {
		name   string
		artist string
		songs  []string
	}{
		{"山脊微光", "拾松", []string{"雾散之前", "沿着河湾"}},
		{"向晚来信", "南汀", []string{"暮色靠岸", "灯下慢行"}},
		{"松针落雨", "栖叶", []string{"石阶上的雨", "树梢回声"}},
		{"远处有灯", "泊川", []string{"风停于此", "蓝色车窗"}},
	}
	for i, album := range albums {
		art := albumArt(i)
		for _, song := range album.songs {
			taggedWAV(t, filepath.Join(folder, song+".wav"), song, album.artist, album.name, art)
		}
	}
	lrc(t, filepath.Join(folder, "雾散之前.lrc"), "[00:30.00]潮水还在石缝里低语\n[00:37.00]山风把树影吹向河面\n[00:48.00]我把清晨叠进纸船\n[00:58.00]让它沿着微光漂远\n[01:08.00]等飞鸟穿过未醒的山谷\n[01:18.00]再把余下的路慢慢走完\n")

	src := local.New(data)
	src.AddFolders(folder)
	deadline := time.Now().Add(8 * time.Second)
	for src.Scanning() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if src.Scanning() || src.TrackCount() != 8 {
		src.Close()
		t.Fatal("could not scan the screenshot tracks")
	}
	result, err := src.Browse("songs")
	if err != nil || len(result.Sections) != 1 {
		src.Close()
		t.Fatalf("could not read the screenshot tracks: %v", err)
	}
	tracks := result.Sections[0].Tracks
	first := slices.IndexFunc(tracks, func(track music.Track) bool { return track.Name == "雾散之前" })
	if first < 0 {
		src.Close()
		t.Fatal("missing the screenshot's featured track")
	}
	tracks[0], tracks[first] = tracks[first], tracks[0]
	order := make([]int, len(tracks))
	for i := range tracks {
		order[i] = i
		src.Played(tracks[len(tracks)-1-i])
	}
	src.Close()

	saved, err := json.Marshal(player.Session{Queue: tracks, Order: order, Position: 42_000, Speed: 1})
	if err != nil {
		t.Fatal(err)
	}
	lrc(t, filepath.Join(data, "session.json"), string(saved))
	lrc(t, filepath.Join(data, "settings.json"), `{"appearance":"light","language":"zh-CN"}`)
	return data
}
