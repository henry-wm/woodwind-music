package app

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type discoverHomeSource struct {
	music.Source
	mu       sync.Mutex
	home     *music.Browse
	browses  map[string]*music.Browse
	errs     map[string]error
	calls    map[string]int
	stations []music.Station
	stream   string
	art      string
}

func (s *discoverHomeSource) Info() music.Info {
	return music.Info{
		ID:   "discover-home",
		Name: "酷狗概念版",
		Navigation: []music.NavItem{
			{Builtin: "home"},
			{Title: "每日推荐", Page: "daily", Icon: "calendar"},
			{Title: "排行榜", Page: "charts", Icon: "chart"},
			{Title: "私人 FM", Builtin: "stations", Icon: "radio"},
			{Builtin: "liked"},
			{Title: "最近播放", Page: "recent", Icon: "star"},
		},
	}
}

func (s *discoverHomeSource) Can(cap string) bool {
	switch cap {
	case "home", "browse", "stations", "stationNext", "liked", "playlists":
		return true
	default:
		return false
	}
}

func (s *discoverHomeSource) Home() (*music.Browse, error) {
	return s.home, nil
}

func (s *discoverHomeSource) Browse(page string) (*music.Browse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.calls == nil {
		s.calls = map[string]int{}
	}
	s.calls[page]++
	if err := s.errs[page]; err != nil {
		return nil, err
	}
	if b, ok := s.browses[page]; ok {
		return b, nil
	}
	return nil, errors.New("unknown page: " + page)
}

func (s *discoverHomeSource) Stations() ([]music.Station, error) {
	return s.stations, nil
}

func (s *discoverHomeSource) StationNext(id string) ([]music.Track, error) {
	return []music.Track{{
		ID:       "fm-track-1",
		Source:   s.Info().ID,
		Name:     "夏夜漫游",
		Artists:  []music.Artist{{Name: "木听风"}},
		Album:    music.Album{Name: "漫游专辑", ImageURL: s.art},
		Duration: 60000,
	}}, nil
}

func (s *discoverHomeSource) Stream(string, string) (*music.Stream, error) {
	return &music.Stream{URL: s.stream, Type: "wav"}, nil
}

func (s *discoverHomeSource) Playlists() ([]music.Playlist, error) { return nil, nil }
func (s *discoverHomeSource) Liked(int) (*music.Page, error)       { return &music.Page{}, nil }

func makeDiscoverHomeSource(t *testing.T, base music.Source) *discoverHomeSource {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	art := music.FileURL(filepath.Join(filepath.Dir(file), "../../resources/icon.png"))
	wavPath := filepath.Join(t.TempDir(), "fm.wav")
	writeToneWAV(t, wavPath)
	wav, err := os.ReadFile(wavPath)
	if err != nil {
		t.Fatal(err)
	}
	wav = append(wav[:44:44], bytes.Repeat(wav[44:], 30)...)
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	binary.LittleEndian.PutUint32(wav[40:], uint32(len(wav)-44))
	if err := os.WriteFile(wavPath, wav, 0o600); err != nil {
		t.Fatal(err)
	}

	recentTracks := []music.Track{{
		ID: "recent-1", Source: "discover-home", Name: "不应出现在首页的最近歌曲",
		Artists: []music.Artist{{Name: "测试歌手"}}, Album: music.Album{ImageURL: art}, Duration: 180000,
	}}
	dailyTracks := []music.Track{
		{ID: "daily-1", Source: "discover-home", Name: "晴天微风",
			Artists: []music.Artist{{Name: "买辣椒也用券"}}, Album: music.Album{ImageURL: art}, Duration: 210000},
		{ID: "daily-2", Source: "discover-home", Name: "月下晚风"},
		{ID: "daily-3", Source: "discover-home", Name: "完整列表第三首"},
	}
	lists := []music.Playlist{{
		ID: "pl-1", Name: "傍晚散步歌单", ImageURL: art, TrackCount: 18,
	}}
	return &discoverHomeSource{
		Source: base,
		art:    art,
		stream: music.FileURL(wavPath),
		stations: []music.Station{
			{ID: "normal", Name: "私人 FM", Description: "听见更多好音乐"},
		},
		home: &music.Browse{
			Title: "酷狗概念版",
			Sections: []music.Section{
				{Title: "最近播放", MorePage: "recent", Tracks: recentTracks},
				{Title: "每日推荐", MorePage: "daily", Tracks: dailyTracks},
				{Title: "推荐歌单", Playlists: lists},
				{
					Title: "发现",
					Links: []music.Link{
						{Title: "排行榜", Page: "charts"},
						{Title: "私人 FM", Page: "fm"},
						{Title: "发现音乐", Page: "discover"},
						{Title: "有声书", Page: "audiobook"},
					},
				},
				{Title: "新歌速递", MorePage: "new", Tracks: []music.Track{{
					ID: "new-1", Source: "discover-home", Name: "新发行歌曲",
				}}},
			},
		},
		browses: map[string]*music.Browse{
			"daily": {Title: "每日推荐", Sections: []music.Section{{Tracks: dailyTracks}}},
			"charts": {
				Title: "排行榜",
				Sections: []music.Section{{
					Links: []music.Link{
						{Title: "飙升榜", Subtitle: "每天更新", ImageURL: art, Page: "rank/up"},
						{Title: "TOP 500", Subtitle: "经典热歌", ImageURL: art, Page: "rank/top500"},
					},
				}},
			},
			"audiobook": {
				Title: "有声书",
				Sections: []music.Section{{
					Shows: []music.Show{
						{ID: "book-1", Name: "三体有声剧", Publisher: "喜马拉雅", ImageURL: art},
						{ID: "book-2", Name: "明朝那些事儿", Publisher: "有声文学", ImageURL: art},
					},
				}},
			},
		},
		errs: map[string]error{},
	}
}

func TestPhoneHomeDiscoverRecommendations(t *testing.T) {
	ui, a := startPhone(t)
	src := makeDiscoverHomeSource(t, a.local)
	a.post(func() {
		a.set.Language = i18n.Chinese
		a.applyLanguage()
		a.sources.items[src.Info().ID] = src
		a.switchSource(src.Info().ID)
	})
	ui.WaitUntil(2*time.Second, func() bool {
		return !a.homeBusy && a.browses["charts"] != nil && a.browses["charts"].browse != nil &&
			a.browses["audiobook"] != nil && a.browses["audiobook"].browse != nil
	})
	ui.Settle()

	for _, selector := range []string{
		"text:最近播放", "text:不应出现在首页的最近歌曲", "text:新歌速递", "id:track-new-1",
		"text:发现音乐", "id:phone-link-discover", "id:phone-link-fm", "id:daily",
		"text:精选歌曲", "id:track-daily-3",
	} {
		if ui.Exists(selector) {
			t.Errorf("unexpected item on phone Discover: %s", selector)
		}
	}
	ui.Find("text:猜你喜欢")
	ui.Find("id:phone-fm-emblem")
	ui.Find("id:phone-daily-more >> text:查看全部")
	ui.Find("id:track-daily-2")

	// The FM hero leads into the daily preview, then playlists, charts and audiobooks.
	var bottom core.Points
	for _, selector := range []string{
		"id:phone-fm-card", "text:每日推荐", "id:track-daily-1", "text:推荐歌单", "text:排行榜", "text:有声书",
	} {
		bounds := reviewBounds(ui.Find(selector))
		if bounds.Origin.Y < bottom-1 {
			t.Fatalf("%s overlaps the preceding section: %+v", selector, bounds)
		}
		bottom = bounds.Origin.Y + bounds.Size.Height
	}
	ui.Find("text:飙升榜")
	ui.Find("text:TOP 500")
	ui.Find("text:三体有声剧")
	ui.Find("text:明朝那些事儿")

	ui.Press("id:phone-daily-more")
	ui.WaitUntil(time.Second, func() bool { return ui.Exists("text:完整列表第三首") })
	ui.Back()
	ui.Find("id:phone-fm-card")

	// Tapping the play button on Guess You Like starts Private FM in place without leaving home.
	ui.Press("id:phone-fm-play")
	ui.WaitUntil(2*time.Second, func() bool {
		return a.pl.Current() != nil && a.pl.Current().ID == "fm-track-1" && a.pl.Playing() && !a.pl.Loading()
	})
	ui.Settle()
	if r := a.route.GetUntracked(); r.page != pageHome {
		t.Fatalf("tapping FM play should stay on home, navigated to %+v", r)
	}
	ui.Find("text:夏夜漫游 · 木听风")
	art := artworkViews(ui.Find("id:phone-fm-card"))
	if len(art) != 1 {
		t.Fatalf("FM hero should show the current song cover: %d images", len(art))
	}
	ui.Press("id:phone-fm-play")
	ui.WaitUntil(time.Second, func() bool { return !a.pl.Playing() })
	got := artworkViews(ui.Find("id:phone-fm-card"))
	if len(got) != 1 {
		t.Fatalf("pausing FM should retain the hero cover: %d images", len(got))
	}
	if got[0].Image.Source.URI == art[0].Image.Source.URI && got[0].ID != art[0].ID {
		t.Fatalf("pausing FM replaced the hero artwork: %d → %d", art[0].ID, got[0].ID)
	}

	// Small screen + large font keeps Guess You Like card and play button within safe bounds.
	ui.Resize(320, 568)
	ui.SetEnvironment(core.Environment{OS: core.OSAndroid, Locale: "zh-CN", FontScale: 1.5, SafeArea: core.Edges{Top: 24, Bottom: 24}})
	ui.Settle()
	phoneWithin(t, ui, "phone-fm-card", 320, 568)
	phoneWithin(t, ui, "phone-fm-play", 320, 568)

	// Tapping the card body opens the full Private FM station page.
	ui.Press("id:phone-fm-card")
	ui.WaitUntil(2*time.Second, func() bool { return a.route.GetUntracked().page == pageStations })
}

func TestPhoneHomeExpandedFallbackAndCustomCoverlessLink(t *testing.T) {
	ui, a := startPhone(t)
	src := makeDiscoverHomeSource(t, a.local)
	src.errs["charts"] = errors.New("network timeout")
	src.home.Sections[3].Links = append(src.home.Sections[3].Links, music.Link{Title: "电音专区", Page: "edm"})
	a.post(func() {
		a.set.Language = i18n.Chinese
		a.applyLanguage()
		a.sources.items[src.Info().ID] = src
		a.switchSource(src.Info().ID)
	})
	ui.WaitUntil(2*time.Second, func() bool {
		return !a.homeBusy && a.browses["charts"] != nil && a.browses["charts"].err != "" &&
			a.browses["audiobook"] != nil && a.browses["audiobook"].browse != nil
	})
	ui.Settle()

	// Failed charts expansion falls back to a compact icon entry tile, still clickable.
	chartFallback := reviewBounds(ui.Find("id:phone-link-charts"))
	if chartFallback.Size.Height > 90 {
		t.Fatalf("charts fallback should stay compact, got %+v", chartFallback)
	}
	// Other custom coverless links render as compact tiles rather than 142x142 empty cover cards.
	edmTile := reviewBounds(ui.Find("id:phone-link-edm"))
	if edmTile.Size.Height > 90 {
		t.Fatalf("custom coverless link should stay compact, got %+v", edmTile)
	}
	ui.Press("id:phone-link-charts")
	ui.WaitUntil(time.Second, func() bool {
		r := a.route.GetUntracked()
		return r.page == pageBrowse && r.id == "charts"
	})

	// Switching back to local music removes Guess You Like and never prefetches browse pages.
	a.post(func() { a.switchSource("local") })
	ui.WaitUntil(time.Second, func() bool { return a.source() == a.local && !a.homeBusy })
	ui.Settle()
	if ui.Exists("id:phone-fm-card") {
		t.Fatal("local music home should not show the online FM card")
	}
}

func TestDesktopHomeCoverlessLinksRenderCompactAndKeepSections(t *testing.T) {
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", t.TempDir())
	var a *app
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = newApp(cx)
		return a.view(cx)
	}, nsgotest.Size(1180, 780), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Locale: "zh-CN", ReduceMotion: true}))
	ui.WaitUntil(time.Second, func() bool { return !a.homeBusy })

	src := makeDiscoverHomeSource(t, a.local)
	src.browses["recent"] = &music.Browse{Sections: src.home.Sections[:1]}
	a.post(func() {
		a.set.Language = i18n.Chinese
		a.applyLanguage()
		a.sources.items[src.Info().ID] = src
		a.switchSource(src.Info().ID)
		a.recordPlay(music.Track{Source: src.Info().ID, ID: "local-play", Name: "本机播放过的歌曲"})
	})
	ui.WaitUntil(2*time.Second, func() bool { return !a.homeBusy && a.home != nil })
	ui.Settle()

	ui.Find("id:desktop-home-scroll >> id:daily >> text:最近播放")
	if got := reviewBounds(ui.Find("id:daily")).Size.Height; got != dailyHeight {
		t.Fatalf("the recent tracks changed the desktop hero height to %v", got)
	}
	ui.Press("id:daily")
	ui.Find("id:track-local-play")
	ui.WaitFor("id:track-recent-1", 2*time.Second)
	if r := a.route.GetUntracked(); r.page != pageRecent {
		t.Fatalf("the recent hero opened %+v", r)
	}
	ui.Press("id:source-nav-0")
	if ui.Exists("text:不应出现在首页的最近歌曲") {
		t.Fatal("desktop home showed the account's recent tracks")
	}
	ui.Find("id:nav-recent")
	if ui.Exists("id:source-nav-5") || ui.Exists("text:酷狗概念版账号播放历史") {
		t.Fatal("desktop sidebar should only show the unified Recently Played entry")
	}
	if ui.Exists("id:source-nav-1") {
		t.Fatal("the sidebar repeats the daily picks from Home")
	}
	ui.Find("id:source-nav-2 >> text:排行榜")
	ui.Find("id:desktop-home-scroll >> text:每日推荐")
	ui.Press(`id:desktop-home-scroll >> label:"查看全部" >> nth=0`)
	ui.WaitUntil(time.Second, func() bool {
		r := a.route.GetUntracked()
		return r.page == pageBrowse && r.id == "daily"
	})
	ui.WaitFor("text:完整列表第三首", time.Second)
	ui.Press("id:source-nav-0")
	ui.Find("id:desktop-home-scroll >> text:新歌速递")
	ui.Find("id:desktop-compact-links")
	for _, id := range []string{"desktop-link-charts", "desktop-link-fm", "desktop-link-discover", "desktop-link-audiobook"} {
		bounds := reviewBounds(ui.Find("id:" + id))
		if bounds.Size.Height > 96 {
			t.Fatalf("desktop coverless link %s rendered as oversized square: %+v", id, bounds)
		}
	}
	// Desktop must not prefetch charts/audiobook on home load.
	src.mu.Lock()
	chartCalls, bookCalls := src.calls["charts"], src.calls["audiobook"]
	src.mu.Unlock()
	if chartCalls != 0 || bookCalls != 0 {
		t.Fatalf("desktop home should not prefetch mobile expanded pages: charts=%d audiobook=%d", chartCalls, bookCalls)
	}
	// Clicking a compact link still opens its browse page.
	ui.Press("id:desktop-link-charts")
	ui.WaitUntil(time.Second, func() bool {
		r := a.route.GetUntracked()
		return r.page == pageBrowse && r.id == "charts"
	})
	a.post(func() {
		a.open(route{page: pageHome})
		a.home = nil
		a.homeErr = "Offline"
		a.homeChanged()
	})
	ui.Settle()
	ui.Find("id:source-refresh")
	ui.Press("id:nav-recent")
	ui.Find("id:track-local-play")
}
