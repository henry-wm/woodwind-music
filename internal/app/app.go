// Package app is wood wind music, built on NSGo: the music files on this
// computer, with their tags, covers and lyrics, in one window.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"

	"github.com/HengWh/woodwind-music/internal/desktoplyrics"
	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/local"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/nowplaying"
	"github.com/HengWh/woodwind-music/internal/offline"
	"github.com/HengWh/woodwind-music/internal/player"
	"github.com/HengWh/woodwind-music/internal/plugin"
)

const appName = "wood wind music"

// Run runs the app until it quits, its music playing on in the menu bar
// when its window closes.
func Run() error {
	if err := initPlatform(); err != nil {
		log.Printf("desktop integration: %v", err)
	}
	defer shutdownPlatform()
	nsgo.Run(func(cx *core.Scope) {
		desktop.SetShutdownMode(cx, desktop.ShutdownOnExplicit)
		a := newApp(cx)
		a.openMain = func() {
			before := desktop.MainWindow(cx)
			nsgo.SetMainView(cx, a.view)
			if w := desktop.MainWindow(cx); w != before {
				a.bindMainWindow(w)
			}
		}
		a.openMain()
		a.applyAppIcon()
		desktop.OnReopen(cx, a.showMain)
	}, nsgo.WindowSize(1180, 780),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 880, MinHeight: 580}))
	return nil
}

// Root is the app's main view, for a test or a host that shows it.
func Root(cx *core.Scope) core.Node {
	a := newApp(cx)
	return a.view(cx)
}

// pageKind is which page the window shows.
type pageKind int

const (
	pageHome pageKind = iota
	pageLiked
	pagePlaylists
	pagePlaylist
	pageAlbum
	pageArtist
	pageSearch
	pageBrowse
	pageSection
	pageLibrary
	pageShows
	pageShow
	pageStations
	pageComments
	pageSavedAlbums
	pageStored
	pageRecent
)

// route identifies both the page and the source that owns its IDs.
type route struct {
	src   string
	page  pageKind
	id    string // the playlist, album, artist or browse page shown
	query string
	kind  music.SearchKind
}

// settings are the app's own, kept in settings.json in its data directory.
type settings struct {
	Source            string                `json:"source,omitempty"`
	Language          string                `json:"language"`
	Appearance        string                `json:"appearance"`
	Theme             string                `json:"theme,omitempty"`
	ThemeFrost        *int                  `json:"themeFrost,omitempty"`
	UseCustomBackdrop bool                  `json:"useCustomBackdrop,omitempty"`
	Volume            float64               `json:"volume"`
	ReplayGain        player.ReplayGainMode `json:"replayGain"`
	Crossfade         int                   `json:"crossfadeSeconds,omitempty"`
	Equalizer         equalizerProfile      `json:"equalizerProfile,omitzero"`
	Quality           string                `json:"quality"`
	CacheMB           int                   `json:"cacheMB"`
	CacheDisabled     bool                  `json:"cacheDisabled,omitempty"`
	OfflineMobile     bool                  `json:"offlineMobile,omitempty"`
	// SearchHistory keeps submitted keywords, most recent first.
	SearchHistory []string `json:"searchHistory,omitempty"`

	SongSorts  map[string]songSort `json:"songSorts,omitempty"`
	StoredSort string              `json:"storedSort,omitempty"`

	// LyricsStage shows lyrics on the stage rather than scrolling.
	LyricsStage bool `json:"lyricsStage"`
	// HotComments shows a song's top comments in its quiet parts, in place of
	// the lyrics, for sources with comments.
	HotComments bool `json:"hotComments"`
	// Fog fills Now Playing's backdrop with drifting fog of the cover's colors.
	Fog bool `json:"fog"`
	// AppIcon is where the app's icon shows on macOS (appIcons).
	AppIcon string `json:"appIcon"`
	// StageStyle is how the stage sets its lyrics: Flow, Steps or Tilt.
	StageStyle string `json:"stageStyle,omitempty"`
	// StageSparks throws sparks off each word as it is sung.
	StageSparks     bool                  `json:"stageSparks,omitempty"`
	DesktopLyrics   desktopLyricsSettings `json:"desktopLyrics"`
	DisabledPlugins []string              `json:"disabledPlugins,omitempty"`
	PluginsChecked  time.Time             `json:"pluginsChecked,omitzero"`
	PluginUpdates   map[string]string     `json:"pluginUpdates,omitempty"`
	PluginFeeds     []pluginFeedSub       `json:"pluginFeeds,omitempty"`

	path string
}

func defaultSettings() settings {
	return settings{Language: i18n.System, Appearance: "system", Theme: string(themeDefault), Volume: 0.8, ReplayGain: player.ReplayGainTrack, Quality: "high",
		CacheMB: 2048, AppIcon: "dock-and-menubar", DesktopLyrics: defaultDesktopLyricsSettings()}
}

func loadSettings(dir string) settings {
	s := defaultSettings()
	if dir == "" {
		return s
	}
	s.path = filepath.Join(dir, "settings.json")
	if b, err := os.ReadFile(s.path); err == nil {
		saved := struct {
			*settings
			LegacyNormalize *bool                       `json:"normalize"`
			LegacyEqualizer map[string]equalizerProfile `json:"equalizer"`
			ReplayGain      player.ReplayGainMode       `json:"replayGain"`
		}{settings: &s}
		_ = json.Unmarshal(b, &saved)
		if s.Equalizer.Preset == "" {
			s.Equalizer = migrateEqualizer(saved.LegacyEqualizer)
		}
		if s.Equalizer.Preset != "" {
			s.Equalizer = equalizerPresetFor(s.Equalizer.Preset).profile()
		}
		switch saved.ReplayGain {
		case player.ReplayGainOff, player.ReplayGainTrack, player.ReplayGainAlbum:
			s.ReplayGain = saved.ReplayGain
		default:
			if saved.LegacyNormalize != nil && !*saved.LegacyNormalize {
				s.ReplayGain = player.ReplayGainOff
			}
		}
	}
	if isLegacyCustomThemeID(s.Theme) {
		s.UseCustomBackdrop = true
	}
	s.Theme = string(normalizeThemeID(s.Theme))
	if s.ThemeFrost != nil {
		clamped := clampThemeFrost(*s.ThemeFrost)
		s.ThemeFrost = &clamped
	}
	if s.CacheMB <= 0 {
		s.CacheDisabled = true
		s.CacheMB = 2048
	}
	s.Crossfade = min(12, max(0, s.Crossfade))
	s.DesktopLyrics.normalize()
	return s
}

func (s settings) save() {
	if s.path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return
	}
	if b, err := json.MarshalIndent(s, "", "  "); err == nil {
		_ = os.WriteFile(s.path, b, 0o600)
	}
}

// albumData is what the app has of an album.
type albumData struct {
	album   *music.AlbumPage
	loading bool
	err     string
}

// artistData is what the app has of an artist.
type artistData struct {
	page    *music.ArtistPage
	loading bool
	err     string
	// tab is what the page lists: 0 for songs, 1 for albums.
	tab int
}

// playlistData is what the app has of a playlist.
type playlistData struct {
	playlist *music.Playlist
	loading  bool
	err      string
}

// browseData is a page the source makes up itself.
type browseData struct {
	browse    *music.Browse
	loading   bool
	err       string
	reloadGen int
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	revision *core.Signal[int]
	busy     *core.Signal[bool]
	res      music.SearchResult
	loading  bool
	loaded   bool
	more     bool
	err      string
}

// app is the state the window shows. Everything in it is read and
// changed on the engine goroutine; goroutines reach it through post.
type app struct {
	disk             *offline.Store
	diskUI           storedUI
	playHistory       playHistory
	playHistoryRev    *core.Signal[int]
	recentCoverRev    *core.Signal[int]
	recentTrackCovers map[[2]string]string
	recentAlbumCovers map[[2]string]string
	recentCoverTried  map[[2]string]bool
	recentCoverSem    chan struct{}
	lastTrackTapKey   [2]string
	lastTrackTapTime  time.Time
	songQueries      map[songListKey]*core.Signal[string]
	diskRev          *core.Signal[int]
	navigationRev    *core.Signal[int]
	diskErr          string
	offlineUnmetered atomic.Bool
	cx               *core.Scope
	dir              string
	dataDir          string
	location         *time.Location
	set              settings

	sources             sourceRegistry
	protectedImages     map[string]*core.Signal[*core.ImageSource]
	protectedImageOrder []string
	active              music.Source
	plugins             []*plugin.Plugin
	installer           pluginInstaller
	settingText         map[string]*string
	settingEdits        map[string]*settingEdit
	settingPending      map[string]*settingWrite
	settingSaves        map[*plugin.Plugin]<-chan struct{}
	settingDraftRev     *core.Signal[int]
	pluginCheckTimer    *time.Timer
	account             *music.Account
	accounts            map[string]*sourceAccount
	signingIn           bool
	signSource          music.Source
	signGeneration      int
	signPrompt          music.SignInPrompt
	extra               map[route]*extraData
	radioStarting       string
	radioRequest        int

	local           *local.Source
	localContentRev int64
	saf             *androidSAFStore
	pickingSAF bool
	pl         *player.Player
	sequence   *sequenceOutput
	mv         *core.Signal[*mvPlayback]
	mvRev      *core.Signal[int]
	mvLookups  map[string]*mvLookup
	importing  bool

	// Signals: rev changes when any data the pages show does; route is
	// the page shown; tick moves as what plays does, for the clock.
	rev          *core.Signal[int]
	themeRev     *core.Signal[int]
	playRev      *core.Signal[int]
	modeRev      *core.Signal[int]
	speedRev     *core.Signal[int]
	sleepRev     *core.Signal[int]
	sleepOpen    *core.Signal[bool]
	sleepError   *core.Signal[string]
	sleepMinutes string
	route        *core.Signal[route]
	tick         *core.Signal[int]
	query        *core.Signal[string]
	searchOpen   *core.Signal[bool]
	suggestRev   *core.Signal[int]
	suggestions  suggestState
	np           *core.Signal[bool]
	npPane       *core.Signal[int]
	commentRev   *core.Signal[int]
	npComments   npCommentState
	quiet        quietState
	stageTick    *core.Signal[int]
	toast        *core.Signal[string]

	playbackAdjustment *core.Signal[string]

	// artRev moves as a cover's colors are found, for the daily card.
	artRev       *core.Signal[int]
	dailyHover   *core.Signal[bool]
	dailyTick    *core.Signal[int]
	dailyPlay    *core.Signal[bool]
	dailySpin    spinState
	dailyTicking bool
	tints        map[string]core.Color
	tintDone     map[string]bool
	tintBusy     map[string]bool

	history  []route
	forward  []route
	scrolled route

	home          *music.Browse
	homeRev       *core.Signal[int]
	homeGen       int
	homeIdentity  string
	homeCache     homeDiskCache
	homeBusy      bool
	homeErr       string
	playlistsBusy   bool
	playlistsErr    string
	playlistsSignIn bool
	playlistsReason string
	likedBusy       bool
	sourceHomes   map[string]sourceHomeSnapshot
	mine          []music.Playlist
	liked         []music.Track
	likedSet      map[string]bool
	trackLikes    map[string]map[string]bool

	likedNewestFirst bool

	searchRef *core.Ref

	playlists      map[string]*playlistData
	playlistsUI    playlistsUI
	playlistCovers *playlistCoverStore
	customTheme    *customThemeStore
	albums         map[string]*albumData
	artists        map[string]*artistData
	browses        map[string]*browseData
	searches       map[route]*searchData

	// Layout state.
	volumeOpen        bool
	ticking           bool
	lastSaved         time.Time
	lastSearch        route
	reloadGen         int
	mutedFrom         float64
	nowPlaying        bool
	npTint            core.Color
	wall              wallState
	queueAt           int
	scroll            map[string]core.Points
	phoneTab          int
	phoneTabs         [phoneTabCount]phoneTabState
	phoneSheet        *core.Signal[string]
	phoneLyrics       *core.Signal[bool]
	phoneQueueOffset  core.Point
	phoneQueueVisited bool
	phoneMessage      string
	phoneTrack        music.Track
	phonePlaylist     string
	phoneTrackIndex   int

	// Dialogs.
	naming           bool
	namingNew        bool
	namingText       string
	namingQueue      []music.Track
	namingID         string
	deleting         bool
	deletingID       string
	deletingName     string
	settingsInMain   bool
	settingsRef      *core.Ref
	settingsPage     string
	settingsQuery    string
	settingsQueryRev *core.Signal[int]
	// cacheUsed is what the song cache takes, in bytes: -1 until measured.
	cacheUsed    int64
	stageTicking bool

	tray            trayIcon
	openMain        func()
	lyricWindow     desktoplyrics.Window
	lyricTimer      func() bool
	openLyricWindow func() (desktoplyrics.Window, error)
}

// newApp makes the app and starts reading the library.
func newApp(cx *core.Scope) *app {
	dir := appDataDir(cx.DataDir())
	a := &app{
		cx:               cx,
		dir:              dir,
		dataDir:          dir,
		set:              loadSettings(dir),
		rev:              core.NewSignal(cx, 0),
		homeRev:          core.NewSignal(cx, 0),
		playHistoryRev:    core.NewSignal(cx, 0),
		recentCoverRev:    core.NewSignal(cx, 0),
		recentTrackCovers: map[[2]string]string{},
		recentAlbumCovers: map[[2]string]string{},
		recentCoverTried:  map[[2]string]bool{},
		recentCoverSem:    make(chan struct{}, 2),
		themeRev:         core.NewSignal(cx, 0),
		playRev:          core.NewSignal(cx, 0),
		mv:               core.NewSignal[*mvPlayback](cx, nil),
		mvRev:            core.NewSignal(cx, 0),
		mvLookups:        map[string]*mvLookup{},
		modeRev:          core.NewSignal(cx, 0),
		speedRev:         core.NewSignal(cx, 0),
		sleepRev:         core.NewSignal(cx, 0),
		sleepOpen:        core.NewSignal(cx, false),
		sleepError:       core.NewSignal(cx, ""),
		route:            core.NewSignal(cx, route{page: pageHome}),
		tick:             core.NewSignal(cx, 0),
		query:            core.NewSignal(cx, ""),
		searchOpen:       core.NewSignal(cx, false),
		suggestRev:       core.NewSignal(cx, 0),
		np:               core.NewSignal(cx, false),
		npPane:           core.NewSignal(cx, 0),
		commentRev:       core.NewSignal(cx, 0),
		stageTick:        core.NewSignal(cx, 0),
		toast:            core.NewSignal(cx, ""),
		phoneSheet:       core.NewSignal(cx, ""),
		phoneLyrics:      core.NewSignal(cx, false),
		phoneTabs:        phoneRootTabs(""),
		artRev:           core.NewSignal(cx, 0),
		dailyHover:       core.NewSignal(cx, false),
		dailyTick:        core.NewSignal(cx, 0),
		dailyPlay:        core.NewSignal(cx, false),
		tints:            map[string]core.Color{},
		tintDone:         map[string]bool{},
		tintBusy:         map[string]bool{},
		searchRef:        new(core.Ref),
		settingsRef:      new(core.Ref),
		settingsQueryRev: core.NewSignal(cx, 0),
		settingDraftRev:  core.NewSignal(cx, 0),
		cacheUsed:        -1,
		likedSet:         map[string]bool{},
		playlists:        map[string]*playlistData{},
		playlistCovers:   loadPlaylistCovers(dir),
		customTheme:      loadCustomTheme(dir),
		albums:           map[string]*albumData{},
		artists:          map[string]*artistData{},
		browses:          map[string]*browseData{},
		searches:         map[route]*searchData{},
		queueAt:          -1,
		scroll:           map[string]core.Points{},
	}
	a.diskUI.sort = a.set.StoredSort
	a.playbackAdjustment = core.NewSignal(cx, "")
	a.diskRev = core.NewSignal(cx, 0)
	a.navigationRev = core.NewSignal(cx, 0)
	a.applyLanguage()
	a.location = deviceLocation("")
	a.local = local.New(dir)
	a.saf = newAndroidSAFStore(cx, a.post)
	if a.saf != nil {
		a.local.SetTreeStore(a.saf)
	}
	a.local.OnChange(func() {
		a.post(func() {
			a.playHistoryRev.Update(func(n int) int { return n + 1 })
			rev := a.local.ContentRevision()
			if rev == a.localContentRev {
				if a.source() == a.local && a.home != nil {
					hasRecent := false
					for _, sec := range a.home.Sections {
						if sec.MorePage == "recent" {
							hasRecent = true
							break
						}
					}
					if !hasRecent {
						a.reloadHome()
					}
				}
				return
			}
			a.localContentRev = rev
			if a.source() == a.local {
				a.reload()
			} else {
				a.bump()
			}
		})
	})
	a.initSources()
	a.schedulePluginUpdateChecks()
	a.pl = player.New(func(fn func()) { a.post(fn) })
	cx.Cleanup(a.close)
	a.pl.Native = newPlaybackOutput(cx)
	if cx.Env().OS() != core.OSAndroid {
		a.pl.Prefetch = true
	}
	a.sequence, _ = a.pl.Native.(*sequenceOutput)
	a.applyEqualizer(a.currentEqualizerPreset().gains)
	a.pl.Source = a.sourceByID
	a.pl.CompleteLocal = a.completeLocalTrack
	a.pl.Failed = func(id string, err error) {
		a.say(err.Error())
		if src := a.sourceByID(id); src != nil {
			a.settingsPage = "plugins"
			a.openSettings()
		}
	}
	a.pl.Quality = func() string { return a.set.Quality }
	a.pl.ReplayGain = func() player.ReplayGainMode { return a.set.ReplayGain }
	a.pl.Crossfade = func() time.Duration { return time.Duration(a.set.Crossfade) * time.Second }
	if dir != "" {
		if disk, err := offline.Open(dir, int64(a.set.CacheMB)<<20, !a.set.CacheDisabled); err == nil {
			a.disk = disk
			a.pl.Library = disk
			disk.SetSource(a.sourceByID)
			disk.OnChange(func() {
				a.post(func() {
					if !a.cx.Disposed() {
						a.pl.RefreshStored()
						a.diskRev.Update(func(n int) int { return n + 1 })
					}
				})
			})
		} else {
			a.diskErr = err.Error()
		}
	}
	a.loadPlayHistory()
	a.pl.PlaybackStarted = a.recordPlay
	a.pl.Changed = func() {
		if r := a.mv.GetUntracked(); r != nil && r.started && a.pl.Playing() {
			a.closeMV(false)
		}
		a.heartbeat()
		a.playRev.Update(func(n int) int { return n + 1 })
	}
	a.setupOfflineNetwork()
	a.pl.SleepTimerChanged = func() {
		a.sleepRev.Update(func(n int) int { return n + 1 })
		a.heartbeat()
	}
	a.pl.SleepTimerExpired = func() {
		a.cancelRadioStart()
		a.closeMV(false)
		a.saveSession()
		a.say(i18n.T("Sleep timer ended. Playback paused."))
	}
	a.pl.SetVolume(a.set.Volume)
	a.setupSystemMedia()
	cx.Effect(func() {
		if cx.Env().Lifecycle() == core.LifecycleBackground {
			a.closeMV(true)
			a.saveSession()
		}
	})
	a.restoreSession()
	// Normalize old independent shuffle/repeat settings to a single mode.
	a.pl.SetPlaybackMode(a.pl.PlaybackMode())
	a.local.Rescan()
	a.reload()
	a.heartbeat()
	a.setup(cx)
	a.initDesktopLyrics()
	cx.OnQuit(func(context.Context) {
		a.saveSession()
		a.close()
	})
	return a
}

func (a *app) close() {
	a.closeMV(false)
	if a.pl != nil {
		a.pl.Close()
	}
	if a.local != nil {
		a.local.Close()
	}
	if a.disk != nil {
		a.disk.Close()
	}
	if a.pluginCheckTimer != nil {
		a.pluginCheckTimer.Stop()
		a.pluginCheckTimer = nil
	}
	a.dismissSuggestions()
	a.closePlugins()
}

func (a *app) quit() {
	a.saveSession()
	a.cx.Quit()
}

// post runs fn on the engine goroutine.
func (a *app) post(fn func()) {
	a.cx.Post(fn)
}

// bump says that what the pages show changed.
func (a *app) bump() { a.rev.Update(func(n int) int { return n + 1 }) }

// heartbeat keeps the clock moving while something plays.
func (a *app) heartbeat() {
	a.tick.Update(func(n int) int { return n + 1 })
	if time.Since(a.lastSaved) > 30*time.Second {
		a.lastSaved = time.Now()
		a.saveSession()
	}
	if a.ticking {
		return
	}
	a.ticking = true
	var beat func()
	beat = func() {
		if a.cx.Disposed() {
			return
		}
		if a.pl != nil && (a.pl.Playing() || a.pl.Loading() || a.pl.SleepRemaining() > 0) {
			a.tick.Update(func(n int) int { return n + 1 })
			a.cx.AfterFunc(200*time.Millisecond, beat)
			return
		}
		a.ticking = false
		a.tick.Update(func(n int) int { return n + 1 })
	}
	// A transport button is rebuilt when playRev changes. Its event scope
	// must not own this timer, or disposing that button freezes the clock
	// with ticking still true. Keep the heartbeat on the app's scope.
	a.cx.Run(func() { a.cx.AfterFunc(200*time.Millisecond, beat) })
}

// applyLanguage speaks the chosen language, or the system's.
func (a *app) applyLanguage() {
	code := a.set.Language
	if code == i18n.System || code == "" {
		code = i18n.Resolve(i18n.System, []string{a.cx.Env().Locale()})
	}
	i18n.SetLanguage(code)
	if a.navigationRev != nil {
		a.navigationRev.Update(func(n int) int { return n + 1 })
		a.homeChanged()
	}
}

// reload refreshes Home and the sidebar's collections independently.
func (a *app) reload() {
	a.playlistsBusy, a.likedBusy = true, true
	a.playlistsErr, a.playlistsReason = "", ""
	a.playlistsSignIn = false
	a.reloadGen++
	gen, src := a.reloadGen, a.source()
	a.reloadHome()
	pending := 2
	// Each source request can await network independently on the JS event loop.
	// Publish partial answers immediately; retain old answers on transient errors.
	publish := func(update func()) {
		a.post(func() {
			if gen != a.reloadGen || src != a.source() {
				return
			}
			update()
			pending--
			if pending == 0 {
				a.playlists = map[string]*playlistData{}
				a.albums = map[string]*albumData{}
				a.artists = map[string]*artistData{}
				prevBrowses := a.browses
				a.browses = map[string]*browseData{}
				if d := prevBrowses["recent"]; d != nil && d.reloadGen == gen {
					a.browses["recent"] = d
				}
				if a.phoneLayout(a.cx) {
					for _, page := range phoneHomeExpandablePages(a.home) {
						if d := prevBrowses[page]; d != nil && d.reloadGen == gen {
							a.browses[page] = d
						}
					}
				}
				a.searches = map[route]*searchData{}
				a.extra = map[route]*extraData{}
				a.reloadPage(a.route.GetUntracked())
			}
			a.bump()
		})
	}
	go func() {
		lists, err := src.Playlists()
		publish(func() {
			a.playlistsBusy = false
			a.playlistsErr = sourceLoadError(err)
			a.playlistsSignIn = errors.Is(err, music.ErrSignIn)
			a.playlistsReason = ""
			if a.playlistsSignIn {
				a.playlistsReason = music.Reason(err)
				a.setAccount(src, nil)
			}
			if err == nil {
				a.mine = lists
			}
		})
	}()
	go func() {
		tracks, newestFirst, err := loadLikedCollection(src)
		publish(func() {
			a.likedBusy = false
			if err != nil {
				if message := sourceLoadError(err); message != "" {
					a.say(message)
				}
				return
			}
			a.liked, a.likedNewestFirst = tracks, newestFirst
			a.likedSet = map[string]bool{}
			if a.trackLikes == nil {
				a.trackLikes = map[string]map[string]bool{}
			}
			a.trackLikes[src.Info().ID] = a.likedSet
			for _, tr := range a.liked {
				a.likedSet[tr.ID] = true
			}
		})
	}()
}

// reloadPage loads what the page of r shows, unless it has.
func (a *app) reloadPage(r route) {
	switch r.page {
	case pageHome:
		// Read by reload; keep mobile expanded sections populated after cache clear.
		if a.phoneLayout(a.cx) {
			a.prefetchPhoneHomeBrowses()
		}
	case pageRecent:
		if a.hasAccountPlayHistory() {
			a.loadBrowse("recent", false)
		}
	case pageLiked:
		// Read by reload.
	case pagePlaylists:
		// Read by reload.
	case pagePlaylist:
		a.loadPlaylist(r.id, false)
	case pageAlbum:
		a.loadAlbum(r.id)
	case pageArtist:
		a.loadArtist(r.id)
	case pageBrowse:
		a.loadBrowse(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageShows, pageShow, pageStations, pageComments, pageSavedAlbums:
		a.loadExtra(r, false)
	case pageSection:
		// Read from the page the section is on.
	}
}

func (a *app) loadPlaylist(id string, again bool) {
	d := a.playlists[id]
	if d == nil {
		d = &playlistData{}
		a.playlists[id] = d
	}
	if d.loading || d.playlist != nil && !again {
		return
	}
	d.loading, d.err = true, ""
	src := a.source()
	go func() {
		pl, err := src.Playlist(id)
		if err == nil && pl == nil {
			err = errNoAnswer
		}
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = err.Error()
				a.bump()
				return
			}
			d.playlist = pl
			a.bump()
		})
	}()
}

func (a *app) loadAlbum(id string) {
	d := a.albums[id]
	if d == nil {
		d = &albumData{}
		a.albums[id] = d
	}
	if d.loading || d.album != nil {
		return
	}
	d.loading, d.err = true, ""
	src := a.source()
	go func() {
		al, err := src.Album(id)
		if err == nil && al == nil {
			err = errNoAnswer
		}
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = err.Error()
				a.bump()
				return
			}
			d.album = al
			a.bump()
		})
	}()
}

func (a *app) loadArtist(id string) {
	d := a.artists[id]
	if d == nil {
		d = &artistData{}
		a.artists[id] = d
	}
	if d.loading || d.page != nil {
		return
	}
	d.loading, d.err = true, ""
	src := a.source()
	go func() {
		p, err := src.Artist(id)
		if err == nil && p == nil {
			err = errNoAnswer
		}
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = err.Error()
				a.bump()
				return
			}
			d.page = p
			a.bump()
		})
	}()
}

func (a *app) loadBrowse(id string, again bool) {
	d := a.browses[id]
	if d == nil {
		d = &browseData{}
		a.browses[id] = d
	}
	if d.loading || d.browse != nil && !again {
		return
	}
	d.loading, d.err = true, ""
	d.reloadGen = a.reloadGen
	src := a.source()
	go func() {
		b, err := src.Browse(id)
		if err == nil && b == nil {
			err = errNoAnswer
		}
		a.post(func() {
			if src != a.source() || a.browses[id] != d {
				return
			}
			d.loading = false
			if err != nil {
				d.err = err.Error()
				a.bump()
				if a.phoneHomeUsesBrowse(id) {
					a.homeChanged()
				}
				return
			}
			d.browse = b
			a.bump()
			if a.phoneHomeUsesBrowse(id) {
				a.homeChanged()
			}
		})
	}()
}

func (a *app) loadSearch(r route, again bool) {
	if strings.TrimSpace(r.query) == "" {
		return
	}
	d := a.searches[r]
	if d == nil {
		d = &searchData{}
		a.searches[r] = d
	}
	if d.loading || d.loaded && !again {
		return
	}
	d.loading, d.err = true, ""
	a.searchChanged(d)
	src := a.source()
	go func() {
		res, err := src.Search(r.query, r.kind, 0)
		if err == nil && res == nil {
			err = errNoAnswer
		}
		a.post(func() {
			if a.source() != src || a.searches[r] != d {
				return
			}
			d.loading = false
			if err != nil {
				d.err = err.Error()
				a.searchChanged(d)
				return
			}
			d.res = *res
			d.loaded = true
			d.more = res.More && searchResultCount(*res, r.kind) > 0
			a.searchChanged(d)
		})
	}()
}

func (a *app) loadMoreSearch(r route) {
	d := a.searches[r]
	if d == nil || !d.loaded || d.loading || !d.more {
		return
	}
	d.loading, d.err = true, ""
	offset := searchResultCount(d.res, r.kind)
	a.searchChanged(d)
	src := a.source()
	go func() {
		res, err := src.Search(r.query, r.kind, offset)
		if err == nil && res == nil {
			err = errNoAnswer
		}
		a.post(func() {
			if a.source() != src || a.searches[r] != d {
				return
			}
			d.loading = false
			if err != nil {
				d.err = err.Error()
			} else {
				d.res.Tracks = append(d.res.Tracks, res.Tracks...)
				d.res.Albums = append(d.res.Albums, res.Albums...)
				d.res.Artists = append(d.res.Artists, res.Artists...)
				d.res.Playlists = append(d.res.Playlists, res.Playlists...)
				d.res.Shows = append(d.res.Shows, res.Shows...)
				d.res.More, d.more = res.More, res.More && searchResultCount(*res, r.kind) > 0
			}
			a.searchChanged(d)
		})
	}()
}

func (a *app) searchChanged(d *searchData) {
	if d.busy != nil {
		d.busy.Set(d.loading)
	}
	if d.revision != nil {
		if !d.loading || !d.loaded {
			d.revision.Update(func(n int) int { return n + 1 })
		}
	} else {
		a.bump()
	}
}

// open shows r, remembering the page before.
func (a *app) open(r route) {
	if r.page != pageStored && r.page != pageRecent && r.src == "" && a.source() != a.local {
		r.src = a.source().Info().ID
	}
	if r == a.route.GetUntracked() {
		a.closeNowPlaying()
		return
	}
	a.history = append(a.history, a.route.GetUntracked())
	a.forward = nil
	a.show(r)
}

func (a *app) show(r route) {
	target := r.src
	if target == "" {
		target = local.ID
	}
	if r.page != pageStored && r.page != pageRecent && target != a.source().Info().ID {
		a.activateSource(target)
	}
	a.closeNowPlaying()
	a.phoneSheet.Set("")
	a.searchOpen.Set(false)
	if r.page == pageSearch {
		if r.query != "" || a.phoneLayout(a.cx) {
			a.query.Set(r.query)
		}
		if r.query != "" {
			a.lastSearch = r
		}
	}
	a.route.Set(r)
	a.reloadPage(r)
	a.bump()
}

func (a *app) back() {
	if a.settingsInMain {
		return
	}
	if a.nowPlaying {
		a.closeNowPlaying()
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route.GetUntracked())
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.show(r)
}

func (a *app) goForward() {
	if a.settingsInMain || len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route.GetUntracked())
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.show(r)
}

func (a *app) closeNowPlaying() {
	if a.nowPlaying {
		a.nowPlaying = false
		a.wall.track = ""
		a.np.Set(false)
		a.phoneLyrics.Set(false)
	}
}

func (a *app) openNowPlaying() {
	a.nowPlaying = true
	// Keep the queue where it was as it opens.
	a.queueAt = -1
	a.np.Set(true)
}

// playTracks replaces the queue and plays the one at i.
func (a *app) playTracks(tracks []music.Track, i int) {
	a.cancelRadioStart()
	if len(tracks) == 0 {
		return
	}
	a.pl.PlayTrack(tracks, i)
	a.heartbeat()
}

func (a *app) toggle() {
	if a.mvCommand(nowplaying.Toggle, 0) {
		return
	}
	a.pl.TogglePlay()
	a.heartbeat()
}

func (a *app) setPlaybackMode(mode player.PlaybackMode) {
	a.pl.SetPlaybackMode(mode)
	a.playbackModeChanged()
}

func (a *app) cyclePlaybackMode() {
	a.pl.CyclePlaybackMode()
	a.playbackModeChanged()
}

func (a *app) playbackModeChanged() {
	a.modeRev.Update(func(n int) int { return n + 1 })
	a.menu(a.cx)
	a.saveSession()
}

// mute turns the sound off, and back to where it was.
func (a *app) mute() {
	if a.set.Volume > 0 {
		a.mutedFrom = a.set.Volume
		a.set.Volume = 0
	} else {
		a.set.Volume = a.mutedFrom
		if a.set.Volume == 0 {
			a.set.Volume = 0.8
		}
	}
	a.pl.SetVolume(a.set.Volume)
	a.set.save()
	a.tick.Update(func(n int) int { return n + 1 })
}

// toggleLike likes or unlikes the track, and says so.
func (a *app) toggleLike(id string) {
	a.toggleTrackLike(music.Track{ID: id, Source: a.source().Info().ID})
}

// likeCurrent likes or unlikes the track currently playing.
func (a *app) likeCurrent() {
	if tr := a.pl.Current(); tr != nil {
		a.toggleTrackLike(*tr)
	}
}

func (a *app) isTrackLiked(tr music.Track) bool {
	if tr.Source == "" || tr.Source == a.source().Info().ID {
		return a.likedSet[tr.ID]
	}
	return a.trackLikes[tr.Source][tr.ID]
}
func (a *app) canLikeTrack(tr music.Track) bool {
	src := a.sourceByID(tr.Source)
	if tr.Source == "" {
		src = a.source()
	}
	return src != nil && (src.Can("like") || tr.ShowID != "" && src.Can("likeEpisode"))
}

func (a *app) toggleTrackLike(tr music.Track) {
	src := a.sourceByID(tr.Source)
	if tr.Source == "" {
		src = a.source()
	}
	if src == nil {
		return
	}
	if !(src.Can("like") || tr.ShowID != "" && src.Can("likeEpisode")) {
		return
	}
	on := !a.isTrackLiked(tr)
	go func() {
		var err error
		if tr.ShowID != "" && src.Can("likeEpisode") {
			err = src.LikeEpisode(tr.ID, on)
		} else {
			err = src.Like(tr.ID, on)
		}
		a.post(func() {
			if err != nil {
				a.say(err.Error())
				return
			}
			id := src.Info().ID
			if a.trackLikes == nil {
				a.trackLikes = map[string]map[string]bool{}
			}
			likes := a.trackLikes[id]
			if a.source() == src {
				likes = a.likedSet
			}
			if likes == nil {
				likes = map[string]bool{}
			}
			likes[tr.ID] = on
			a.trackLikes[id] = likes
			a.playRev.Update(func(n int) int { return n + 1 })
			if a.source() == src {
				a.reload()
			}
			if on {
				a.say(i18n.T("Added to Liked Songs"))
			} else {
				a.say(i18n.T("Removed from Liked Songs"))
			}
			a.bump()
		})
	}()
}

func (a *app) say(msg string) {
	a.toast.Set(msg)
	a.cx.AfterFunc(2600*time.Millisecond, func() {
		if a.toast.GetUntracked() == msg {
			a.toast.Set("")
		}
	})
}

// newPlaylist opens the dialog that names one.
func (a *app) newPlaylist() {
	a.namingQueue = nil
	a.naming, a.namingNew, a.namingText, a.namingID = true, true, "", ""
	a.bump()
}

func (a *app) renamePlaylist(id, name string) {
	a.namingQueue = nil
	a.naming, a.namingNew, a.namingText, a.namingID = true, false, name, id
	a.bump()
}

func (a *app) saveName() {
	name := strings.TrimSpace(a.namingText)
	if name == "" {
		return
	}
	src := a.source()
	isNew, id := a.namingNew, a.namingID
	tracks := a.namingQueue
	a.naming, a.namingQueue = false, nil
	a.bump()
	if len(tracks) > 0 {
		go func() {
			_, err := a.local.SaveQueue(name, tracks)
			a.post(func() {
				if err != nil {
					a.say(err.Error())
					return
				}
				a.say(i18n.T("Queue saved to local playlists"))
			})
		}()
		return
	}
	var made *music.Playlist
	a.sourceAction(src, func() error {
		if isNew {
			var err error
			made, err = src.CreatePlaylist(name)
			return err
		}
		return src.RenamePlaylist(id, name)
	}, func() {
		if made != nil {
			a.open(route{page: pagePlaylist, id: made.ID})
		}
	})
}

func (a *app) confirmDelete(id, name string) {
	a.deleting, a.deletingID, a.deletingName = true, id, name
	a.bump()
}

func (a *app) deletePlaylist() {
	id := a.deletingID
	src := a.source()
	sourceID := src.Info().ID
	a.deleting = false
	a.bump()
	a.sourceAction(src, func() error { return src.DeletePlaylist(id) }, func() {
		if a.playlistCovers != nil {
			_ = a.playlistCovers.Clear(sourceID, id)
		}
		if r := a.route.GetUntracked(); r.page == pagePlaylist && r.id == id {
			a.back()
		}
	})
}
func (a *app) addToPlaylist(id string, ids []string) {
	src := a.source()
	a.sourceAction(src, func() error { return src.AddToPlaylist(id, ids) }, func() { a.say(i18n.T("Added to the playlist")) })
}
func (a *app) removeFromPlaylist(id string, ids []string) {
	src := a.source()
	a.sourceAction(src, func() error { return src.RemoveFromPlaylist(id, ids) }, nil)
}
func (a *app) movePlaylistTrack(id string, from, to int) {
	src := a.source()
	a.sourceAction(src, func() error { return src.MovePlaylistTrack(id, from, to) }, nil)
}
func (a *app) playlistForTrack(tr music.Track) {
	src := a.source()
	a.sourceAction(src, func() error {
		pl, err := src.CreatePlaylist(tr.Name)
		if err != nil {
			return err
		}
		if pl == nil {
			return errNoAnswer
		}
		return src.AddToPlaylist(pl.ID, []string{tr.ID})
	}, nil)
}

// pickFolders asks for folders with the system's picker and adds them.
func (a *app) pickFolders() {
	// Picker callbacks and the import context must outlive a page redraw.
	a.post(a.pickFoldersStable)
}

func (a *app) pickFoldersStable() {
	if a.importing || a.pickingSAF {
		a.say(i18n.T("Importing music…"))
		return
	}
	persist := a.saf != nil
	a.pickingSAF = persist
	a.cx.PickDirectories(core.PickDirectoriesOptions{Multiple: !persist, Persist: persist}, func(dirs []core.Directory, err error) {
		a.pickingSAF = false
		if err != nil {
			a.say(err.Error())
			return
		}
		if len(dirs) == 0 {
			return
		}
		var paths []string
		var documents []core.Directory
		for _, d := range dirs {
			if persist && local.IsTreeURI(d.Token) {
				a.local.AddTreeFolder(d.Token, d.Name)
				a.reload()
				if !a.settingsInMain && a.source() == a.local {
					a.open(route{page: pageBrowse, id: "songs"})
				}
				a.say(i18n.T("Scanning folder…"))
				a.bump()
				continue
			}
			if d.Path != "" {
				paths = append(paths, d.Path)
			} else {
				documents = append(documents, d)
			}
		}
		if len(paths) > 0 {
			a.local.AddFolders(paths...)
			a.reload()
			a.bump()
		}
		if len(documents) > 0 {
			a.importFolders(documents)
		}
	})
}

// removeFolder forgets a folder and what was found in it.
func (a *app) removeFolder(path string) {
	a.local.RemoveFolder(path)
	a.reload()
}

func (a *app) search(q string) {
	a.dismissSuggestions()
	q = strings.TrimSpace(q)
	if q == "" {
		a.query.Set("")
		a.searchOpen.Set(false)
		return
	}
	a.query.Set(q)
	a.searchOpen.Set(false)
	kind := music.SearchTracks
	if r := a.route.GetUntracked(); r.page == pageSearch && r.query == q {
		kind = r.kind
	}
	r := route{page: pageSearch, query: q, kind: kind}
	if current := a.route.GetUntracked(); current.page == pageSearch && a.phoneLayout(a.cx) {
		r.src = current.src
	}
	a.lastSearch = r
	a.rememberSearch(q)
	if r == a.route.GetUntracked() {
		a.loadSearch(r, true)
		a.bump()
	} else {
		a.showSearchRoute(r)
	}
}

// On phones, queries and categories belong to the same search destination.
func (a *app) showSearchRoute(r route) {
	if a.phoneLayout(a.cx) && a.route.GetUntracked().page == pageSearch {
		r.src = a.route.GetUntracked().src
		if r != a.route.GetUntracked() {
			a.forward = nil
			a.show(r)
		}
		return
	}
	a.open(r)
}

const searchHistoryLimit = 20

func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, s := range a.set.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.set.SearchHistory = history
	a.set.save()
}

func (a *app) closeSearch() {
	a.dismissSuggestions()
	a.query.Set("")
	a.searchOpen.Set(false)
	if a.route.GetUntracked().page == pageSearch {
		a.open(route{page: pageHome})
	}
}

// sessionPath is where playback was left.
func (a *app) sessionPath() string {
	if a.dir == "" {
		return ""
	}
	return filepath.Join(a.dir, "session.json")
}

func (a *app) saveSession() {
	s, ok := a.pl.Session()
	if !ok {
		return
	}
	b, err := json.Marshal(s)
	if err != nil {
		return
	}
	path := a.sessionPath()
	if path == "" {
		return
	}
	if os.WriteFile(path+".part", b, 0o600) == nil {
		_ = os.Rename(path+".part", path)
	}
}

func (a *app) saveQueueEdit() {
	if len(a.pl.Queue()) > 0 {
		a.saveSession()
		return
	}
	if path := a.sessionPath(); path != "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			a.say(err.Error())
		}
	}
}

func (a *app) restoreSession() {
	path := a.sessionPath()
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var s player.Session
	if json.Unmarshal(b, &s) == nil {
		if a.disk != nil {
			a.disk.AttachLegacy(s.Queue)
		}
		a.pl.Restore(s)
		if src, _, _ := radioParts(s.Radio); src != "" && a.sourceByID(src) != nil && a.pl.Current() != nil {
			a.pl.AttachRadio(s.Radio, a.radioFeed(s.Radio))
		}
	}
}

// openSettings presents settings over the current main window.
func (a *app) openSettings() {
	a.post(func() {
		a.phoneSheet.Set("")
		a.settingsInMain = true
		a.measureCache()
		a.showMain()
		if a.cx.Env().OS() == core.OSMacOS {
			a.applyAppIcon()
		}
		a.bump()
	})
}

// view is the window.
func (a *app) view(cx *core.Scope) core.Node {
	a.setupWindow(cx)
	var content core.Node = core.Dynamic(func(cx *core.Scope) core.Node {
		// Bind page shortcuts to the page so they rest under a modal.
		a.shortcuts(cx)
		p := a.palette(cx)
		if a.phoneLayout(cx) {
			return a.phoneView(cx, p)
		}
		titlebar := desktop.TitleBar(cx)
		top := titlebar.Top
		if top <= 0 {
			top = 40
		}
		root := core.View{TestID: "app-root", Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Direction: core.Row,
			Background: p.bg, Color: p.text, FontSize: 13}}
		var navigation core.Node = core.Dynamic(func(cx *core.Scope) core.Node { return a.sidebar(cx, top) })
		if cx.Env().OS() == core.OSAndroid {
			root.Style.PaddingEnv = core.EnvAll(core.EnvSafeArea)
		}
		root.Children = []core.Node{
			a.themeBackdropLayer(p),
			navigation,
			core.View{TestID: "app-content", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), MinHeight: core.Pt(0),
				Direction: core.Column, Background: p.contentSurfaceBg(), ZIndex: 1}, Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), MinHeight: core.Pt(0), Direction: core.Column}, Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node {
						a.rev.Get()
						a.route.Get()
						return a.pageTop(cx, p, top)
					}),
					a.pageBody(p),
				}},
				a.playerBar(cx, p),
			}},
			core.Show{When: a.np.Get, Then: func(cx *core.Scope) core.Node { return a.nowPlayingView(cx, p) }},
			a.nameDialog(cx, p),
			a.deleteDialog(cx, p),
			a.storedDeleteDialog(cx, p),
			a.sleepDialog(cx, p),
			a.playbackAdjustmentDialog(p),
			core.Show{When: func() bool { return a.toast.Get() != "" }, Then: a.toastView},
		}
		if cx.Env().OS() == core.OSAndroid {
			root.Children = append(root.Children, a.fullscreenSettings())
		}
		return root
	})
	content = core.Group{content, core.Show{
		When: func() bool {
			a.rev.Get()
			return a.settingsInMain && cx.Env().OS() != core.OSAndroid && !a.phoneLayout(cx)
		},
		Then: a.settingsDialog,
		Else: func(*core.Scope) core.Node { return a.pluginDialogs() },
	}, a.mvView()}
	return content
}

// setup sets the theme and the appearance once.
func (a *app) setup(cx *core.Scope) {
	if cx.Env().OS() == core.OSAndroid {
		cx.Effect(func() {
			a.rev.Get()
			if a.themeRev != nil {
				a.themeRev.Get()
			}
			playingPage := a.np.Get()
			foreground := core.StatusBarDark
			if cx.Dark() || playingPage && !a.settingsInMain {
				foreground = core.StatusBarLight
			}
			cx.SetStatusBar(core.StatusBarSetting{Foreground: foreground})
		})
		cx.OnBackPress(func() bool {
			switch {
			case a.closeMV(true):
			case a.signingIn:
				a.cancelSignIn()
			case a.installer.open:
				a.cancelPluginDialog()
			case a.playbackAdjustment.GetUntracked() != "":
				a.playbackAdjustment.Set("")
			case a.sleepOpen.GetUntracked():
				a.sleepOpen.Set(false)
			case a.naming:
				a.naming = false
				a.bump()
			case a.deleting:
				a.deleting = false
				a.bump()
			case a.phoneSheet.GetUntracked() != "":
				a.phoneSheet.Set("")
			case a.settingsInMain:
				a.backSettings()
			case a.nowPlaying:
				a.closeNowPlaying()
			case len(a.history) > 0:
				a.back()
			default:
				return false
			}
			return true
		})
	}
	a.applyTheme(cx)
	switch a.set.Appearance {
	case "light":
		cx.SetAppearance(core.AppearanceLight)
	case "dark":
		cx.SetAppearance(core.AppearanceDark)
	}
	a.menu(cx)
}

// Keep the traffic lights and sidebar source selector on the same centerline.
const macTitleBarCenterOffset core.Points = 5

// setupWindow configures the main window's custom title bar.
func (a *app) setupWindow(cx *core.Scope) {
	desktop.SetTitleBar(cx, desktop.TitleBarHidden, 40)
	desktop.SetWindowControls(cx, core.WindowControls{
		TrafficLights: core.Point{X: 20},
		Offset:        core.Point{Y: macTitleBarCenterOffset},
	})
}

// shortcuts binds the keys of Music.
func (a *app) shortcuts(cx *core.Scope) {
	cx.OnKeyWith("space", core.KeyOptions{When: core.KeyNotEditing}, a.toggle)
	cx.OnKey("mod+f", func() { a.searchFieldFocus(cx) })
	cx.OnKey("mod+q", a.quit)
	cx.OnKey("mod+[", a.back)
	cx.OnKey("mod+]", a.goForward)
	cx.OnKey("mod+n", a.newPlaylist)
	cx.OnKey("mod+d", a.likeCurrent)
	cx.OnKey("mod+,", a.openSettings)
	if a.supportsDesktopLyrics() {
		cx.OnKey("mod+shift+l", a.toggleDesktopLyrics)
	}
	cx.OnKey("mod+left", func() {
		if !a.mvCommand(nowplaying.Previous, 0) {
			a.pl.Prev()
		}
	})
	cx.OnKey("mod+right", func() {
		if !a.mvCommand(nowplaying.Next, 0) {
			a.pl.Next()
		}
	})
	// Let menus and other overlays consume Escape before closing a page.
	cx.OnBackPress(func() bool {
		if a.closeMV(true) {
			return true
		}
		if a.phoneSheet.GetUntracked() != "" {
			a.phoneSheet.Set("")
			return true
		}
		if a.settingsInMain {
			a.backSettings()
			return true
		}
		if a.nowPlaying {
			a.closeNowPlaying()
			return true
		}
		return false
	})
	for i := range 5 {
		idx := i
		cx.OnKey(fmt.Sprintf("mod+%d", i+1), func() {
			if !a.nowPlaying {
				return
			}
			tabs := a.npTabs(a.pl.Current())
			if idx < len(tabs) {
				a.npPane.Set(tabs[idx].index)
			}
		})
	}
}

func (a *app) closeSettings() {
	a.settingsInMain = false
	if a.phoneLayout(a.cx) {
		a.settingsPage = ""
	}
	a.bump()
}

func (a *app) backSettings() {
	if a.phoneLayout(a.cx) && a.settingsPage != "" {
		a.settingsPage = ""
		a.bump()
		return
	}
	a.closeSettings()
}

// searchFieldFocus focuses search in the current view.
func (a *app) searchFieldFocus(cx *core.Scope) {
	if a.settingsInMain {
		a.settingsRef.Focus()
		return
	}
	if a.phoneLayout(cx) {
		a.openPhoneSearch()
		a.post(func() {
			if a.route.GetUntracked().page == pageSearch {
				a.searchRef.Focus()
			}
		})
		return
	}
	if a.route.GetUntracked().page != pageSearch {
		a.open(route{page: pageSearch})
	}
	a.searchRef.Focus()
	a.searchOpen.Set(true)
}

// pageTop is the strip along the top of a page: it moves the window, and
// holds the back button once there is a page behind.
func (a *app) pageTop(cx *core.Scope, p palette, height core.Points) core.Node {
	var crumbs []core.Node
	if len(a.history) > 0 || len(a.forward) > 0 {
		back := a.roundButton(cx, p, 16, p.muted, i18n.T("Back"), lucideChevronLeft, func() {
			if len(a.history) > 0 {
				a.back()
			}
		})
		crumbs = append(crumbs, back)
		if len(a.forward) > 0 {
			crumbs = append(crumbs, a.roundButton(cx, p, 16, p.muted, i18n.T("Forward"), lucideChevronRight, a.goForward))
		}
	}
	return core.View{Style: core.Style{Height: core.Pt(height), Direction: core.Row, AlignItems: core.AlignCenter,
		Padding: core.Symmetric(0, 20), Gap: 4, FlexShrink: core.NoShrink}, Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Children: crumbs}
}

// toastView is the message shown for a moment at the foot.
func (a *app) toastView(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{Position: core.Absolute, Left: core.Pct(50), Bottom: core.Pt(playerBarHeight + 20),
		Transform: core.Transform{TranslateXPercent: -50}}, Children: []core.Node{
		core.Text{ContentFunc: a.toast.Get, Style: core.Style{Background: core.RGBA(0x1c1c1e, 0.92), Color: core.RGB(0xffffff),
			Padding: core.Symmetric(8, 14), CornerRadius: 10, FontSize: 12.5, FontWeight: core.FontWeightMedium}},
	}}
}
