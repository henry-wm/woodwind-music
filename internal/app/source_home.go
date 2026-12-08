package app

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
	"github.com/HengWh/woodwind-music/internal/plugin"
)

type sourceHomeSnapshot struct {
	home             *music.Browse
	identity         string
	liked            []music.Track
	likedNewestFirst bool
	mine             []music.Playlist
}

func (a *app) rememberSourceHome() {
	if a.sourceHomes == nil {
		a.sourceHomes = map[string]sourceHomeSnapshot{}
	}
	a.sourceHomes[a.source().Info().ID] = sourceHomeSnapshot{
		home: a.home, identity: a.homeIdentity, mine: a.mine, liked: a.liked, likedNewestFirst: a.likedNewestFirst,
	}
}

func (a *app) forgetSourceHome(id string) {
	delete(a.sourceHomes, id)
	a.homeCache.forget(a.dir, id)
	if a.source().Info().ID == id {
		a.homeGen++
		a.home, a.homeIdentity = nil, ""
		a.homeChanged()
	}
}

func (a *app) homeChanged() {
	a.homeRev.Update(func(n int) int { return n + 1 })
}

func hasHome(home *music.Browse) bool {
	return home != nil && len(home.Sections) > 0
}

func (a *app) reloadHome() {
	for _, page := range phoneHomeExpandablePages(a.home) {
		if d := a.browses[page]; d != nil && d.err != "" && !d.loading {
			delete(a.browses, page)
		}
	}
	a.homeGen++
	gen, src := a.homeGen, a.source()
	id := src.Info().ID
	now := time.Now()
	p, _ := src.(*plugin.Plugin)
	identity := ""
	if p != nil {
		identity = p.HomeCacheIdentity()
	}
	changed := a.homeErr != "" || !a.homeBusy && !hasHome(a.home)
	if a.homeIdentity != identity {
		a.home, a.homeIdentity = nil, identity
		changed = true
	}
	if a.home == nil && identity != "" {
		if cached := readHomeCache(a.dir, id, identity, now); cached != nil {
			a.home, changed = p.WithHomeRecentSection(cached), true
		}
	}
	hadHome := hasHome(a.home)
	a.homeBusy, a.homeErr = true, ""
	if changed {
		a.homeChanged()
	}

	current := func() bool {
		return gen == a.homeGen && src == a.source() && (identity == "" || p.HomeCacheIdentity() == identity)
	}
	go func() {
		var home *music.Browse
		var err error
		if p != nil {
			home, err = p.HomeWithPreview(func(preview *music.Browse) {
				a.post(func() {
					if current() && !hasHome(a.home) && hasHome(preview) {
						a.home = preview
						a.homeChanged()
					}
				})
			})
		} else {
			home, err = src.Home()
		}
		a.post(func() {
			if !current() {
				return
			}
			a.homeBusy = false
			// Keep a complete cached page on transient failures. On a fresh
			// start, keep any sections that did arrive and offer a retry.
			previous, previousError := a.home, a.homeErr
			a.homeErr = sourceLoadError(err)
			switch {
			case err == nil && (hasHome(home) || !hasHome(previous) || identity == ""):
				a.home = home
			case !hadHome && hasHome(home):
				a.home = home
			}
			if previousError != a.homeErr || !hasHome(previous) || !reflect.DeepEqual(previous, a.home) {
				a.homeChanged()
			}
			if err == nil && identity != "" && hasHome(home) {
				a.homeCache.save(a.dir, id, homeCacheEntry{Identity: identity, Day: kugouHomeDay(now), Home: home})
			}
		})
	}()
}

const homeCacheMaxBytes = 1024 * 1024

type homeCacheEntry struct {
	Identity string
	Day      string
	Home     *music.Browse
}

func homeCachePath(dir, id string) string {
	return filepath.Join(dir, "home-cache", id+".json")
}

func kugouHomeDay(now time.Time) string {
	return now.In(time.FixedZone("UTC+8", 8*60*60)).Format(time.DateOnly)
}

func readHomeCache(dir, id, identity string, now time.Time) *music.Browse {
	f, err := os.Open(homeCachePath(dir, id))
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, homeCacheMaxBytes+1))
	if err != nil || len(data) > homeCacheMaxBytes {
		return nil
	}
	var entry homeCacheEntry
	if json.Unmarshal(data, &entry) != nil || entry.Identity != identity || !hasHome(entry.Home) {
		return nil
	}

	if entry.Day != kugouHomeDay(now) {
		entry.Home.Subtitle = ""
		sections := entry.Home.Sections[:0]
		for _, section := range entry.Home.Sections {
			if section.MorePage != "daily" {
				sections = append(sections, section)
			}
		}
		entry.Home.Sections = sections
	}
	if !hasHome(entry.Home) {
		return nil
	}
	return entry.Home
}

// Cache writes run off the UI goroutine. Older jobs cannot undo a later save
// or a sign-out that removes the snapshot.
type homeDiskCache struct {
	sequence atomic.Uint64
	mu       sync.Mutex
	latest   map[string]uint64
}

func (c *homeDiskCache) save(dir, id string, entry homeCacheEntry) {
	sequence := c.sequence.Add(1)
	go func() {
		data, err := json.Marshal(entry)
		if err != nil || len(data) > homeCacheMaxBytes {
			return
		}
		c.update(id, sequence, func() {
			path := homeCachePath(dir, id)
			if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
				_ = writeAtomicFile(path, data, 0o600)
			}
		})
	}()
}

func (c *homeDiskCache) forget(dir, id string) {
	c.update(id, c.sequence.Add(1), func() { _ = os.Remove(homeCachePath(dir, id)) })
}

func (c *homeDiskCache) update(id string, sequence uint64, action func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.latest == nil {
		c.latest = map[string]uint64{}
	}
	if sequence > c.latest[id] {
		c.latest[id] = sequence
		action()
	}
}

func sourceLoadError(err error) string {
	if err == nil || errors.Is(err, music.ErrUnsupported) {
		return ""
	}
	return err.Error()
}
