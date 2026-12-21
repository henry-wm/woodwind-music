package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/HengWh/woodwind-music/internal/music"
)

func TestAndroidSAFFolderPlaybackAndManagement(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		existing bool
	}{{"new grant", false}, {"existing grant", true}} {
		t.Run(scenario.name, func(t *testing.T) { testAndroidSAFLibrary(t, scenario.existing) })
	}
}

func testAndroidSAFLibrary(t *testing.T, existing bool) {
	dataDir := t.TempDir()
	t.Setenv("WOOD_WIND_MUSIC_DATA_DIR", dataDir)

	musicDir := t.TempDir()
	writeToneWAV(t, filepath.Join(musicDir, "Haruhikage.wav"))
	if err := os.WriteFile(filepath.Join(musicDir, "Haruhikage.lrc"), []byte("[00:00.50]Spring sunlight\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	treeURI := "content://com.android.externalstorage.documents/tree/primary%3AMusic%2FWoodwind"
	dir := core.Directory{
		Name: "Music/Woodwind", Token: treeURI,
		FS: testSAFFiles{FS: os.DirFS(musicDir), tree: treeURI, root: "primary:Music/Woodwind"},
	}
	if existing {
		// The old host persisted the raw tree URI in library.json.
		legacy, err := json.Marshal(map[string]any{
			"folders":     []string{treeURI},
			"folderNames": map[string]string{treeURI: dir.Name},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dataDir, "library.json"), legacy, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var revoked bool

	var a *app
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = newApp(cx)
		a.pl.Native = newAudioOutput(cx)
		return a.view(cx)
	}, nsgotest.Size(390, 844), nsgotest.Environment(core.Environment{
		OS: core.OSAndroid, Audio: true, SafeArea: core.Edges{Top: 24, Bottom: 24},
	}))

	ui.PickDirectories = func(opts nsgotest.DirectoryPick) []core.Directory {
		if !opts.Persist {
			t.Error("picker did not request a persisted grant")
		}
		return []core.Directory{dir}
	}
	ui.OpenDirectory = func(token string) (core.Directory, error) {
		if token != treeURI {
			return core.Directory{}, fmt.Errorf("unexpected token %q", token)
		}
		if revoked {
			return core.Directory{}, errors.New("directory grant is no longer held")
		}
		return dir, nil
	}
	// Wait for startup home load and initial scan so header buttons stay mounted during Press.
	ui.WaitUntil(3*time.Second, func() bool { return !a.homeBusy && !a.local.Scanning() })
	if existing {
		a.local.Rescan()
	} else {
		ui.Press("id:phone-add-folder")
	}
	ui.WaitUntil(3*time.Second, func() bool {
		return a.local.TrackCount() == 1 && !a.local.Scanning() && !a.homeBusy
	})

	// Must not copy files into private imports/ storage.
	if _, err := os.Stat(filepath.Join(dataDir, "imports")); !os.IsNotExist(err) {
		t.Fatal("Android SAF direct mode unexpectedly copied files into imports/")
	}

	res, err := a.local.Search("", music.SearchTracks, 0)
	if err != nil || len(res.Tracks) != 1 {
		t.Fatalf("tracks: %v, %v", res, err)
	}
	track := res.Tracks[0]

	if existing {
		a.open(route{page: pageBrowse, id: "songs"})
		ui.Settle()
	}

	// Playback streams the content:// URI directly through NSGo's audio.Player
	// and loads .lrc lyrics on demand from the SAF folder without copying files.
	wantURI, err := dir.MediaURI("Haruhikage.wav")
	if err != nil {
		t.Fatal(err)
	}
	ui.AudioDurations = map[string]time.Duration{wantURI: time.Minute}
	ui.WaitUntil(2*time.Second, func() bool { return ui.Exists(fmt.Sprintf("label:%q", track.Name)) })
	ui.Press(fmt.Sprintf("label:%q", track.Name))
	ui.WaitUntil(2*time.Second, func() bool { return len(ui.Players) == 1 && ui.Players[0].Playing })
	if !ui.Players[0].Playing || ui.Players[0].Source.URI != wantURI {
		t.Fatalf("expected direct content:// playback source, got %+v", ui.Players[0])
	}
	ui.WaitUntil(2*time.Second, func() bool {
		lines, loaded := a.pl.Lyrics()
		return loaded && len(lines) == 1 && lines[0].Text == "Spring sunlight"
	})

	// Settings shows the friendly folder label and permission-loss warning when revoked.
	a.settingsPage = "library"
	a.openSettings()
	ui.Settle()
	ui.Find("text:Music/Woodwind")

	revoked = true
	a.local.Rescan()
	ui.WaitUntil(3*time.Second, func() bool {
		return !a.local.Scanning() && a.local.FolderError(treeURI) != nil &&
			ui.Exists("text:Folder access lost. Remove and add it again.")
	})
	ui.Find("text:Folder access lost. Remove and add it again.")

	// Removing the folder releases persisted permission.
	ui.Press("id:settings-remove-folder")
	ui.WaitUntil(2*time.Second, func() bool { return len(a.local.Folders()) == 0 && !a.local.Scanning() })
	gotReleased := ui.ReleasedDirectories
	if len(gotReleased) != 1 || gotReleased[0] != treeURI {
		t.Fatalf("released URIs = %v, want [%s]", gotReleased, treeURI)
	}
}

type testSAFFiles struct {
	fs.FS
	tree, root string
}

func (f testSAFFiles) MediaURI(rel string) (string, error) {
	if _, err := fs.Stat(f.FS, rel); err != nil {
		return "", err
	}
	return f.tree + "/document/" + url.PathEscape(f.root+"/"+rel), nil
}
