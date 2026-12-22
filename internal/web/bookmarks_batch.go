package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

type bookmarksPageData struct {
	Query     string
	Bookmarks []store.Bookmark
	ExportURL string
}

func (w *web) bookmarksPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, err := w.DB.ListBookmarksFiltered(r.Context(), q)
	if err != nil {
		return page{}, err
	}
	exportURL := "/signets/export.md"
	if q != "" {
		u := *r.URL
		u.Path = "/signets/export.md"
		vq := u.Query()
		vq.Set("q", q)
		u.RawQuery = vq.Encode()
		exportURL = u.RequestURI()
	}
	return page{
		template: "bookmarks",
		Title:    translator(r).T("bookmarks.title"),
		Section:  "bookmarks",
		Data:     bookmarksPageData{Query: q, Bookmarks: items, ExportURL: exportURL},
	}, nil
}

func (w *web) exportBookmarksMD(rw http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, err := w.DB.ListBookmarksFiltered(r.Context(), q)
	if err != nil {
		w.showError(rw, r, err)
		return
	}
	md := formatBookmarksMarkdown(translator(r).T("bookmarks.export_heading"), items, w.PublicURL)
	rw.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	rw.Header().Set("Content-Disposition", `attachment; filename="nozcast-bookmarks.md"`)
	rw.Header().Set("Cache-Control", "no-store")
	_, _ = rw.Write([]byte(md))
}

func (w *web) exportEpisodeBookmarksMD(rw http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		w.showError(rw, r, err)
		return
	}
	ep, err := w.DB.EpisodeView(r.Context(), id)
	if err != nil {
		w.showError(rw, r, err)
		return
	}
	items, err := w.DB.ListBookmarks(r.Context(), id)
	if err != nil {
		w.showError(rw, r, err)
		return
	}
	md := formatBookmarksMarkdown(ep.Episode.Title, items, w.PublicURL)
	rw.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	rw.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="nozcast-episode-%d-bookmarks.md"`, id))
	rw.Header().Set("Cache-Control", "no-store")
	_, _ = rw.Write([]byte(md))
}

var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", `*`, `\*`, `_`, `\_`, `[`, `\[`, `]`, `\]`, `<`, `\<`, `>`, `\>`, `#`, `\#`, `~`, `\~`, `|`, `\|`, `$`, `\$`,
)

// plainMarkdown writes the title of a podcast or of an episode, which comes from a feed, so that it reads as it is on one line.
func plainMarkdown(title string) string {
	return markdownEscaper.Replace(strings.Join(strings.Fields(title), " "))
}

// formatBookmarksMarkdown renders bookmarks as Obsidian-ready Markdown grouped by podcast and episode.
func formatBookmarksMarkdown(heading string, items []store.Bookmark, publicURL string) string {
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(plainMarkdown(heading))
	b.WriteString("\n\n")
	if len(items) == 0 {
		return b.String()
	}
	base := strings.TrimRight(publicURL, "/")
	type groupKey struct {
		podcast string
		epID    int64
		epTitle string
	}
	var order []groupKey
	grouped := map[groupKey][]store.Bookmark{}
	for _, bm := range items {
		k := groupKey{podcast: bm.PodcastTitle, epID: bm.EpisodeID, epTitle: bm.EpisodeTitle}
		if _, ok := grouped[k]; !ok {
			order = append(order, k)
		}
		grouped[k] = append(grouped[k], bm)
	}
	for _, k := range order {
		b.WriteString("## ")
		b.WriteString(plainMarkdown(k.podcast))
		b.WriteString(" — ")
		b.WriteString(plainMarkdown(k.epTitle))
		b.WriteString("\n")
		if base != "" {
			fmt.Fprintf(&b, "%s/episodes/%d\n", base, k.epID)
		}
		b.WriteString("\n")
		for _, bm := range grouped[k] {
			ts := formatClock(bm.Position)
			if base != "" {
				fmt.Fprintf(&b, "- [%s](%s/episodes/%d)", ts, base, bm.EpisodeID)
			} else {
				fmt.Fprintf(&b, "- **%s**", ts)
			}
			if note := strings.TrimSpace(bm.Note); note != "" {
				b.WriteString(" — ")
				b.WriteString(strings.ReplaceAll(note, "\n", " "))
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (w *web) savePodcastPrefs(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	intro, err1 := parseSkipField(r.PostFormValue("skip_intro"))
	outro, err2 := parseSkipField(r.PostFormValue("skip_outro"))
	if err1 != nil || err2 != nil {
		return "", store.ErrInvalidSkip
	}
	if err := w.DB.SetPodcastPrefs(r.Context(), id, store.PodcastPrefs{SkipIntro: intro, SkipOutro: outro}, time.Now()); err != nil {
		return "", err
	}
	return translator(r).T("msg.skip_saved"), nil
}

func parseSkipField(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 || v > store.MaxSkipSeconds {
		return 0, store.ErrInvalidSkip
	}
	return v, nil
}

func (w *web) markOlderPlayed(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	epID, err := strconv.ParseInt(strings.TrimSpace(r.PostFormValue("episode_id")), 10, 64)
	if err != nil || epID < 1 {
		return "", userErr("err.not_found")
	}
	n, err := w.DB.MarkOlderPlayed(r.Context(), id, epID, time.Now())
	if err != nil {
		return "", err
	}
	if n == 0 {
		return translator(r).T("msg.marked_older.none"), nil
	}
	return translator(r).N("msg.marked_older", n), nil
}

func (w *web) batchEpisodes(r *http.Request) (string, error) {
	if err := r.ParseForm(); err != nil {
		return "", store.ErrInvalidBatch
	}
	action := strings.TrimSpace(r.PostFormValue("action"))
	rawIDs := r.PostForm["episode_id"]
	if len(rawIDs) == 0 {
		return "", userErr("err.batch_empty")
	}
	ids := make([]int64, 0, len(rawIDs))
	for _, s := range rawIDs {
		id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil || id < 1 {
			return "", store.ErrInvalidBatch
		}
		ids = append(ids, id)
	}
	n, err := w.DB.BatchEpisodes(r.Context(), ids, action, time.Now())
	if err != nil {
		return "", err
	}
	return translator(r).N("msg.batch_updated", n), nil
}
