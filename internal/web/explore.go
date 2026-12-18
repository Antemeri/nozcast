package web

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Antemeri/nozcast/internal/directory"
)

// exploreData is what the page Explorer shows: the charts of the directory.
type exploreData struct {
	Country    string
	Countries  []string
	Category   string // identifier of the category, "" for the general chart
	Genres     []directory.Genre
	GenreName  string
	Podcasts   []chartRow
	Failed     bool
	Episodes   chartEpisodes
	CountryURL func(code string) string
}

type chartEpisodes struct {
	Shown  bool // the chart of episodes goes with the general chart only
	Asked  bool
	Failed bool
	List   []episodeRow
}

// chartRow is a podcast of a chart.
type chartRow struct {
	directoryResult
	Rank   int
	Genres []string
}

// episodeRow is an episode of the chart of episodes.
type episodeRow struct {
	directory.TopEpisode
	Tint         int64
	Picture      string
	InLibrary    int64
	Unsubscribed bool
}

// explorePage shows the charts of the directory, to find podcasts to subscribe to. The
// chart of episodes is asked for once the rest of the page is there.
func (w *web) explorePage(rw http.ResponseWriter, r *http.Request) (page, error) {
	q := r.URL.Query()
	d := exploreData{Country: q.Get("pays"), Category: q.Get("categorie"), Countries: w.find.Countries(), Genres: directory.Genres}
	if d.Country == "" {
		d.Country = d.Countries[0]
	}
	if !slices.Contains(d.Countries, d.Country) {
		return page{}, errNotFound
	}
	if d.Category != "" {
		i := slices.IndexFunc(directory.Genres, func(g directory.Genre) bool { return g.ID == d.Category })
		if i < 0 {
			return page{}, errNotFound
		}
		d.GenreName = directory.Genres[i].Name
	}
	d.CountryURL = func(code string) string {
		v := url.Values{}
		if code != d.Countries[0] {
			v.Set("pays", code)
		}
		if d.Category != "" {
			v.Set("categorie", d.Category)
		}
		if len(v) == 0 {
			return "/explorer"
		}
		return "/explorer?" + v.Encode()
	}
	d.Episodes.Shown = d.Category == ""
	if q.Get("episodes") != "" && d.Episodes.Shown {
		d.Episodes.Asked = true
		d.Episodes.List, d.Episodes.Failed = w.askChartEpisodes(r, d.Country)
	} else {
		d.Podcasts, d.Failed = w.askChart(r, d.Country, d.Category)
	}
	return page{template: "explore", Title: translator(r).T("nav.explore"), Section: "explore", Data: d}, nil
}

func (w *web) askChart(r *http.Request, country, category string) (rows []chartRow, failed bool) {
	top, err := w.find.Top(r.Context(), country, category)
	if err != nil {
		if r.Context().Err() == nil {
			w.log.Warn("chart failed", "error", err)
		}
		return nil, true
	}
	for i, p := range top {
		row := chartRow{directoryResult: directoryResult{Podcast: p.Podcast, Tint: int64(i)}, Rank: p.Rank, Genres: p.Genres}
		if p.ImageURL != "" {
			row.Picture = "/annuaire/image?u=" + url.QueryEscape(p.ImageURL)
		}
		row.InLibrary, row.Unsubscribed = w.knownFeed(r, p.FeedURL)
		rows = append(rows, row)
	}
	return rows, false
}

func (w *web) askChartEpisodes(r *http.Request, country string) (rows []episodeRow, failed bool) {
	top, err := w.find.TopEpisodes(r.Context(), country)
	if err != nil {
		if r.Context().Err() == nil {
			w.log.Warn("chart of episodes failed", "error", err)
		}
		return nil, true
	}
	for i, e := range top {
		row := episodeRow{TopEpisode: e, Tint: int64(i)}
		if e.ImageURL != "" {
			row.Picture = "/annuaire/image?u=" + url.QueryEscape(e.ImageURL)
		}
		row.InLibrary, row.Unsubscribed = w.knownFeed(r, e.FeedURL)
		rows = append(rows, row)
	}
	return rows, false
}

// knownFeed says which podcast of the library has this feed, and whether it is not subscribed.
func (w *web) knownFeed(r *http.Request, feed string) (id int64, unsubscribed bool) {
	if known, err := w.DB.PodcastByFeedURL(r.Context(), feed); err == nil {
		return known.ID, !known.Subscribed
	}
	return 0, false
}

// openPreview saves a podcast of the charts to look at it and listen to it, without subscribing,
// then opens its page.
func (w *web) openPreview(rw http.ResponseWriter, r *http.Request) {
	address := strings.TrimSpace(r.PostFormValue("adresse"))
	if u, err := url.Parse(address); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		w.answer(rw, r, back(r), "", userErr("err.feed_scheme"))
		return
	}
	p, err := w.Scheduler.Preview(r.Context(), address)
	if err != nil {
		w.answer(rw, r, back(r), "", err)
		return
	}
	w.answer(rw, r, fmt.Sprintf("/podcasts/%d", p.ID), "", nil)
}
