package music

import (
	"cmp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mozillazg/go-pinyin"
	"golang.org/x/text/unicode/norm"
)

// SongTitle is the name used by song lists for sorting and jumping to letters.
type SongTitle struct {
	Letter string
	value  string
}

func PinyinTitle(name string) SongTitle {
	spelling := songSpelling(name)
	letter := "#"
	if spelling.full != "" && spelling.full[0] >= 'a' && spelling.full[0] <= 'z' {
		letter = strings.ToUpper(spelling.full[:1])
	}
	return SongTitle{Letter: letter, value: spelling.full}
}

func (t SongTitle) Compare(other SongTitle) int {
	if t.Letter == "#" && other.Letter != "#" {
		return 1
	}
	if t.Letter != "#" && other.Letter == "#" {
		return -1
	}
	return cmp.Compare(t.value, other.value)
}

func (t SongTitle) CompareDesc(other SongTitle) int {
	if t.Letter == "#" && other.Letter != "#" {
		return 1
	}
	if t.Letter != "#" && other.Letter == "#" {
		return -1
	}
	return cmp.Compare(other.value, t.value)
}

// SongSearch indexes a song's title, artist credits and album independently
// so concatenated pinyin or initials cannot span two metadata fields.
type SongSearch struct {
	fields []songSearchField
}

type songSearchField struct {
	original string
	full     string
	initials string
}

func NewSongSearch(title, album string, artists ...string) SongSearch {
	fields := make([]songSearchField, 0, 2+len(artists))
	for _, field := range append([]string{title, album}, artists...) {
		if field != "" {
			fields = append(fields, songSpelling(field))
		}
	}
	return SongSearch{fields: fields}
}

func (t *Track) SongSearch() SongSearch {
	artists := make([]string, len(t.Artists))
	for i, artist := range t.Artists {
		artists[i] = artist.Name
	}
	return NewSongSearch(t.Name, t.Album.Name, artists...)
}

type SongQuery struct {
	words []songQueryWord
}

type songQueryWord struct {
	original string
	folded   string
}

func NewSongQuery(query string) SongQuery {
	var q SongQuery
	for _, word := range strings.Fields(strings.ToLower(query)) {
		q.words = append(q.words, songQueryWord{original: word, folded: foldSongText(word)})
	}
	return q
}

func (q SongQuery) Empty() bool { return len(q.words) == 0 }

func (q SongQuery) Matches(key SongSearch) bool {
	for _, word := range q.words {
		if !matchesSongWord(key.fields, word) {
			return false
		}
	}
	return true
}

func matchesSongWord(fields []songSearchField, word songQueryWord) bool {
	for _, field := range fields {
		if strings.Contains(field.original, word.original) {
			return true
		}
		if word.folded != "" && (strings.Contains(field.full, word.folded) || strings.Contains(field.initials, word.folded)) {
			return true
		}
	}
	return false
}

func songSpelling(value string) songSearchField {
	value = strings.ToLower(value)
	var full, initials strings.Builder
	wordStart := true
	for _, r := range normalizedSongText(value) {
		if unicode.Is(unicode.Han, r) {
			if syllables := pinyin.SinglePinyin(r, pinyin.Args{Style: pinyin.Normal}); len(syllables) > 0 {
				syllable := syllables[0]
				first, _ := utf8.DecodeRuneInString(syllable)
				full.WriteString(syllable)
				initials.WriteRune(first)
				wordStart = true
				continue
			}
		}
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			full.WriteRune(r)
			if wordStart {
				initials.WriteRune(r)
			}
			wordStart = false
		case !unicode.IsMark(r):
			wordStart = true
		}
	}
	return songSearchField{original: value, full: full.String(), initials: initials.String()}
}

func foldSongText(value string) string {
	var folded strings.Builder
	for _, r := range normalizedSongText(value) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			folded.WriteRune(r)
		}
	}
	return folded.String()
}

func normalizedSongText(value string) string {
	// Pinyin commonly types ü as v. Keep it distinct from u when folding tones.
	return strings.ReplaceAll(norm.NFKD.String(value), "u\u0308", "v")
}
