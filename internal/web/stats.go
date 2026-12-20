package web

import (
	"net/http"
	"slices"
	"time"

	"github.com/Antemeri/nozcast/internal/auth"
	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/store"
)

type statsBar struct {
	Label   string
	Detail  string
	Percent int
	URL     string
}

type diskBar struct {
	ID         int64
	Title      string
	Bytes      int64
	Downloaded int
	KeepLast   int
	Percent    int
}

type statsPageData struct {
	store.UserListeningStats
	Periods     []choice
	TopBars     []statsBar
	HourBars    []statsBar
	WeekdayBars []statsBar
	ShowDisk    bool
	TotalBytes  int64
	DiskBars    []diskBar
}

func (w *web) statsPage(rw http.ResponseWriter, r *http.Request) (page, error) {
	tr := translator(r)
	period := r.URL.Query().Get("periode")
	switch period {
	case "7d", "30d", "year", "all":
	default:
		period = "30d"
	}
	stats, err := w.DB.ListeningStats(r.Context(), period, time.Now())
	if err != nil {
		return page{}, err
	}
	d := statsPageData{UserListeningStats: stats}
	for _, p := range []struct{ key, label string }{
		{"7d", tr.T("stats.period.7d")},
		{"30d", tr.T("stats.period.30d")},
		{"year", tr.T("stats.period.year")},
		{"all", tr.T("stats.period.all")},
	} {
		d.Periods = append(d.Periods, choice{Label: p.label, URL: "/statistiques?periode=" + p.key, Selected: p.key == period})
	}

	if len(stats.TopPodcasts) > 0 {
		peak := max(stats.TopPodcasts[0].ListenedSeconds, 1)
		for _, p := range stats.TopPodcasts {
			d.TopBars = append(d.TopBars, statsBar{
				Label:   p.Title,
				Detail:  formatDuration(p.ListenedSeconds),
				Percent: percent(p.ListenedSeconds, peak),
				URL:     "/podcasts/" + formatInt64(p.PodcastID),
			})
		}
	}

	peakHour := 0.0
	for _, v := range stats.ByHour {
		if v > peakHour {
			peakHour = v
		}
	}
	if peakHour > 0 {
		for h, v := range stats.ByHour {
			d.HourBars = append(d.HourBars, statsBar{
				Label:   formatHour(h),
				Detail:  formatDuration(v),
				Percent: percent(v, peakHour),
			})
		}
	}

	peakDay := 0.0
	for _, v := range stats.ByWeekday {
		if v > peakDay {
			peakDay = v
		}
	}
	if peakDay > 0 {
		labels := weekdayLabels(tr)
		for i, v := range stats.ByWeekday {
			d.WeekdayBars = append(d.WeekdayBars, statsBar{
				Label:   labels[i],
				Detail:  formatDuration(v),
				Percent: percent(v, peakDay),
			})
		}
	}

	if user, _ := auth.UserFrom(r.Context()); user.Admin {
		podcasts, err := w.Podcasts(r.Context())
		if err != nil {
			return page{}, err
		}
		var withFiles []diskBar
		for _, p := range podcasts {
			if p.Stats.Bytes <= 0 {
				continue
			}
			d.TotalBytes += p.Stats.Bytes
			withFiles = append(withFiles, diskBar{
				ID: p.ID, Title: p.Title, Bytes: p.Stats.Bytes,
				Downloaded: p.Stats.Downloaded, KeepLast: p.KeepLast,
			})
		}
		slices.SortFunc(withFiles, func(a, b diskBar) int {
			if a.Bytes > b.Bytes {
				return -1
			}
			if a.Bytes < b.Bytes {
				return 1
			}
			return 0
		})
		if len(withFiles) > 0 {
			peak := float64(withFiles[0].Bytes)
			for i := range withFiles {
				withFiles[i].Percent = percent(float64(withFiles[i].Bytes), peak)
			}
		}
		d.ShowDisk = true
		d.DiskBars = withFiles
	}

	return page{template: "stats", Title: tr.T("stats.title"), Section: "settings", Data: d}, nil
}

func weekdayLabels(tr *i18n.Translator) [7]string {
	return [7]string{
		tr.T("stats.day.mon"), tr.T("stats.day.tue"), tr.T("stats.day.wed"),
		tr.T("stats.day.thu"), tr.T("stats.day.fri"), tr.T("stats.day.sat"), tr.T("stats.day.sun"),
	}
}

func formatHour(h int) string {
	if h < 10 {
		return "0" + formatInt64(int64(h)) + "h"
	}
	return formatInt64(int64(h)) + "h"
}

func formatInt64(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
