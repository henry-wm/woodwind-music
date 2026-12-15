// Package local is the built-in source of music files on disk: the folders the
// listener chose, scanned for .mp3, .flac, .ogg, .wav, .m4a and .aac. What it
// lists is held in memory and swapped whole as a scan goes on, so asking never
// waits for one. What it keeps is in its data directory: library.json is the
// listener's own (folders, likes, playlists, what was played), index.json only
// saves reading the tags of files again, and covers/ holds the pictures found
// inside files.
package local

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/lyrics"
	"github.com/HengWh/woodwind-music/internal/music"
)

// ID is the source's ID, on every track it answers.
const ID = "local"

const (
	pageSize = 200
	// keepRecent is how many plays are kept, showRecent how many Recent answers:
	// more are kept for those that went away with their folder to make room.
	keepRecent = 200
	showRecent = 100
	// homeRows is the most Home shows of what has a page of its own.
	homeRows = 12
)

// can is what Can says yes to, by the name of the plugin function.
var can = map[string]bool{
	"search": true, "playlists": true, "playlist": true, "album": true, "artist": true,
	"liked": true, "recent": true, "isLiked": true, "like": true,
	"createPlaylist": true, "renamePlaylist": true, "deletePlaylist": true,
	"addToPlaylist": true, "removeFromPlaylist": true, "movePlaylistTrack": true,
	"lyrics": true, "stream": true, "home": true, "browse": true,
}

// Source is a music.Source of the files in the listener's folders. It's safe
// to use from any goroutine.
type Source struct {
	dir string

	// cat is what's listed now: never changed, only replaced. Reading it takes
	// no lock.
	cat atomic.Pointer[catalog]

	// mu is only held for moments: nothing under it touches the disk.
	mu         sync.RWMutex
	lib        library
	trees      TreeStore
	folderErrs map[string]error
	onChange   func()
	scanning   bool
	scanGen    int64 // the scan under way; an older one publishes nothing
	cancelScan func()
	scanDone   chan struct{} // closes when the latest scan has stopped
	saves      int64         // counts changes to lib, for writing the latest

	// catalogMu serializes scan publication and companion-only catalog refreshes.
	catalogMu sync.Mutex

	assetsMu   sync.Mutex
	assets     map[string]companion
	assetBusy  map[string]chan struct{}
	assetRetry map[string]time.Time

	// saveMu keeps writes of library.json in order, without holding up mu.
	saveMu sync.Mutex
	saved  int64 // which change library.json holds

	// closed and ioMu serialize local disk work against Close so no file
	// writes or open handles outlive shutdown. ioMu is a leaf lock.
	closed     atomic.Bool
	contentRev atomic.Int64
	ioMu       sync.RWMutex
}

// Close stops any scan under way and waits for in-flight disk work to finish.
// Later calls do not touch the library directory or open track files.
func (s *Source) Close() {
	s.mu.Lock()
	s.closed.Store(true)
	s.onChange = nil
	cancel, done := s.cancelScan, s.scanDone
	s.cancelScan, s.scanDone = nil, nil
	s.scanning = false
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	s.ioMu.Lock()
	s.ioMu.Unlock()
}

func (s *Source) beginIO() bool {
	s.ioMu.RLock()
	if s.closed.Load() {
		s.ioMu.RUnlock()
		return false
	}
	return true
}

func (s *Source) endIO() { s.ioMu.RUnlock() }

// New returns the source keeping its data in dataDir, listing what the last
// scan found. It doesn't scan: see Rescan.
func New(dataDir string) *Source {
	s := &Source{dir: dataDir}
	if b, err := os.ReadFile(s.libraryPath()); err == nil {
		if err := json.Unmarshal(b, &s.lib); err != nil {
			log.Printf("local: reading library: %v", err)
		}
	}
	s.loadCompanions()
	s.cat.Store(s.buildCatalog(s.loadIndex(s.lib.Folders)))
	return s
}

// OnChange sets what's called, on any goroutine, after what the source lists
// changed: a scan's batch and its end, folders, playlists, likes and plays.
// Set it once, before the first Rescan.
func (s *Source) OnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

// ContentRevision increments when local folders, catalog entries, likes,
// playlists, or companions change, but not when Played records play history.
func (s *Source) ContentRevision() int64 { return s.contentRev.Load() }

func (s *Source) notifyContent() {
	s.contentRev.Add(1)
	s.notify()
}

func (s *Source) notify() {
	if s.closed.Load() {
		return
	}
	s.mu.RLock()
	fn := s.onChange
	s.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// SetTreeStore installs the backend that reads persisted document trees (such
// as Android SAF folders). Set it before the first Rescan.
func (s *Source) SetTreeStore(store TreeStore) {
	s.mu.Lock()
	s.trees = store
	s.mu.Unlock()
}

func (s *Source) treeStore() TreeStore {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.trees
}

// Folders returns the folders scanned.
func (s *Source) Folders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.lib.Folders)
}

// FolderLabel returns the human-readable name for a configured folder.
func (s *Source) FolderLabel(folder string) string {
	key := cleanPath(folder)
	s.mu.RLock()
	name := s.lib.FolderNames[key]
	if name == "" {
		name = s.lib.FolderNames[folder]
	}
	s.mu.RUnlock()
	if name != "" {
		return name
	}
	if IsTreeURI(key) {
		return prettyTreeLabel(key)
	}
	return folder
}

// FolderError returns the last scan error recorded for folder, if any.
func (s *Source) FolderError(folder string) error {
	key := cleanPath(folder)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.folderErrs[key]; err != nil {
		return err
	}
	return s.folderErrs[folder]
}

// AddFolders keeps the folders and starts a scan.
func (s *Source) AddFolders(paths ...string) {
	s.changeFolders(func(folders []string) []string {
		for _, p := range paths {
			if p == "" {
				continue
			}
			if abs := cleanPath(p); !slices.Contains(folders, abs) {
				folders = append(folders, abs)
			}
		}
		return folders
	})
}

// AddTreeFolder registers a persisted document tree URI with an optional
// display name and starts a scan.
func (s *Source) AddTreeFolder(uri, name string) {
	uri = strings.TrimSpace(uri)
	if !IsTreeURI(uri) {
		return
	}
	name = strings.TrimSpace(name)
	err := s.change(func() error {
		if !slices.Contains(s.lib.Folders, uri) {
			s.lib.Folders = append(s.lib.Folders, uri)
		}
		if name != "" {
			if s.lib.FolderNames == nil {
				s.lib.FolderNames = map[string]string{}
			}
			s.lib.FolderNames[uri] = name
		}
		delete(s.folderErrs, uri)
		return nil
	}, false)
	if err != nil {
		log.Printf("local: saving library: %v", err)
	}
	s.Rescan()
	s.notifyContent()
}

// RemoveFolder lets a folder go and starts a scan, which takes its tracks away.
func (s *Source) RemoveFolder(path string) {
	abs := cleanPath(path)
	var releaseURI string
	err := s.change(func() error {
		s.lib.Folders = slices.DeleteFunc(s.lib.Folders, func(f string) bool { return f == abs })
		delete(s.lib.FolderNames, abs)
		delete(s.folderErrs, abs)
		if IsTreeURI(abs) {
			releaseURI = abs
		}
		return nil
	}, false)
	if err != nil {
		log.Printf("local: saving library: %v", err)
	}
	if releaseURI != "" {
		if trees := s.treeStore(); trees != nil {
			trees.Release(releaseURI)
		}
	}
	s.Rescan()
	s.notifyContent()
}

func (s *Source) changeFolders(fn func([]string) []string) {
	err := s.change(func() error {
		s.lib.Folders = fn(s.lib.Folders)
		return nil
	}, false)
	if err != nil {
		if !errors.Is(err, os.ErrClosed) {
			log.Printf("local: saving library: %v", err)
		}
		if errors.Is(err, os.ErrClosed) {
			return
		}
	}
	s.Rescan()
	s.notifyContent()
}

func cleanPath(path string) string {
	if IsTreeURI(path) {
		return strings.TrimSpace(path)
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// Scanning reports whether a scan is under way.
func (s *Source) Scanning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scanning
}

// TrackCount is how many tracks are listed now.
func (s *Source) TrackCount() int { return len(s.cat.Load().items) }

func (s *Source) Info() music.Info {
	return music.Info{
		ID:       ID,
		Name:     i18n.T("Local Files"),
		Playback: music.PlaybackStream,
		Navigation: []music.NavItem{
			{Builtin: "home"},
			{Title: i18n.T("Songs"), Page: "songs", Icon: "note"},
			{Title: i18n.T("Albums"), Page: "albums", Icon: "album"},
			{Title: i18n.T("Artists"), Page: "artists", Icon: "artist"},
			{Builtin: "liked"},
		},
	}
}

func (s *Source) Can(what string) bool { return can[what] }

func (s *Source) Setting(key string) string          { return "" }
func (s *Source) SetSetting(key, value string) error { return nil }

func (s *Source) SignIn() (*music.Account, error)  { return nil, music.ErrUnsupported }
func (s *Source) SignOut() error                   { return music.ErrUnsupported }
func (s *Source) Account() (*music.Account, error) { return nil, nil }

// tokens are what a query's words must each match, in lower case.
func tokens(query string) []string { return strings.Fields(strings.ToLower(query)) }

func matches(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// pageOf cuts a page out of all, and says whether more follows it.
func pageOf[T any](all []T, offset int) ([]T, bool) {
	offset = min(max(offset, 0), len(all))
	end := min(offset+pageSize, len(all))
	return all[offset:end], end < len(all)
}

func (s *Source) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	words := tokens(query)
	cat := s.cat.Load()
	res := &music.SearchResult{}
	switch kind {
	case music.SearchTracks:
		songQuery := music.NewSongQuery(query)
		var found []*item
		for _, it := range cat.items {
			if songQuery.Matches(it.search) {
				found = append(found, it)
			}
		}
		page, more := pageOf(found, offset)
		res.Tracks, res.More = publicTracks(page), more
	case music.SearchAlbums:
		var found []*album
		for _, al := range cat.albums {
			if matches(strings.ToLower(al.Name), words) {
				found = append(found, al)
			}
		}
		page, more := pageOf(found, offset)
		res.Albums, res.More = publicAlbums(page), more
	case music.SearchArtists:
		var found []music.Artist
		for _, a := range cat.artists {
			if matches(strings.ToLower(a.Name), words) {
				found = append(found, a.Artist)
			}
		}
		res.Artists, res.More = pageOf(found, offset)
	case music.SearchPlaylists:
		var found []music.Playlist
		lists, _ := s.Playlists()
		for _, p := range lists {
			if matches(strings.ToLower(p.Name), words) {
				found = append(found, p)
			}
		}
		res.Playlists, res.More = pageOf(found, offset)
	}
	return res, nil
}

func (s *Source) Suggest(query string) ([]string, error) { return nil, music.ErrUnsupported }

// publicPlaylist is a playlist summary of its currently listed entries.
func publicPlaylist(p *playlist, cat *catalog) music.Playlist {
	out := music.Playlist{ID: p.ID, Name: p.Name, Mine: true, DefaultRecentlyAdded: p.DefaultRecentlyAdded}
	for _, id := range p.Tracks {
		cover, ok := p.trackCover(id, cat)
		if ok {
			out.TrackCount++
			if out.ImageURL == "" {
				out.ImageURL = cover
			}
		}
	}
	return out
}

func (p *playlist) trackCover(id string, cat *catalog) (string, bool) {
	if tr, ok := p.QueueTracks[id]; ok {
		if tr.Source != ID || tr.StoredID != "" {
			return tr.Album.ImageURL, true
		}
		id = tr.ID
	}
	if it := cat.byID[id]; it != nil {
		return it.imageURL, true
	}
	return "", false
}

func (p *playlist) track(id string, cat *catalog) (music.Track, bool) {
	tr, queued := p.QueueTracks[id]
	if !queued || tr.Source == ID && tr.StoredID == "" {
		localID := id
		if queued {
			localID = tr.ID
		}
		it := cat.byID[localID]
		if it == nil {
			return music.Track{}, false
		}
		tr = it.public()
	}
	if queued {
		tr.PlaylistEntryID = id
	}
	tr.AddedAt = p.AddedAt[id]
	return tr, true
}

func (s *Source) Playlists() ([]music.Playlist, error) {
	cat := s.cat.Load()
	s.mu.RLock()
	defer s.mu.RUnlock()
	lists := make([]music.Playlist, len(s.lib.Playlists))
	for i := range s.lib.Playlists {
		lists[i] = publicPlaylist(&s.lib.Playlists[i], cat)
	}
	return lists, nil
}

func (s *Source) Playlist(id string) (*music.Playlist, error) {
	cat := s.cat.Load()
	s.mu.RLock()
	defer s.mu.RUnlock()
	p := s.lib.playlist(id)
	if p == nil {
		return nil, noPlaylist(id)
	}
	out := publicPlaylist(p, cat)
	out.Tracks = make([]music.Track, 0, out.TrackCount)
	for _, id := range p.Tracks {
		if tr, ok := p.track(id, cat); ok {
			out.Tracks = append(out.Tracks, tr)
		}
	}
	return &out, nil
}

func (s *Source) Album(id string) (*music.AlbumPage, error) {
	al, ok := s.cat.Load().albumByID[id]
	if !ok {
		return nil, fmt.Errorf("no album %q", id)
	}
	return &music.AlbumPage{Album: al.public(), Tracks: publicTracks(al.items)}, nil
}

func (s *Source) Artist(id string) (*music.ArtistPage, error) {
	a, ok := s.cat.Load().artistByID[id]
	if !ok {
		return nil, fmt.Errorf("no artist %q", id)
	}
	return &music.ArtistPage{Artist: a.Artist, Tracks: publicTracks(a.items), Albums: publicAlbums(a.albums)}, nil
}

func (s *Source) Liked(offset int) (*music.Page, error) {
	s.mu.RLock()
	likes := slices.Clone(s.lib.Likes)
	s.mu.RUnlock()
	tracks, more := pageOf(s.cat.Load().resolve(likes), offset)
	return &music.Page{Tracks: tracks, More: more, NewestFirst: true}, nil
}

func (s *Source) IsLiked(ids []string) (map[string]bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	likes := make(map[string]bool, len(s.lib.Likes))
	for _, id := range s.lib.Likes {
		likes[id] = true
	}
	res := make(map[string]bool, len(ids))
	for _, id := range ids {
		res[id] = likes[id]
	}
	return res, nil
}

func (s *Source) Like(id string, on bool) error {
	return s.change(func() error {
		at := slices.Index(s.lib.Likes, id)
		switch {
		case on && at < 0:
			s.lib.Likes = slices.Insert(s.lib.Likes, 0, id)
		case !on && at >= 0:
			s.lib.Likes = slices.Delete(s.lib.Likes, at, at+1)
		}
		return nil
	}, true)
}

// LikeEpisode: files on disk are no podcasts.
func (s *Source) LikeEpisode(string, bool) error { return music.ErrUnsupported }

// RecentIDs returns the legacy history in play order, including missing files.
func (s *Source) RecentIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.lib.Recent)
}

func (s *Source) Track(id string) (music.Track, bool) {
	it, ok := s.cat.Load().byID[id]
	if !ok {
		return music.Track{}, false
	}
	return it.public(), true
}

// Recent answers the tracks played last, those no longer on disk left out.
func (s *Source) Recent() ([]music.Track, error) {
	tracks := s.cat.Load().resolve(s.RecentIDs())
	return tracks[:min(len(tracks), showRecent)], nil
}

// Played puts the track first in Recent.
func (s *Source) Played(track music.Track) {
	if track.ID == "" {
		return
	}
	err := s.change(func() error {
		recent := slices.DeleteFunc(s.lib.Recent, func(id string) bool { return id == track.ID })
		recent = slices.Insert(recent, 0, track.ID)
		s.lib.Recent = recent[:min(len(recent), keepRecent)]
		return nil
	}, false)
	if err == nil {
		s.notify()
	} else if !errors.Is(err, os.ErrClosed) {
		log.Printf("local: saving library: %v", err)
	}
}

func (s *Source) Home() (*music.Browse, error) {
	cat := s.cat.Load()
	playlists, _ := s.Playlists()
	if len(cat.items) == 0 && len(playlists) == 0 {
		return &music.Browse{}, nil
	}
	recent, _ := s.Recent()
	recent = recent[:min(len(recent), homeRows)]

	var sections []music.Section
	if len(recent) > 0 {
		sections = append(sections, music.Section{Title: i18n.T("Recently Played"), Tracks: recent, MorePage: "recent"})
	}
	if len(cat.albums) > 0 {
		albums := cat.albums[:min(len(cat.albums), homeRows)]
		sections = append(sections, music.Section{Title: i18n.T("Albums"), Albums: publicAlbums(albums), MorePage: "albums"})
	}
	if len(playlists) > 0 {
		sections = append(sections, music.Section{Title: i18n.T("Playlists"), Playlists: playlists})
	}
	if len(recent) == 0 && len(cat.items) > 0 {
		added := slices.Clone(cat.items)
		slices.SortStableFunc(added, func(a, b *item) int { return cmp.Compare(b.Mod, a.Mod) })
		added = added[:min(len(added), homeRows)]
		sections = append(sections, music.Section{Title: i18n.T("Songs"), Tracks: publicTracks(added), MorePage: "songs"})
	}
	return &music.Browse{Sections: sections}, nil
}

func (s *Source) Browse(page string) (*music.Browse, error) {
	cat := s.cat.Load()
	switch page {
	case "recent":
		return &music.Browse{
			Title:    i18n.T("Recently Played"),
			Sections: []music.Section{{Tracks: cat.resolve(s.RecentIDs())}},
		}, nil
	case "songs":
		return &music.Browse{
			Title:    i18n.T("Songs"),
			Subtitle: i18n.Songs(len(cat.items)),
			Sections: []music.Section{{Tracks: publicTracks(cat.items)}},
		}, nil
	case "albums":
		return &music.Browse{
			Title:    i18n.T("Albums"),
			Sections: []music.Section{{Albums: publicAlbums(cat.albums)}},
		}, nil
	case "artists":
		artists := make([]music.Artist, len(cat.artists))
		for i, a := range cat.artists {
			artists[i] = a.Artist
		}
		return &music.Browse{
			Title:    i18n.T("Artists"),
			Sections: []music.Section{{Artists: artists}},
		}, nil
	}
	return nil, fmt.Errorf("no page %q", page)
}

func (s *Source) CreatePlaylist(name string) (*music.Playlist, error) {
	return s.createPlaylist(playlist{Name: name, DefaultRecentlyAdded: true})
}

// SaveQueue creates a playlist in playback order, including repeated entries
// and entries whose audio comes from plugins or the offline store.
func (s *Source) SaveQueue(name string, tracks []music.Track) (*music.Playlist, error) {
	p := playlist{Name: name, QueueTracks: make(map[string]music.Track, len(tracks)), AddedAt: make(map[string]int64, len(tracks))}
	addedAt := time.Now().UnixMilli()
	for i, tr := range tracks {
		ref := fmt.Sprintf("queue:%d", i)
		if tr.Source == "" && tr.StoredID == "" {
			tr.Source = ID
		}
		if tr.Source == ID && tr.StoredID == "" {
			tr = music.Track{ID: tr.ID, Source: ID}
		}
		tr.PlaylistEntryID = ""
		p.Tracks = append(p.Tracks, ref)
		p.QueueTracks[ref] = tr
		p.AddedAt[ref] = addedAt
	}
	return s.createPlaylist(p)
}

func (s *Source) createPlaylist(p playlist) (*music.Playlist, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	p.ID = hex.EncodeToString(b[:])
	err := s.change(func() error {
		s.lib.Playlists = append(s.lib.Playlists, p)
		return nil
	}, true)
	if err != nil {
		return nil, err
	}
	out := publicPlaylist(&p, s.cat.Load())
	return &out, nil
}

func (s *Source) RenamePlaylist(id, name string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		p.Name = name
		return nil
	})
}

func (s *Source) DeletePlaylist(id string) error {
	return s.change(func() error {
		at := slices.IndexFunc(s.lib.Playlists, func(p playlist) bool { return p.ID == id })
		if at < 0 {
			return noPlaylist(id)
		}
		s.lib.Playlists = slices.Delete(s.lib.Playlists, at, at+1)
		return nil
	}, true)
}

func (s *Source) AddToPlaylist(id string, trackIDs []string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		addedAt := time.Now().UnixMilli()
		for _, t := range trackIDs {
			if !slices.ContainsFunc(p.Tracks, func(id string) bool {
				tr := p.QueueTracks[id]
				return id == t || tr.Source == ID && tr.ID == t
			}) {
				if p.AddedAt == nil {
					p.AddedAt = make(map[string]int64)
				}
				p.AddedAt[t] = addedAt
				p.Tracks = append(p.Tracks, t)
			}
		}
		return nil
	})
}

func (s *Source) RemoveFromPlaylist(id string, trackIDs []string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		p.Tracks = slices.DeleteFunc(p.Tracks, func(t string) bool { return slices.Contains(trackIDs, t) })
		for _, t := range trackIDs {
			delete(p.AddedAt, t)
			delete(p.QueueTracks, t)
		}
		return nil
	})
}

// MovePlaylistTrack moves a track within the order stored, which may hold more
// than Playlist answers, while some are away.
// MovePlaylistTrack moves a track of those Playlist lists, which leaves out any
// not on disk now: they keep their places among the others.
func (s *Source) MovePlaylistTrack(id string, from, to int) error {
	cat := s.cat.Load()
	return s.changePlaylist(id, func(p *playlist) error {
		var listed []int
		for i, t := range p.Tracks {
			if _, ok := p.trackCover(t, cat); ok {
				listed = append(listed, i)
			}
		}
		n := len(listed)
		if from < 0 || from >= n || to < 0 || to >= n {
			return fmt.Errorf("no track at %d or %d of %d", from, to, n)
		}
		from, to = listed[from], listed[to]
		t := p.Tracks[from]
		p.Tracks = slices.Insert(slices.Delete(p.Tracks, from, from+1), to, t)
		return nil
	})
}

func (s *Source) SavePlaylist(id string, on bool) error { return music.ErrUnsupported }
func (s *Source) FollowArtist(id string, on bool) error { return music.ErrUnsupported }
func (s *Source) SaveAlbum(id string, on bool) error    { return music.ErrUnsupported }
func (s *Source) SavedAlbums(offset int) (*music.AlbumList, error) {
	return nil, music.ErrUnsupported
}

func (s *Source) Shows() ([]music.Show, error) { return nil, music.ErrUnsupported }
func (s *Source) Show(id string, offset int) (*music.ShowPage, error) {
	return nil, music.ErrUnsupported
}
func (s *Source) SubscribeShow(id string, on bool) error { return music.ErrUnsupported }

func (s *Source) Stations() ([]music.Station, error)           { return nil, music.ErrUnsupported }
func (s *Source) StationNext(id string) ([]music.Track, error) { return nil, music.ErrUnsupported }

func (s *Source) Comments(trackID string, offset int) (*music.CommentPage, error) {
	return nil, music.ErrUnsupported
}
func (s *Source) LikeComment(trackID, commentID string, on bool) error {
	return music.ErrUnsupported
}
func (s *Source) PostComment(trackID, text string) (*music.Comment, error) {
	return nil, music.ErrUnsupported
}

const (
	maxTreeLyricsBytes = 2 << 20  // 2 MiB safety cap for sidecar .lrc
	maxTreeCoverBytes  = 16 << 20 // 16 MiB safety cap for sidecar images
)

// Lyrics answers the .lrc beside the file, or else what's in its tags if it's
// timed: plain words can't follow the song.
func (s *Source) Lyrics(id string) (*music.Lyrics, error) {
	if s.closed.Load() {
		return &music.Lyrics{}, nil
	}
	it, ok := s.cat.Load().byID[id]
	if !ok {
		return nil, music.ErrUnavailable
	}
	if it.TreeURI != "" {
		if l, ok := s.treeLyrics(it); ok {
			return l, nil
		}
	} else if l, ok := s.fileLyrics(it); ok {
		return l, nil
	}
	if s.closed.Load() {
		return &music.Lyrics{}, nil
	}
	return s.companionLyrics(it), nil
}

func (s *Source) fileLyrics(it *item) (*music.Lyrics, bool) {
	if !s.beginIO() {
		return &music.Lyrics{}, true
	}
	defer s.endIO()
	base := strings.TrimSuffix(it.Path, filepath.Ext(it.Path))
	for _, ext := range []string{".lrc", ".LRC"} {
		if b, err := os.ReadFile(base + ext); err == nil {
			l := &music.Lyrics{LRC: strings.TrimPrefix(string(b), "\xef\xbb\xbf")}
			if len(lyrics.FromSource(l)) > 0 {
				return l, true
			}
		}
	}
	f, err := os.Open(it.Path)
	if err != nil {
		return &music.Lyrics{}, true
	}
	defer f.Close()
	var size int64
	if info, err := f.Stat(); err == nil {
		size = info.Size()
	}
	tags := readTags(f, it.Path, fileType(f, it.Path), size)
	if l := (&music.Lyrics{LRC: tags.lyrics}); len(lyrics.FromSource(l)) > 0 {
		return l, true
	}
	return nil, false
}

func (s *Source) treeLyrics(it *item) (*music.Lyrics, bool) {
	if !s.beginIO() {
		return &music.Lyrics{}, true
	}
	defer s.endIO()
	trees := s.treeStore()
	if trees != nil && it.LyricsID != "" {
		if b, err := trees.ReadFile(context.Background(), it.TreeURI, it.LyricsID, maxTreeLyricsBytes); err == nil {
			l := &music.Lyrics{LRC: strings.TrimPrefix(string(b), "\xef\xbb\xbf")}
			if len(lyrics.FromSource(l)) > 0 {
				return l, true
			}
		}
	}
	if trees != nil && it.DocID != "" {
		if f, err := trees.Open(context.Background(), it.TreeURI, it.DocID, it.Size); err == nil {
			tags := readTags(f, it.Path, fileType(f, it.Path), it.Size)
			_ = f.Close()
			if l := (&music.Lyrics{LRC: tags.lyrics}); len(lyrics.FromSource(l)) > 0 {
				return l, true
			}
		}
	}
	return nil, false
}

// Stream answers the file itself. The quality asked for doesn't come into it.
func (s *Source) Stream(id, quality string) (*music.Stream, error) {
	if !s.beginIO() {
		return nil, music.ErrUnavailable
	}
	defer s.endIO()
	it, ok := s.cat.Load().byID[id]
	if !ok {
		return nil, music.ErrUnavailable
	}
	if it.TreeURI != "" {
		return s.treeStream(it)
	}
	f, err := os.Open(it.Path)
	if err != nil {
		return nil, music.ErrUnavailable
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, music.ErrUnavailable
	}
	st := &music.Stream{
		URL:       music.FileURL(it.Path),
		Type:      fileType(f, it.Path),
		Quality:   "high",
		Size:      info.Size(),
		Gain:      it.Gain,
		Peak:      it.Peak,
		GainValid: it.GainValid,
		AlbumGain: it.AlbumGain,
		AlbumPeak: it.AlbumPeak,
	}
	switch st.Type {
	case "flac", "wav":
		st.Quality = "lossless"
	case "m4a":
		if t, ok := m4aTrack(f, info.Size()); ok && t.lossless {
			st.Quality = "lossless"
		}
	}
	return st, nil
}

func (s *Source) treeStream(it *item) (*music.Stream, error) {
	if it.DocURI == "" {
		return nil, music.ErrUnavailable
	}
	size := it.Size
	if trees := s.treeStore(); trees != nil && it.DocID != "" {
		sz, ok := trees.Stat(context.Background(), it.TreeURI, it.DocID)
		if !ok {
			return nil, music.ErrUnavailable
		}
		if sz > 0 {
			size = sz
		}
	}
	typ := it.FileType
	if typ == "" {
		typ = extFileType(it.Path)
	}
	q := "high"
	if it.Lossless || typ == "flac" || typ == "wav" {
		q = "lossless"
	}
	return &music.Stream{
		URL: it.DocURI,
		OpenAudio: func(ctx context.Context) (io.ReadSeekCloser, error) {
			trees := s.treeStore()
			if trees == nil {
				return nil, music.ErrUnavailable
			}
			return trees.Open(ctx, it.TreeURI, it.DocID, size)
		},
		Type:      typ,
		Quality:   q,
		Size:      size,
		Gain:      it.Gain,
		Peak:      it.Peak,
		GainValid: it.GainValid,
		AlbumGain: it.AlbumGain,
		AlbumPeak: it.AlbumPeak,
	}, nil
}

func (s *Source) RemotePlay(ids []string, start int, position int64) error {
	return music.ErrUnsupported
}
func (s *Source) RemotePause() error                       { return music.ErrUnsupported }
func (s *Source) RemoteResume() error                      { return music.ErrUnsupported }
func (s *Source) RemoteSeek(position int64) error          { return music.ErrUnsupported }
func (s *Source) RemoteVolume(percent int) error           { return music.ErrUnsupported }
func (s *Source) RemoteState() (*music.RemoteState, error) { return nil, music.ErrUnsupported }
func (s *Source) RemoteDevices() ([]music.Device, error)   { return nil, music.ErrUnsupported }
func (s *Source) RemoteUse(deviceID string) error          { return music.ErrUnsupported }

// library is what library.json keeps: the IDs of tracks that may be away for
// now, and back when their folder is.
type library struct {
	Folders     []string          `json:"folders,omitempty"`
	FolderNames map[string]string `json:"folderNames,omitempty"`
	Likes       []string          `json:"likes,omitempty"` // newest first
	Playlists   []playlist        `json:"playlists,omitempty"`
	Recent      []string          `json:"recent,omitempty"` // last played first
}

type playlist struct {
	ID                   string                 `json:"id"`
	Name                 string                 `json:"name"`
	QueueTracks          map[string]music.Track `json:"queueTracks,omitempty"`
	Tracks               []string               `json:"tracks,omitempty"`
	AddedAt              map[string]int64       `json:"addedAt,omitempty"`
	DefaultRecentlyAdded bool                   `json:"defaultRecentlyAdded,omitempty"`
}

func (l *library) playlist(id string) *playlist {
	for i := range l.Playlists {
		if l.Playlists[i].ID == id {
			return &l.Playlists[i]
		}
	}
	return nil
}

func noPlaylist(id string) error { return fmt.Errorf("no playlist %q", id) }

func (s *Source) libraryPath() string { return filepath.Join(s.dir, "library.json") }

func (s *Source) changePlaylist(id string, fn func(*playlist) error) error {
	return s.change(func() error {
		p := s.lib.playlist(id)
		if p == nil {
			return noPlaylist(id)
		}
		return fn(p)
	}, true)
}

// change makes a change to the library and writes it out, then says so if
// told to. The write happens outside mu: what only reads isn't held up by the
// disk. Of changes made at once, the last one's write holds them all.
func (s *Source) change(fn func() error, notify bool) error {
	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		return os.ErrClosed
	}
	if err := fn(); err != nil {
		s.mu.Unlock()
		return err
	}
	b, err := json.MarshalIndent(&s.lib, "", "  ")
	s.saves++
	seq := s.saves
	s.mu.Unlock()
	if err == nil {
		s.saveMu.Lock()
		if seq > s.saved {
			if !s.beginIO() {
				s.saveMu.Unlock()
				return os.ErrClosed
			}
			err = writeAtomic(s.libraryPath(), b)
			s.endIO()
			if err == nil {
				s.saved = seq
			}
		}
		s.saveMu.Unlock()
	}
	if notify && err == nil {
		s.notifyContent()
	}
	return err
}

// writeAtomic writes a file whole or not at all: to another name beside it,
// then over it.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone already, once renamed
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

var (
	_ music.Source   = (*Source)(nil)
	_ music.Recorder = (*Source)(nil)
)
