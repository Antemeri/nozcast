package store

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// RuleKind tells how a rule reads a title.
type RuleKind string

const (
	RuleBracket RuleKind = "bracket" // a tag between brackets at the start: "[NBA] ..."
	RuleBefore  RuleKind = "before"  // a name before a colon or a dash, a number allowed: "Podcast #12 : ..."
	RuleStarts  RuleKind = "starts"  // words at the start: "Libre antenne du 3 mars"
	RuleEnds    RuleKind = "ends"    // words at the end, after a bar or not: "... | Hors-série"
)

// Rule finds the titles of a group. Case, accents and the kind of space do not matter.
type Rule struct {
	Kind  RuleKind
	Value string
}

const maxRuleValue = 80

// Valid tells whether the rule can be used.
func (r Rule) Valid() bool {
	switch r.Kind {
	case RuleBracket, RuleBefore, RuleStarts, RuleEnds:
		return strings.TrimSpace(r.Value) != "" && len(r.Value) <= maxRuleValue
	}
	return false
}

func (r Rule) String() string { return fmt.Sprintf("%s %q", r.Kind, r.Value) }

// Matches tells whether a title is one of the group.
func (r Rule) Matches(title string) bool {
	match := r.matcher()
	return match(title)
}

// matcher prepares the rule for many titles. An invalid rule matches nothing.
func (r Rule) matcher() func(title string) bool {
	if !r.Valid() {
		return func(string) bool { return false }
	}
	value := regexp.QuoteMeta(normalize(r.Value))
	var pattern string
	switch r.Kind {
	case RuleBracket:
		pattern = `^\[\s*` + value + `\s*\]`
	case RuleBefore:
		pattern = `^` + value + `(?:\s+\d+|\s*#\d+)?\s*(?::|\s[-–—]\s)`
	case RuleStarts:
		pattern = `^` + value + `(?:[^\p{L}\p{N}]|$)`
	case RuleEnds:
		pattern = `(?:^|[^\p{L}\p{N}])` + value + `(?:\s*#?\d+)*[\s?!.…]*$`
	}
	re := regexp.MustCompile(pattern)
	return func(title string) bool { return re.MatchString(normalize(title)) }
}

// normalize prepares a title to be compared: no case, no accents, plain
// apostrophes, and one ordinary space between words (feeds are full of no-break spaces).
func normalize(title string) string {
	title = strings.NewReplacer("’", "'", "‘", "'").Replace(title)
	return strings.Join(strings.Fields(Fold(title)), " ")
}

// Detection settings.
const (
	MinGroupEpisodes = 5   // a pattern under this is not a group
	maxProposals     = 15  // the most useful ones are enough
	maxShare         = 0.9 // a pattern of nearly every episode sorts nothing
	maxWords         = 4   // longest run of words taken as a pattern
)

// Proposal is a group the titles suggest.
type Proposal struct {
	Name     string // the pattern as written in the titles
	Rule     Rule
	Episodes int      // how many episodes it would take, the ones of the proposals before it left out
	Samples  []string // up to three titles
}

// candidate is a pattern found in one title.
type candidate struct {
	rule     Rule
	key      string // the normalized rule, to count equal patterns together
	explicit bool   // found by a separator (brackets, colon, bar): preferred to a run of words
	words    int
}

var stopwords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`le la les l' un une des de du d' et en a au aux ce ces cet cette je tu il elle on nous vous ils
		ils elles sur sous pour par dans avec sans qui que quoi est the of and to in for with`) {
		stopwords[w] = true
	}
}

func hasLetterOrDigit(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

var (
	numberToken = regexp.MustCompile(`^#?\d+$`)
	beforeFound = regexp.MustCompile(`^(.{2,40}?)(?:\s+\d+|\s*#\d+)?\s*(?::|\s[-–—]\s)`)
	bracketTag  = regexp.MustCompile(`^\[\s*([^\]]{1,40}?)\s*\]`)
)

func newCandidate(kind RuleKind, display string, explicit bool) (candidate, bool) {
	display = strings.TrimSpace(display)
	r := Rule{kind, display}
	if !r.Valid() || !hasLetterOrDigit(display) {
		return candidate{}, false
	}
	return candidate{rule: r, key: string(kind) + "\x00" + normalize(display), explicit: explicit, words: len(strings.Fields(display))}, true
}

// candidatesOf lists the patterns a title shows.
func candidatesOf(title string) []candidate {
	words := strings.Fields(title)
	title = strings.Join(words, " ")
	var found []candidate
	add := func(kind RuleKind, display string, explicit bool) {
		if c, ok := newCandidate(kind, display, explicit); ok {
			found = append(found, c)
		}
	}
	if m := bracketTag.FindStringSubmatch(title); m != nil {
		add(RuleBracket, m[1], true)
	} else {
		if m := beforeFound.FindStringSubmatch(title); m != nil && len(strings.Fields(m[1])) <= 5 && !numberToken.MatchString(m[1]) {
			add(RuleBefore, m[1], true)
		}
		// Runs of words at the start, not ending on a little word; a title that starts with a tag has its own rule.
		for n := 2; n <= min(maxWords, len(words)); n++ {
			run := words[:n]
			if hasLetterOrDigit(run[0]) && hasLetterOrDigit(run[n-1]) && !stopwords[normalize(run[n-1])] {
				add(RuleStarts, strings.Join(run, " "), false)
			}
		}
	}

	// At the end, without the number or the question mark that may follow, and not starting on a little word.
	tail := slices.Clone(words)
	for len(tail) > 0 && (numberToken.MatchString(tail[len(tail)-1]) || !hasLetterOrDigit(tail[len(tail)-1])) {
		tail = tail[:len(tail)-1]
	}
	if len(tail) > 0 {
		tail[len(tail)-1] = strings.TrimRight(tail[len(tail)-1], "?!.…,;")
	}
	if i := lastBar(tail); i >= 0 {
		if segment := tail[i+1:]; len(segment) >= 1 && len(segment) <= 8 {
			add(RuleEnds, strings.Join(segment, " "), true)
		}
	}
	for n := 2; n <= min(maxWords, len(tail)); n++ {
		run := tail[len(tail)-n:]
		if hasLetterOrDigit(run[0]) && hasLetterOrDigit(run[n-1]) && !stopwords[normalize(run[0])] {
			add(RuleEnds, strings.Join(run, " "), false)
		}
	}
	return found
}

// lastBar returns the place of the last word that is a bar, or -1.
func lastBar(words []string) int {
	for i := len(words) - 1; i >= 0; i-- {
		if words[i] == "|" {
			return i
		}
	}
	return -1
}

// DetectGroups looks for series in the titles of a podcast and proposes a group for
// each: the patterns that start or end many titles, or come before a colon or after a bar. It never changes
// anything. The titles that existing rules already take are left out, so that
// running it again proposes only what is new.
//
// The proposals come one after the other, the most frequent first, and each counts
// only the episodes the ones before it did not take: this is what the groups will hold.
func DetectGroups(titles []string, existing []Rule) []Proposal {
	matchers := make([]func(string) bool, len(existing))
	for i, r := range existing {
		matchers[i] = r.matcher()
	}
	type entry struct {
		title string
		found []candidate
	}
	var pool []entry
	for _, title := range titles {
		if slices.ContainsFunc(matchers, func(m func(string) bool) bool { return m(title) }) {
			continue
		}
		pool = append(pool, entry{title, candidatesOf(title)})
	}

	var proposals []Proposal
	for len(proposals) < maxProposals {
		type tally struct {
			candidate
			at []int
		}
		tallies := map[string]*tally{}
		for i, e := range pool {
			seen := map[string]bool{}
			for _, c := range e.found {
				if seen[c.key] {
					continue
				}
				seen[c.key] = true
				if tallies[c.key] == nil {
					tallies[c.key] = &tally{candidate: c}
				}
				tallies[c.key].at = append(tallies[c.key].at, i)
			}
		}
		var best *tally
		for _, t := range tallies {
			if len(t.at) < MinGroupEpisodes || float64(len(t.at)) > maxShare*float64(len(titles)) {
				continue
			}
			if best == nil || betterTally(t.candidate, len(t.at), best.candidate, len(best.at)) {
				best = t
			}
		}
		if best == nil {
			break
		}
		chosen := best.candidate
		p := Proposal{Name: chosen.rule.Value, Rule: chosen.rule, Episodes: len(best.at)}
		taken := map[int]bool{}
		for _, i := range best.at {
			taken[i] = true
			if len(p.Samples) < 3 {
				p.Samples = append(p.Samples, pool[i].title)
			}
		}
		proposals = append(proposals, p)
		var rest []entry
		for i, e := range pool {
			if !taken[i] {
				rest = append(rest, e)
			}
		}
		pool = rest
	}
	slices.SortStableFunc(proposals, func(a, b Proposal) int { return cmp.Compare(b.Episodes, a.Episodes) })
	return proposals
}

// betterTally orders patterns: the most episodes, then one found by a separator, then
// the longest run of words (all the episodes that share the short run share the long one too), then the name.
func betterTally(a candidate, na int, b candidate, nb int) bool {
	if na != nb {
		return na > nb
	}
	if a.explicit != b.explicit {
		return a.explicit
	}
	if a.words != b.words {
		return a.words > b.words
	}
	return a.key < b.key
}
