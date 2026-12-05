package plugin

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/music"
)

const kugouHomePart = "__woodwindHomePart"

// Keep the installed module's home export and its section layout. Adapt the
// known discovery implementation in memory, like the Kugou radio bridge.
// Plugins with a different implementation keep their normal Home path.
func kugouHomeSource(id, source string) string {
	if id != "kugou-lite" || strings.Contains(source, kugouHomePart) {
		return source
	}
	_, tail, ok := strings.Cut(strings.ReplaceAll(source, "\r\n", "\n"), kugouHomeHeader)
	if !ok {
		return source
	}
	body, _, ok := strings.Cut(tail, "\n}\n\nexport async function browse(")
	if !ok || !strings.Contains(body, "subtitle: vip || undefined, sections") {
		return source
	}
	var rights string
	if strings.Contains(body, "  await markSections(sections);\n") {
		rights = kugouHomeRightsBridge
		body = strings.Replace(body, "  await markSections(sections);\n", "", 1)
	}
	for _, name := range []string{"daily", "lists", "fresh"} {
		body = strings.Replace(body, "if ("+name+".length)", "if ("+name+"?.length)", 1)
	}
	body = strings.Replace(body, "subtitle: vip || undefined, sections", "sections, incomplete: !daily || !lists || !fresh", 1)
	return source + kugouHomeBridge + body + "\n}\n" + rights
}

const kugouHomeHeader = `export async function home() {
  const vip = await claimVip(false).catch(() => null);
  const [daily, lists, fresh, played] = await Promise.all([
    dailyTracks().catch(() => []),
    recommendedPlaylists().catch(() => []),
    newSongs().catch(() => []),
    signedIn() ? recent().catch(() => []) : [],
  ]);
  const sections = [];
  if (played.length) sections.push({ title: t("Recently played"), tracks: played.slice(0, 10), morePage: "recent" });
`

const kugouHomeBridge = `
export async function __woodwindHomePart({ part }) {
  if (part === "details") {
    const [vip, played] = await Promise.all([
      claimVip(false).catch(() => null),
      signedIn() ? recent().catch(() => null) : [],
    ]);
    const sections = [];
    if (played?.length) sections.push({ title: t("Recently played"), tracks: played.slice(0, 10), morePage: "recent" });
    return { subtitle: vip || undefined, sections, incomplete: !played };
  }
  const [daily, lists, fresh] = await Promise.all([
    dailyTracks().catch(() => null),
    recommendedPlaylists().catch(() => null),
    newSongs().catch(() => null),
  ]);
  const sections = [];
`

type kugouHomeResult struct {
	music.Browse
	Incomplete bool
}

// HomeWithPreview publishes discovery without waiting for history, VIP, or
// optional rights checks. The complete page retains the plugin's usual order.
func (p *Plugin) HomeWithPreview(preview func(*music.Browse)) (*music.Browse, error) {
	if !p.Can(kugouHomePart) {
		return p.Home()
	}

	type detailsResult struct {
		page kugouHomeResult
		err  error
	}
	done := make(chan detailsResult, 1)
	go func() {
		var page kugouHomeResult
		err := p.call(kugouHomePart, map[string]string{"part": "details"}, &page)
		done <- detailsResult{page, err}
	}()

	var primary kugouHomeResult
	if err := p.call(kugouHomePart, map[string]string{"part": "discovery"}, &primary); err != nil {
		return nil, err
	}
	p.stampBrowse(&primary.Browse)
	preview(&primary.Browse)

	details := <-done
	if details.err != nil {
		return nil, details.err
	}
	home := primary.Browse
	home.Subtitle = details.page.Subtitle
	p.stampBrowse(&details.page.Browse)
	home.Sections = append(details.page.Sections, primary.Sections...)
	if p.Can(kugouHomeRights) {
		var rights music.Browse
		if err := p.call(kugouHomeRights, home.Sections, &rights); err == nil {
			p.stampBrowse(&rights)
			home.Sections = rights.Sections
		}
	}
	if primary.Incomplete || details.page.Incomplete {
		return &home, music.ErrUnavailable
	}
	return &home, nil
}

const kugouHomeRights = "__woodwindHomeRights"

const kugouHomeRightsBridge = `
export async function __woodwindHomeRights(sections) {
  await markSections(sections);
  return { sections };
}
`

// HomeCacheIdentity identifies the local Kugou session before the JS runtime
// starts. Its protocol stores Concept and Standard accounts under separate keys.
func (p *Plugin) HomeCacheIdentity() string {
	if !p.Can(kugouHomePart) {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	accountKey := "auth"
	if strings.EqualFold(strings.TrimSpace(p.settings["platform"]), "standard") {
		accountKey = "std:auth"
	}
	var account struct {
		Token  string
		UserID json.RawMessage `json:"userid"`
	}
	if data := p.storage[accountKey]; len(data) > 0 {
		if err := json.Unmarshal(data, &account); err != nil {
			return ""
		}
	}
	id := strings.Trim(string(account.UserID), "\"")
	if account.Token == "" || id == "" || id == "0" || id == "null" {
		id = ""
	}
	settings, _ := json.Marshal(p.settings)
	key := fmt.Sprintf("%x\n%s\n%s\n%s", p.homeSourceHash, i18n.Language(), id, settings)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
}
