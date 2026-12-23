package web

import (
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/store"
)

// funcs returns the functions of the templates.
func (w *web) funcs(tr *i18n.Translator, now func() time.Time) template.FuncMap {
	funcs := template.FuncMap{
		"icon": func(name string) template.HTML {
			return template.HTML(`<svg class="icon" aria-hidden="true"><use href="` + w.assets + "icons.svg#" + template.HTMLEscapeString(name) + `"></use></svg>`)
		},
		"day":          func(t time.Time) string { return formatDay(tr, t, now()) },
		"moment":       func(t time.Time) string { return formatMoment(tr, t, now()) },
		"duration":     formatDuration,
		"clock":        formatClock,
		"upper":        strings.ToUpper,
		"size":         func(bytes int64) string { return formatSize(tr, bytes) },
		"remaining":    func(e store.EpisodeView) string { return formatDuration(max(e.Length()-e.Position, 60)) },
		"greeting":     func() string { return greeting(tr, now()) },
		"initials":     initials,
		"tint":         func(id int64) int64 { return id % 6 },
		"percent":      percent,
		"notes":        func(text string) template.HTML { return template.HTML(sanitize(text)) },
		"episodeNotes": func(e store.EpisodeView) template.HTML { return formatEpisodeNotes(tr, e) },
		"plain":        plainText,
		"subscribe":    func(address string) template.URL { return template.URL("pcast:" + address) }, // opens AntennaPod, see its UrlChecker
		"left":         func(total int, shares ...int) int { return total - sum(shares) },
		"player":       playerData,
		"dict":         dict,
		"menu":         func(admin bool) [][]place { return menu(tr, admin) },
		"numbering":    func(e store.Episode) string { return numbering(tr, e) },
		"modes":        func() any { return downloadModes(tr) },
		"intervals":    func() any { return checkIntervals(tr) },
		"keeps":        func() []int { return store.KeepChoices },
		"modeLabel": func(m store.DownloadMode) string {
			for _, o := range downloadModes(tr) {
				if o.Mode == m {
					return o.Label
				}
			}
			return string(m)
		},
		"minutes":   func(d time.Duration) int { return int(d / time.Minute) },
		"ruleLabel": func(r store.Rule) string { return ruleLabel(tr, r) },
		"groupMode": func(g store.Group) store.DownloadMode {
			if g.Mode == nil {
				return ""
			}
			return *g.Mode
		},
		"minGroup": func() int { return store.MinGroupEpisodes },
		"reason":   func(failure string) string { return reason(tr, failure) },
		"capital":  capital,
		"event":    func(a store.Activity) eventLine { return tellEvent(tr, a) },
		"category": func(category string) string { return categoryLabel(tr, category) },
	}
	for name, f := range messageFuncs(tr) {
		funcs[name] = f
	}
	return funcs
}

func sum(all []int) (n int) {
	for _, v := range all {
		n += v
	}
	return n
}

// dict groups values for a nested template.
func dict(pairs ...any) (map[string]any, error) {
	m := map[string]any{}
	if len(pairs)%2 != 0 {
		return nil, fmt.Errorf("dict: odd number of values")
	}
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict: %v is not a name", pairs[i])
		}
		m[key] = pairs[i+1]
	}
	return m, nil
}

// playerData describes an episode to the player, as attributes of its play button.
func playerData(e store.EpisodeView) template.HTMLAttr {
	position := e.Position
	if e.Played {
		position = 0
	}
	esc := template.HTMLEscapeString
	extra := ""
	if e.SkipIntro > 0 {
		extra += fmt.Sprintf(` data-skip-intro="%d"`, e.SkipIntro)
	}
	if e.SkipOutro > 0 {
		extra += fmt.Sprintf(` data-skip-outro="%d"`, e.SkipOutro)
	}
	return template.HTMLAttr(fmt.Sprintf(`data-play="%d" data-title="%s" data-podcast="%s" data-podcast-id="%d" data-position="%.1f" data-duration="%.1f" data-downloaded="%t"%s`,
		e.Episode.ID, esc(e.Episode.Title), esc(e.PodcastTitle), e.Episode.PodcastID, position, e.Length(), e.AudioPath != "", extra))
}

// formatEpisodeNotes sanitizes an episode description and turns timestamps into
// clickable buttons that seek the player when the episode can be played.
func formatEpisodeNotes(tr *i18n.Translator, e store.EpisodeView) template.HTML {
	if !e.Playable() {
		return template.HTML(sanitize(e.Episode.Description))
	}
	attrs := string(playerData(e))
	maxSeconds := int(e.Length())
	esc := template.HTMLEscapeString
	return template.HTML(sanitizeNotes(e.Episode.Description, func(label string, secs int) string {
		if maxSeconds > 0 && secs >= maxSeconds {
			return ""
		}
		return fmt.Sprintf(`<button type="button" class="stamp-inline" %s data-at="%d" aria-label="%s">%s</button>`,
			attrs, secs, esc(tr.T("episode.timestamp.listen", label)), esc(label))
	}))
}

// formatDay writes a date the way people say it: "Today", "Yesterday", "Aug 1", with the year when it is not this one.
func formatDay(tr *i18n.Translator, t, now time.Time) string { return dayText(tr, t, now, false) }

// dayText writes a date; inline is for a date in the middle of a sentence ("today at 12:00").
func dayText(tr *i18n.Translator, t, now time.Time, inline bool) string {
	if t.IsZero() {
		return tr.T("date.unknown")
	}
	t, now = t.Local(), now.Local()
	suffix := ""
	if inline {
		suffix = ".inline"
	}
	switch sameDay := func(u time.Time) bool { return t.Year() == u.Year() && t.YearDay() == u.YearDay() }; {
	case sameDay(now):
		return tr.T("date.today" + suffix)
	case sameDay(now.AddDate(0, 0, -1)):
		return tr.T("date.yesterday" + suffix)
	}
	month := tr.T(fmt.Sprintf("date.month.%d", int(t.Month())))
	day := tr.T("date.day", t.Day(), month)
	if t.Day() == 1 {
		day = tr.T("date.first", month)
	}
	if t.Year() != now.Year() {
		day = tr.T("date.year", day, strconv.Itoa(t.Year()))
	}
	return day
}

// formatMoment writes a date with its time: "today at 12:00".
func formatMoment(tr *i18n.Translator, t, now time.Time) string {
	if t.IsZero() {
		return tr.T("date.never")
	}
	return tr.T("date.at", dayText(tr, t, now, true), t.Local().Format(tr.T("date.time")))
}

// formatDuration writes "1 h 05" or "19 min", and "" when the duration is unknown.
func formatDuration(seconds float64) string {
	if seconds <= 0 {
		return ""
	}
	minutes := max(int(math.Round(seconds/60)), 1)
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d h %02d", minutes/60, minutes%60)
}

// formatClock writes a time in an episode as the player does: 1:35, or 1:05:00 past the hour.
func formatClock(seconds float64) string {
	total := max(int(seconds), 0)
	if total >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", total/3600, total%3600/60, total%60)
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func formatSize(tr *i18n.Translator, bytes int64) string {
	for _, unit := range []struct {
		size float64
		key  string
	}{{1e12, "size.tb"}, {1e9, "size.gb"}, {1e6, "size.mb"}} {
		if v := float64(bytes) / unit.size; v >= 1 {
			return tr.T(unit.key, strings.Replace(fmt.Sprintf("%.1f", v), ".", tr.T("number.decimal"), 1))
		}
	}
	return tr.T("size.kb", (bytes+999)/1000)
}

func greeting(tr *i18n.Translator, now time.Time) string {
	if h := now.Local().Hour(); h >= 18 || h < 5 {
		return tr.T("greeting.evening")
	}
	return tr.T("greeting.day")
}

// initials returns the two letters that stand for a podcast without cover.
func initials(title string) string {
	words := strings.FieldsFunc(title, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for len(words) > 1 && utf8.RuneCountInString(words[0]) < 3 && !unicode.IsDigit([]rune(words[0])[0]) { // "L'Heure", "Le Phare"
		words = words[1:]
	}
	if len(words) == 0 {
		return "?"
	}
	first := []rune(words[0])
	if len(words) > 1 && unicode.IsDigit(first[0]) {
		return string(first[0]) + strings.ToLower(string([]rune(words[1])[0]))
	}
	return string(unicode.ToUpper(first[0])) + strings.ToLower(string(first[1:min(2, len(first))]))
}

func percent(part, total float64) int {
	if total <= 0 {
		return 0
	}
	return int(min(math.Round(part/total*100), 100))
}

func contains(folded, wanted string) bool { return strings.Contains(folded, strings.TrimSpace(wanted)) }

// numbering writes the season and the number an episode has in its feed, such as "S2 · E14".
// Only what the feed gives is shown: a zero or a missing value says nothing.
func numbering(tr *i18n.Translator, e store.Episode) string {
	var parts []string
	if e.Season != nil && *e.Season > 0 {
		parts = append(parts, tr.T("numbering.season", *e.Season))
	}
	if e.Number != nil && *e.Number > 0 {
		parts = append(parts, tr.T("numbering.number", *e.Number))
	}
	return strings.Join(parts, " · ")
}

// ruleLabel tells in words which titles a rule takes.
func ruleLabel(tr *i18n.Translator, r store.Rule) string {
	switch r.Kind {
	case store.RuleBracket:
		return tr.T("rule.bracket", r.Value)
	case store.RuleBefore:
		return tr.T("rule.before", r.Value)
	case store.RuleStarts:
		return tr.T("rule.starts", r.Value)
	case store.RuleEnds:
		return tr.T("rule.ends", r.Value)
	}
	return r.Value
}
