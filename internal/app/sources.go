package app

import (
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"sync"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/local"
	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/plugin"
	"github.com/nsgo-dev/nsgo/core"
)

// The player asks for sources off the UI goroutine as well as on it.
type sourceRegistry struct {
	sync.RWMutex
	items map[string]music.Source
}

func (a *app) sourceByID(id string) music.Source {
	if id == "" || id == local.ID {
		return a.local
	}
	a.sources.RLock()
	defer a.sources.RUnlock()
	return a.sources.items[id]
}
func (a *app) source() music.Source {
	if a.active != nil {
		return a.active
	}
	return a.local
}
func (a *app) sourceName() string {
	if a.source() == a.local {
		return i18n.T("Local Files")
	}
	return a.source().Info().Name
}
func (a *app) can(name string) bool  { return a.source() != nil && a.source().Can(name) }
func (a *app) pluginDir() string     { return filepath.Join(a.dir, "plugins") }
func (a *app) pluginDataDir() string { return filepath.Join(a.dir, "plugin-data") }

func (a *app) initSources() {
	a.sources.items = map[string]music.Source{}
	a.extra = map[route]*extraData{}
	music.ImageHeaders = a.imageHeaders
	plugin.SetAppVersion(core.App().Version)
	// Advertising an unavailable method prevents plugins from using QR sign-in.
	plugin.SetWebSignIn(nil)
	plugin.SetOpenURL(func(u string) error { a.post(func() { a.cx.OpenURL(u, nil) }); return nil })
	a.plugins = plugin.Discover(a.pluginDir(), a.pluginDataDir())
	for _, p := range a.plugins {
		a.registerPlugin(p)
	}
	a.active = a.local
	if a.pluginEnabled(a.set.Source) {
		if src := a.sourceByID(a.set.Source); src != nil {
			a.active = src
		}
	}
	if a.active != a.local {
		id := a.active.Info().ID
		a.route.Set(route{page: pageHome, src: id})
		for i := range a.phoneTabs {
			a.phoneTabs[i].route.src = id
		}
	}
	a.loadAccount(a.source())
}
func (a *app) registerPlugin(p *plugin.Plugin) {
	if p.Info().ID == local.ID {
		return
	}
	a.sources.Lock()
	a.sources.items[p.Info().ID] = p
	a.sources.Unlock()
	if a.disk != nil {
		a.disk.AllowSource(p.Info().ID)
		go a.disk.ResumeWaiting()
	}
	p.OnSignInPrompt(func(prompt music.SignInPrompt) {
		a.post(func() { a.signPrompt = prompt; a.bump() })
	})
}
func (a *app) closePlugins() {
	for _, p := range a.plugins {
		p.Close()
	}
	if a.installer.pending != nil {
		a.installer.pending.Discard()
		a.installer.pending = nil
	}
	for id, pending := range a.installer.pendingUpdates {
		if pending != nil {
			pending.Discard()
		}
		delete(a.installer.pendingUpdates, id)
	}
}

func (a *app) pluginEnabled(id string) bool {
	if id == "" || id == local.ID {
		return true
	}
	return !slices.Contains(a.set.DisabledPlugins, id)
}

func (a *app) enabledPlugins() []*plugin.Plugin {
	out := make([]*plugin.Plugin, 0, len(a.plugins))
	for _, p := range a.plugins {
		if a.pluginEnabled(p.Info().ID) {
			out = append(out, p)
		}
	}
	return out
}

func (a *app) setPluginEnabled(p *plugin.Plugin, on bool) {
	if p == nil {
		return
	}
	id := p.Info().ID
	if on {
		a.set.DisabledPlugins = slices.DeleteFunc(slices.Clone(a.set.DisabledPlugins), func(s string) bool { return s == id })
		a.set.save()
		a.registerPlugin(p)
		a.loadAccount(p)
		a.bump()
		return
	}
	if !slices.Contains(a.set.DisabledPlugins, id) {
		a.set.DisabledPlugins = append(a.set.DisabledPlugins, id)
	}
	a.set.save()
	if a.source().Info().ID == id {
		a.switchSource(local.ID)
	}
	go p.Close()
	a.bump()
}

func (a *app) activateSource(id string) {
	src := a.sourceByID(id)
	if src == nil || src == a.source() {
		return
	}
	if a.trackLikes == nil {
		a.trackLikes = map[string]map[string]bool{}
	}
	a.trackLikes[a.source().Info().ID] = a.likedSet
	a.cancelRadioStart()
	a.rememberSourceHome()
	a.active = src
	a.set.Source = id
	a.set.save()
	a.reloadGen++
	a.home, a.homeErr, a.homeIdentity, a.mine, a.liked = nil, "", "", nil, nil
	a.likedNewestFirst = false
	if cached, ok := a.sourceHomes[id]; ok {
		a.home, a.homeIdentity, a.mine, a.liked = cached.home, cached.identity, cached.mine, cached.liked
		a.likedNewestFirst = cached.likedNewestFirst
	}
	a.account = a.accountState(src).account
	a.likedSet = map[string]bool{}
	for _, track := range a.liked {
		a.likedSet[track.ID] = true
	}
	a.playlists = map[string]*playlistData{}
	a.playlistsUI.reset()
	a.albums = map[string]*albumData{}
	a.artists = map[string]*artistData{}
	a.browses = map[string]*browseData{}
	a.searches = map[route]*searchData{}
	a.extra = map[route]*extraData{}
	a.lastSearch = route{}
	a.dismissSuggestions()
	a.query.Set("")
	a.searchOpen.Set(false)
	a.scroll = map[string]core.Points{}
	a.songQueries = nil
	a.reload()
	a.loadAccount(src)
}
func (a *app) switchSource(id string) {
	if a.sourceByID(id) == nil || a.sourceByID(id) == a.source() {
		return
	}
	a.activateSource(id)
	a.history, a.forward = nil, nil
	a.phoneTabs = phoneRootTabs(id)
	a.phoneTab = phoneTabDiscover
	a.show(route{page: pageHome, src: id})
}

// Run source mutations away from input dispatch: a network call can take time.
func (a *app) sourceAction(src music.Source, run func() error, done func()) {
	go func() {
		err := run()
		a.post(func() {
			if err != nil {
				a.say(err.Error())
				return
			}
			if a.source() == src {
				if done != nil {
					done()
				}
				a.reload()
			}
			a.bump()
		})
	}()
}

func (a *app) signInSource(src music.Source) {
	if a.signingIn {
		return
	}
	a.signingIn = true
	a.invalidateAccount(src)
	a.signSource = src
	a.signGeneration++
	generation := a.signGeneration
	a.signPrompt = music.SignInPrompt{Text: i18n.T("You'll finish signing in with the plugin, on a page it opens.")}
	a.bump()
	go func() {
		account, err := src.SignIn()
		a.post(func() {
			if generation != a.signGeneration {
				return
			}
			a.signingIn = false
			if err != nil {
				a.say(err.Error())
			} else if a.sourceByID(src.Info().ID) == src {
				a.setAccount(src, account)
				a.forgetSourceHome(src.Info().ID)
				if a.source() != src {
					a.switchSource(src.Info().ID)
				} else {
					a.reload()
				}
			}
			a.bump()
		})
	}()
}

// Plugins cannot silently fall back to the local library on an error.
func (a *app) sourceEmpty(p palette) core.Node {
	return a.pageScroll(p, a.sourceEmptyContent(p)...)
}

func (a *app) sourceEmptyContent(p palette) []core.Node {
	msg := a.homeErr
	if msg == "" {
		msg = i18n.T("Nothing here")
	}
	return []core.Node{
		a.titleBlock(p, a.sourceName(), msg),
		a.settingsAction(p, i18n.T("Refresh"), "source-refresh", false, a.reloadHome),
		a.settingsAction(p, i18n.T("Settings"), "source-settings", false, func() { a.settingsPage = "plugins"; a.openSettings() }),
	}
}

func (a *app) imageHeaders(u *url.URL) map[string]string {
	a.sources.RLock()
	defer a.sources.RUnlock()
	for _, src := range a.sources.items {
		if p, ok := src.(*plugin.Plugin); ok {
			if h := p.HeadersFor(u, plugin.KindImage); len(h) > 0 {
				return h
			}
		}
	}
	return nil
}

var errNoAnswer = errors.New("the source gave no answer")

func (a *app) openTrackPage(tr music.Track, page pageKind, id string) {
	src := tr.Source
	if src == "" {
		src = a.source().Info().ID
	}
	a.open(route{page: page, id: id, src: src})
}

func (a *app) cancelSignIn() {
	src := a.signSource
	a.signingIn = false
	a.signGeneration++
	a.signSource = nil
	if p, ok := src.(*plugin.Plugin); ok {
		go p.Close()
	}
	a.bump()
}

// Snapshot providers before the background search; plugins may be installed or
// removed while a local song keeps playing.
func (a *app) completeLocalTrack(t music.Track) (music.Track, *music.Lyrics) {
	a.sources.RLock()
	var ids []string
	for id := range a.sources.items {
		if a.pluginEnabled(id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	providers := make([]music.Source, 0, len(ids))
	for _, id := range ids {
		providers = append(providers, a.sources.items[id])
	}
	a.sources.RUnlock()
	return a.local.Complete(t, providers)
}
