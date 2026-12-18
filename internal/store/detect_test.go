package store

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestRulesMatchTheTitlesTheyDescribe(t *testing.T) {
	tests := []struct {
		rule  Rule
		title string
		want  bool
	}{
		// a tag between brackets at the start
		{Rule{RuleBracket, "Marée"}, "[Marée] Grand coefficient", true},
		{Rule{RuleBracket, "Marée"}, "[MAREE]Grand coefficient", true}, // case, accents and spaces do not matter
		{Rule{RuleBracket, "Marée"}, "Marée haute", false},
		{Rule{RuleBracket, "Marée"}, "Grand coefficient [Marée]", false},

		// a name before a colon or a dash, with or without a number
		{Rule{RuleBefore, "Veillée"}, "Veillée : le phare", true},
		{Rule{RuleBefore, "Veillée"}, "Veillée: le phare", true},
		{Rule{RuleBefore, "Veillée"}, "VEILLÉE #12 : le phare", true},
		{Rule{RuleBefore, "Veillée"}, "Veillée 7 - le phare", true},
		{Rule{RuleBefore, "Veillée"}, "Veillée de Noël : le phare", false},
		{Rule{RuleBefore, "Veillée"}, "La Veillée : le phare", false},
		{Rule{RuleBefore, "Veillée"}, "Veillée sans fin", false},

		// words at the start
		{Rule{RuleStarts, "Libre antenne"}, "Libre antenne du 3 mars", true},
		{Rule{RuleStarts, "Libre antenne"}, "LIBRE ANTENNE", true},
		{Rule{RuleStarts, "Libre antenne"}, "Libre antenne : spécial", true}, // a no-break space is a space
		{Rule{RuleStarts, "Libre antenne"}, "Libre antennes", false},
		{Rule{RuleStarts, "Libre antenne"}, "Le libre antenne", false},

		// words at the end, after a bar or not, with or without a number
		{Rule{RuleEnds, "Phare & Friends"}, "La question | Phare & Friends", true},
		{Rule{RuleEnds, "Phare & Friends"}, "La question Phare & Friends #5", true},
		{Rule{RuleEnds, "Phare & Friends"}, "La question ? phare & friends", true},
		{Rule{RuleEnds, "Phare & Friends"}, "Phare & Friends : la question", false},
		{Rule{RuleEnds, "Phare & Friends"}, "La question Rephare & Friends", false},
	}
	for _, tt := range tests {
		if got := tt.rule.Matches(tt.title); got != tt.want {
			t.Errorf("%v.Matches(%q) = %v, want %v", tt.rule, tt.title, got, tt.want)
		}
	}
}

func TestRulesAreChecked(t *testing.T) {
	for _, bad := range []Rule{{RuleBracket, ""}, {RuleBracket, "  "}, {"regex", "x"}, {RuleStarts, strings.Repeat("a", 200)}} {
		if bad.Valid() {
			t.Errorf("%v is valid, want invalid", bad)
		}
	}
	if !(Rule{RuleBefore, "Veillée"}).Valid() {
		t.Error("a name before a colon is not valid")
	}
}

// phare returns n titles made from a pattern and distinct words, so that nothing but the pattern repeats.
func phare(n int, pattern func(word string, i int) string) []string {
	words := []string{"alpha", "bravo", "cobalt", "dune", "ecume", "falaise", "goeland", "havre", "iode", "jusant"}
	var titles []string
	for i := range n {
		titles = append(titles, pattern(words[i%len(words)]+fmt.Sprint(i), i+1))
	}
	return titles
}

// series makes a pattern with a word only.
func series(format string) func(string, int) string {
	return func(word string, _ int) string { return fmt.Sprintf(format, word) }
}

func pharesTitles() []string {
	var titles []string
	titles = append(titles, phare(6, series("Veillée : sujet %s"))...)
	titles = append(titles, "Veillée 7 : sujet kilo")
	titles = append(titles, phare(5, series("[Marée] sujet %s"))...)
	titles = append(titles, phare(5, func(word string, day int) string { return fmt.Sprintf("Libre antenne du %d mars avec %s", day, word) })...)
	titles = append(titles, phare(5, series("Pourquoi %s ? | Radio Phare & Friends"))...)
	titles = append(titles, phare(4, series("Un seul épisode sur %s"))...)
	titles = append(titles, phare(4, series("Mini : sujet %s"))...)
	return titles
}

func proposalFor(proposals []Proposal, kind RuleKind) (Proposal, bool) {
	for _, p := range proposals {
		if p.Rule.Kind == kind {
			return p, true
		}
	}
	return Proposal{}, false
}

func TestDetectGroupsFindsRepeatedPatterns(t *testing.T) {
	proposals := DetectGroups(pharesTitles(), nil)

	want := map[RuleKind]struct {
		value string
		count int
	}{
		RuleBefore:  {"Veillée", 7},
		RuleBracket: {"Marée", 5},
		RuleStarts:  {"Libre antenne", 5},
		RuleEnds:    {"Radio Phare & Friends", 5},
	}
	if len(proposals) != len(want) {
		t.Fatalf("DetectGroups() = %v, want %d proposals (patterns under 5 episodes are left out)", proposals, len(want))
	}
	for kind, w := range want {
		p, ok := proposalFor(proposals, kind)
		if !ok || p.Rule.Value != w.value || p.Episodes != w.count || p.Name != w.value {
			t.Errorf("proposal of kind %s = %+v, want %q with %d episodes", kind, p, w.value, w.count)
		}
	}
	if proposals[0].Episodes < proposals[len(proposals)-1].Episodes {
		t.Errorf("the proposals are not sorted by number of episodes: %v", proposals)
	}
}

func TestDetectedRulesMatchTheirEpisodesAndSamples(t *testing.T) {
	titles := pharesTitles()
	for _, p := range DetectGroups(titles, nil) {
		matching := 0
		for _, title := range titles {
			if p.Rule.Matches(title) {
				matching++
			}
		}
		if matching < p.Episodes {
			t.Errorf("%v matches %d titles, fewer than the %d it claims", p.Rule, matching, p.Episodes)
		}
		if len(p.Samples) == 0 || len(p.Samples) > 3 {
			t.Errorf("%v has %d samples, want 1 to 3", p.Rule, len(p.Samples))
		}
		for _, sample := range p.Samples {
			if !p.Rule.Matches(sample) {
				t.Errorf("sample %q does not match %v", sample, p.Rule)
			}
		}
	}
}

func TestDetectGroupsLeavesOutWhatGroupsAlreadyCover(t *testing.T) {
	existing := []Rule{{RuleBefore, "Veillée"}}
	proposals := DetectGroups(pharesTitles(), existing)
	if _, ok := proposalFor(proposals, RuleBefore); ok {
		t.Errorf("DetectGroups() proposes again a pattern that is already a group: %v", proposals)
	}
	if len(proposals) != 3 {
		t.Errorf("DetectGroups() = %v, want the 3 other patterns", proposals)
	}
}

func TestDetectGroupsIgnoresAPatternOfNearlyEveryEpisode(t *testing.T) {
	titles := phare(30, series("Radio Phare : sujet %s"))
	titles = append(titles, "Autre chose")
	if got := DetectGroups(titles, nil); len(got) != 0 {
		t.Errorf("DetectGroups() = %v, want nothing: a group of every episode sorts nothing", got)
	}
}

func TestDetectGroupsAlwaysAnswersTheSame(t *testing.T) {
	first := DetectGroups(pharesTitles(), nil)
	for range 5 {
		if again := DetectGroups(pharesTitles(), nil); !slices.EqualFunc(first, again, func(a, b Proposal) bool { return a.Rule == b.Rule && a.Episodes == b.Episodes }) {
			t.Fatalf("DetectGroups() answers differently: %v then %v", first, again)
		}
	}
}
