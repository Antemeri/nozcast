package store

import (
	"context"
	"database/sql"
	"html"
	"regexp"
	"strings"
	"unicode"

	"github.com/Antemeri/nozcast/internal/extras"
)

// SearchMatch describes where an episode matched a full-text search query
// outside its title (in its description or its transcript).
type SearchMatch struct {
	Where        string  // "description" or "transcript"
	Excerpt      string  // plain text excerpt around the match
	TranscriptAt float64 // seconds into the episode when matched in a timed transcript, -1 otherwise
}

// ftsQuery turns arbitrary user input into a safe FTS5 MATCH expression using
// prefix matching on each Unicode word. Returns "" when there are no searchable words.
func ftsQuery(raw string) string {
	words := searchTokens(raw)
	if len(words) == 0 {
		return ""
	}
	parts := make([]string, len(words))
	for i, w := range words {
		parts[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"*`
	}
	return strings.Join(parts, " ")
}

func searchTokens(raw string) []string {
	var tokens []string
	var cur strings.Builder
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

var (
	ftsScriptStyle = regexp.MustCompile(`(?is)<(script|style)\b.*?</(script|style)\s*>`)
	ftsHTMLTags    = regexp.MustCompile(`<[^>]*>`)
	ftsSpaces      = regexp.MustCompile(`\s+`)
)

// plainIndexText strips HTML markup and normalizes whitespace for FTS indexing.
func plainIndexText(s string) string {
	if s == "" {
		return ""
	}
	s = ftsScriptStyle.ReplaceAllString(s, " ")
	s = ftsHTMLTags.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(ftsSpaces.ReplaceAllString(s, " "))
}

// plainTranscriptText turns a raw transcript file into plain searchable text.
func plainTranscriptText(body, mime string) string {
	if segs, err := extras.ParseTranscript([]byte(body), mime); err == nil && len(segs) > 0 {
		var b strings.Builder
		for i, seg := range segs {
			if i > 0 {
				b.WriteByte(' ')
			}
			if seg.Speaker != "" {
				b.WriteString(seg.Speaker)
				b.WriteByte(' ')
			}
			b.WriteString(seg.Text)
		}
		return b.String()
	}
	return plainIndexText(body)
}

// syncPodcastFTS refreshes episodes_fts for episodes inserted or updated at stamp.
func syncPodcastFTS(ctx context.Context, tx *sql.Tx, podcastID int64, stamp string) error {
	rows, err := tx.QueryContext(ctx, `
SELECT e.id, e.title, e.description, coalesce(t.body, ''), coalesce(t.type, '')
FROM episodes e
LEFT JOIN episode_transcripts t ON t.episode_id = e.id
WHERE e.podcast_id = ? AND e.updated_at = ?`, podcastID, stamp)
	if err != nil {
		return err
	}
	type item struct {
		id         int64
		title      string
		desc       string
		transcript string
		mime       string
	}
	var changed []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.title, &it.desc, &it.transcript, &it.mime); err != nil {
			rows.Close()
			return err
		}
		changed = append(changed, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, it := range changed {
		tr := ""
		if it.transcript != "" {
			tr = plainTranscriptText(it.transcript, it.mime)
		}
		if err := replaceEpisodeFTS(ctx, tx, it.id, it.title, plainIndexText(it.desc), tr); err != nil {
			return err
		}
	}
	return nil
}

func replaceEpisodeFTS(ctx context.Context, tx *sql.Tx, episodeID int64, title, description, transcript string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM episodes_fts WHERE rowid = ?", episodeID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx,
		"INSERT INTO episodes_fts (rowid, title, description, transcript) VALUES (?, ?, ?, ?)",
		episodeID, title, description, transcript)
	return err
}

// SearchMatches returns excerpts for the given episodes when query matched their
// description or transcript via FTS5. Episodes that matched only their title are omitted.
func (s *Store) SearchMatches(ctx context.Context, query string, episodeIDs []int64) (map[int64]SearchMatch, error) {
	fts := ftsQuery(query)
	if fts == "" || len(episodeIDs) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(episodeIDs))
	args := make([]any, 0, len(episodeIDs)+1)
	args = append(args, fts)
	for i, id := range episodeIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	q := `
SELECT f.rowid,
       snippet(episodes_fts, 0, char(2), char(3), '…', 16),
       snippet(episodes_fts, 1, char(2), char(3), '…', 18),
       snippet(episodes_fts, 2, char(2), char(3), '…', 18),
       coalesce(t.body, ''), coalesce(t.type, '')
FROM episodes_fts f
LEFT JOIN episode_transcripts t ON t.episode_id = f.rowid
WHERE episodes_fts MATCH ? AND f.rowid IN (` + strings.Join(placeholders, ",") + `)`

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	foldedTokens := foldedSearchTokens(query)
	matches := map[int64]SearchMatch{}
	for rows.Next() {
		var id int64
		var titleSnip, descSnip, trSnip, trBody, trType string
		if err := rows.Scan(&id, &titleSnip, &descSnip, &trSnip, &trBody, &trType); err != nil {
			return nil, err
		}
		// Prefer transcript match (especially timed), then description match; skip title-only hits.
		if hasFTSSnipHit(trSnip) {
			at, segText := findTranscriptHit(trBody, trType, foldedTokens)
			excerpt := cleanSnippet(trSnip)
			if segText != "" {
				excerpt = segText
			}
			matches[id] = SearchMatch{Where: "transcript", Excerpt: excerpt, TranscriptAt: at}
		} else if hasFTSSnipHit(descSnip) && !hasFTSSnipHit(titleSnip) {
			matches[id] = SearchMatch{Where: "description", Excerpt: cleanSnippet(descSnip), TranscriptAt: -1}
		} else if hasFTSSnipHit(descSnip) {
			// Matched both title and description: still useful to show description context.
			matches[id] = SearchMatch{Where: "description", Excerpt: cleanSnippet(descSnip), TranscriptAt: -1}
		}
	}
	return matches, rows.Err()
}

// The words found are put between two control characters, which no text holds: a bracket of the text is not a match.
const matchStart, matchEnd = "\x02", "\x03"

func hasFTSSnipHit(s string) bool { return strings.Contains(s, matchStart) }

func cleanSnippet(s string) string {
	return plainIndexText(strings.NewReplacer(matchStart, "", matchEnd, "").Replace(s))
}

func foldedSearchTokens(query string) []string {
	raw := searchTokens(query)
	out := make([]string, 0, len(raw))
	for _, w := range raw {
		if f := Fold(w); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func findTranscriptHit(body, mime string, tokens []string) (float64, string) {
	if body == "" || len(tokens) == 0 {
		return -1, ""
	}
	segs, err := extras.ParseTranscript([]byte(body), mime)
	if err != nil {
		return -1, ""
	}
	// First pass: segment containing all tokens.
	for _, seg := range segs {
		folded := Fold(seg.Speaker + " " + seg.Text)
		if containsAll(folded, tokens) {
			return seg.Start, trimExcerpt(seg.Text, 160)
		}
	}
	// Second pass: segment containing at least the first token.
	for _, seg := range segs {
		folded := Fold(seg.Speaker + " " + seg.Text)
		if strings.Contains(folded, tokens[0]) {
			return seg.Start, trimExcerpt(seg.Text, 160)
		}
	}
	return -1, ""
}

func containsAll(haystack string, needles []string) bool {
	for _, n := range needles {
		if !strings.Contains(haystack, n) {
			return false
		}
	}
	return true
}

func trimExcerpt(text string, limit int) string {
	r := []rune(strings.TrimSpace(text))
	if len(r) <= limit {
		return string(r)
	}
	return strings.TrimSpace(string(r[:limit])) + "…"
}
