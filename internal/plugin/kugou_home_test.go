package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HengWh/woodwind-music/internal/music"
)

func TestKugouHomePreviewAndSessionIdentity(t *testing.T) {
	src, err := os.ReadFile("testdata/kugou_home.js")
	if err != nil {
		t.Fatal(err)
	}
	// The fork additionally checks rights after getting the home sections.
	source := strings.Replace(string(src), `  return { title: "Kugou fixture", subtitle:`, `  await markSections(sections);
  return { title: "Kugou fixture", subtitle:`, 1) + `
async function markSections(sections) {
  for (const section of sections)
    for (const track of section.tracks || []) track.unavailable = true;
}
`
	dir, data := write(t, `{"id":"kugou-lite"}`, source)
	accountDir := filepath.Join(data, "kugou-lite")
	if err := os.Mkdir(accountDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(accountDir, "storage.json"), []byte(`{"holdDetails":true,"auth":{"token":"fixture","userid":42},"std:auth":{"token":"fixture","userid":43}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Load(dir, data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	signedIn := p.HomeCacheIdentity()
	if signedIn == "" {
		t.Fatal("the compatible plugin's local session could not be identified")
	}

	previews, completed, failed := make(chan *music.Browse, 1), make(chan *music.Browse, 1), make(chan error, 1)
	go func() {
		page, err := p.HomeWithPreview(func(page *music.Browse) { previews <- page })
		completed <- page
		failed <- err
	}()
	select {
	case page := <-previews:
		if len(page.Sections) != 4 || page.Sections[0].MorePage != "recent" || len(page.Sections[0].Tracks) != 0 ||
			page.Sections[1].MorePage != "daily" || page.Sections[1].Tracks[0].Unavailable ||
			page.Sections[1].Tracks[0].Source != "kugou-lite" {
			t.Fatalf("unexpected first discovery result: %+v", page)
		}
	case <-time.After(time.Second):
		t.Fatal("discovery waited for VIP")
	}
	select {
	case <-completed:
		t.Fatal("the complete page arrived before the VIP gate was released")
	default:
	}
	if err := p.call("allowDetails", nil, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case page := <-completed:
		if err := <-failed; err != nil {
			t.Fatal(err)
		}
		if len(page.Sections) != 4 || page.Subtitle != "VIP" || page.Sections[0].MorePage != "recent" ||
			len(page.Sections[0].Tracks) != 0 || page.Sections[1].MorePage != "daily" ||
			!page.Sections[1].Tracks[0].Unavailable {
			t.Fatalf("the completed discovery did not apply VIP and rights: %+v", page)
		}
	case <-time.After(time.Second):
		t.Fatal("the complete page did not arrive")
	}
	recent, err := p.Recent()
	if err != nil || len(recent) != 1 || recent[0].Name != "Online history 1" {
		t.Fatalf("account history should load on demand only: %+v, %v", recent, err)
	}
	if err := p.SetSetting("platform", "standard"); err != nil {
		t.Fatal(err)
	}
	if p.HomeCacheIdentity() == signedIn {
		t.Fatal("Standard shares the Concept cache")
	}
	if err := p.SetSetting("platform", ""); err != nil {
		t.Fatal(err)
	}
	beforeSignOut := p.HomeCacheIdentity()
	if err := p.SignOut(); err != nil {
		t.Fatal(err)
	}
	if guest := p.HomeCacheIdentity(); guest == "" || guest == beforeSignOut {
		t.Fatal("sign-out did not change the cache identity")
	}
}

func TestKugouHomeKeepsNormalExportForOtherImplementations(t *testing.T) {
	p := load(t, `{"id":"kugou-lite"}`, `export function home() { return {title:"normal home"}; }`)
	page, err := p.HomeWithPreview(func(*music.Browse) { t.Error("normal Home unexpectedly published a preview") })
	if err != nil || page.Title != "normal home" || p.HomeCacheIdentity() != "" {
		t.Fatalf("normal Home fallback failed: %+v, %v", page, err)
	}
}

func TestKugouHomeReportsAnIncompleteRefresh(t *testing.T) {
	src, err := os.ReadFile("testdata/kugou_home.js")
	if err != nil {
		t.Fatal(err)
	}
	source := strings.Replace(string(src), `if (host.storage.get("offline"))`, `if (true)`, 1)
	p := load(t, `{"id":"kugou-lite"}`, source)
	page, err := p.HomeWithPreview(func(*music.Browse) {})
	if !errors.Is(err, music.ErrUnavailable) || len(page.Sections) != 3 {
		t.Fatalf("expected a partial result and an error, got %+v, %v", page, err)
	}
	if reason := music.Reason(err); reason != "offline fixture" {
		t.Fatalf("expected underlying failure reason, got %q (%v)", reason, err)
	}
}
