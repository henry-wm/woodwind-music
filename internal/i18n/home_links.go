package i18n

import "strings"

// MatchHomeLinkTitle identifies common localized discovery link titles returned
// by plugins, independently of the active UI language.
func MatchHomeLinkTitle(title string) string {
	lower := strings.ToLower(strings.TrimSpace(title))
	compact := strings.ReplaceAll(lower, " ", "")
	switch {
	case strings.Contains(compact, "私人fm") || strings.Contains(compact, "privatefm") ||
		strings.Contains(compact, "personalfm") || lower == "电台" || lower == "radio":
		return "fm"
	case compact == "发现音乐" || compact == "发现" || lower == "discover music" || lower == "explore music" || lower == "discover":
		return "discover"
	case strings.Contains(compact, "排行榜") || strings.Contains(compact, "榜单") ||
		lower == "charts" || lower == "top charts":
		return "charts"
	case strings.Contains(compact, "有声书") || strings.Contains(compact, "听书") ||
		strings.Contains(lower, "audiobook"):
		return "audiobook"
	case strings.Contains(compact, "播客") || strings.Contains(lower, "podcast"):
		return "podcast"
	case strings.Contains(compact, "歌单") || strings.Contains(lower, "playlist"):
		return "playlist"
	case strings.Contains(compact, "专辑") || strings.Contains(lower, "album"):
		return "album"
	case strings.Contains(compact, "歌手") || strings.Contains(lower, "artist"):
		return "artist"
	default:
		return ""
	}
}
