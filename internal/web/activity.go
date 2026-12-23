package web

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/store"
)

// eventLine is what the activity log says of an event.
type eventLine struct {
	Label  string // what happened
	Detail string // to what, or why
}

var (
	checkSummary = regexp.MustCompile(`^(\d+) files checked, (?:all intact|(\d+) problem\(s\))$`)
	diskFull     = regexp.MustCompile(`disk is full|no space left on device`)
	notWritable  = regexp.MustCompile(`permission denied|read-only file system|input/output error|unable to open database file`)
)

// tellEvent tells an event of the activity log in the language of tr: the database holds a code and a
// summary in English. The label of an event is the message "system.event." and its code; an event
// without one stays as it was written down.
func tellEvent(tr *i18n.Translator, a store.Activity) eventLine {
	key := "system.event." + a.Event
	line := eventLine{Label: tr.T(key), Detail: a.Summary}
	if line.Label == key {
		line.Label = a.Event
		return line
	}
	switch a.Event {
	case "feed.failed", "download.failed":
		if title, failure, ok := cutFailure(tr, a); ok {
			line.Detail = tr.T("system.event.why", title, reason(tr, failure))
		} else {
			line.Detail = reason(tr, a.Summary)
		}
	case "backup.failed":
		switch {
		case diskFull.MatchString(a.Summary):
			line.Detail = tr.T("system.event.disk_full")
		case notWritable.MatchString(a.Summary):
			line.Detail = tr.T("system.event.backups_folder")
		}
	case "check.done":
		found := checkSummary.FindStringSubmatch(a.Summary)
		if found == nil {
			line.Detail = reason(tr, a.Summary)
			break
		}
		files, _ := strconv.Atoi(found[1])
		problems := tr.T("system.event.no_problem")
		if n, _ := strconv.Atoi(found[2]); n > 0 {
			problems = tr.N("system.event.problems", n)
		}
		line.Detail = tr.N("system.event.files", files) + ", " + problems
	}
	return line
}

// cutFailure separates the title from the failure in the summary of an event. Both may hold a colon: the title
// is the one of the podcast or the episode. If it changed since, the failure starts at the first colon that
// is followed by one that reason knows.
func cutFailure(tr *i18n.Translator, a store.Activity) (title, failure string, ok bool) {
	if a.Title != "" {
		if failure, ok := strings.CutPrefix(a.Summary, a.Title+": "); ok {
			return a.Title, failure, true
		}
	}
	for i := range a.Summary {
		if failure, ok := strings.CutPrefix(a.Summary[i:], ": "); ok && reason(tr, failure) != failure {
			return a.Summary[:i], failure, true
		}
	}
	return "", "", false
}

// categoryLabel names a category of the activity log as its filter does.
func categoryLabel(tr *i18n.Translator, category string) string {
	key := "system.filter." + category
	if label := tr.T(key); label != key {
		return label
	}
	return category
}
