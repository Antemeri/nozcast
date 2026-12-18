package downloads

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Antemeri/nozcast/internal/store"
)

const (
	maxSlugBytes = 80
	// File systems allow 255 bytes per name; the rest is for the date, " (2)" and the extensions.
	maxTitleBytes = 180
)

// unaccent covers the accented letters of western languages; other letters are kept as they are.
var unaccent = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "æ", "ae", "ç", "c",
	"è", "e", "é", "e", "ê", "e", "ë", "e", "ì", "i", "í", "i", "î", "i", "ï", "i", "ñ", "n",
	"ò", "o", "ó", "o", "ô", "o", "õ", "o", "ö", "o", "ø", "o", "œ", "oe",
	"ù", "u", "ú", "u", "û", "u", "ü", "u", "ý", "y", "ÿ", "y", "ß", "ss",
)

// Slug turns a podcast title into a folder name: lowercase letters and digits
// separated by dashes.
func Slug(title string) string {
	var b strings.Builder
	for _, r := range unaccent.Replace(strings.ToLower(title)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r): // accent written as a separate character
		default:
			b.WriteByte(' ')
		}
	}
	slug := strings.Join(strings.Fields(b.String()), "-")
	slug = strings.Trim(truncate(slug, maxSlugBytes), "-")
	if slug == "" {
		return "podcast"
	}
	return slug
}

// baseName returns the file name of an episode, without extension, and its
// year folder. The name is valid on Linux, Windows and SMB shares.
func baseName(e store.Episode) (year, name string) {
	title := truncate(cleanTitle(e.Title), maxTitleBytes)
	title = strings.TrimRight(title, " .") // Windows drops them silently
	if title == "" {
		title = "Sans titre"
	}
	if e.PublishedAt.IsZero() {
		return "sans-date", title
	}
	date := e.PublishedAt.Local()
	return date.Format("2006"), date.Format(time.DateOnly) + " - " + title
}

func cleanTitle(title string) string {
	var b strings.Builder
	for _, r := range title {
		switch {
		case unicode.IsSpace(r): // also covers no-break spaces and line breaks
			b.WriteByte(' ')
		case r == ':':
			b.WriteString(" - ")
		case strings.ContainsRune(`/\|`, r):
			b.WriteByte('-')
		case r == '"':
			b.WriteByte('\'')
		case strings.ContainsRune(`<>?*`, r) || unicode.IsControl(r):
		case unicode.Is(unicode.Cf, r) && r != '‍': // invisible, except the joiner used by emojis
		default:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// truncate cuts s to at most max bytes without splitting a character.
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}
