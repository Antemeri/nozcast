// Package extras reads what the feeds of Podcasting 2.0 offer besides the
// audio: the chapters of an episode and its transcript. Hosts send them in
// several formats; every one is turned into the same simple lists.
package extras

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ErrUnsupported is returned for a transcript in a format that cannot be read.
var ErrUnsupported = errors.New("unsupported transcript format")

// Chapter is a part of an episode that the host named.
type Chapter struct {
	Start float64 // seconds
	Title string
	URL   string // a web page about the chapter, "" when there is none
	Image string // a picture for the chapter, "" when there is none
}

// ParseChapters reads a JSON chapters file. Chapters the host hides from the
// table of contents, those without a title and those before the start are left out.
func ParseChapters(body []byte) ([]Chapter, error) {
	var file struct {
		Chapters []struct {
			Start float64 `json:"startTime"`
			Title string  `json:"title"`
			URL   string  `json:"url"`
			Image string  `json:"img"`
			TOC   *bool   `json:"toc"`
		} `json:"chapters"`
	}
	if err := json.Unmarshal(body, &file); err != nil {
		return nil, fmt.Errorf("chapters: %w", err)
	}
	var chapters []Chapter
	for _, c := range file.Chapters {
		title := strings.TrimSpace(c.Title)
		if title == "" || c.Start < 0 || (c.TOC != nil && !*c.TOC) {
			continue
		}
		chapters = append(chapters, Chapter{Start: c.Start, Title: title, URL: webAddress(c.URL), Image: webAddress(c.Image)})
	}
	slices.SortStableFunc(chapters, func(a, b Chapter) int {
		switch {
		case a.Start < b.Start:
			return -1
		case a.Start > b.Start:
			return 1
		}
		return 0
	})
	return chapters, nil
}

// MarshalChapters encodes chapters in the Podcasting 2.0 JSON format, so that
// chapters extracted from an audio file can be kept and read the same way as
// those fetched from a host.
func MarshalChapters(chapters []Chapter) ([]byte, error) {
	type item struct {
		Start float64 `json:"startTime"`
		Title string  `json:"title"`
		URL   string  `json:"url,omitempty"`
		Image string  `json:"img,omitempty"`
	}
	list := make([]item, len(chapters))
	for i, c := range chapters {
		list[i] = item{Start: c.Start, Title: c.Title, URL: c.URL, Image: c.Image}
	}
	return json.Marshal(struct {
		Version  string `json:"version"`
		Chapters []item `json:"chapters"`
	}{Version: "1.2.0", Chapters: list})
}

// webAddress returns text when it is an http or https address, and "" otherwise:
// an address from a feed must never be a script.
func webAddress(text string) string {
	text = strings.TrimSpace(text)
	if u, err := url.Parse(text); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return text
}

// Segment is a passage of a transcript.
type Segment struct {
	Start, End float64 // seconds; -1 when the transcript gives no time
	Speaker    string  // "" when unknown
	Text       string
}

// ParseTranscript reads a transcript of the given MIME type: WebVTT, SRT, the
// JSON of Podcasting 2.0, plain text or HTML. The last two have no times.
func ParseTranscript(body []byte, mime string) ([]Segment, error) {
	text := strings.TrimPrefix(string(body), "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	switch mime {
	case "text/vtt", "application/srt":
		return parseCues(text), nil
	case "application/json":
		return parseJSONTranscript(text)
	case "text/plain":
		return paragraphs(text), nil
	case "text/html":
		return paragraphs(htmlToText(text)), nil
	}
	return nil, fmt.Errorf("%w: %s", ErrUnsupported, mime)
}

var (
	blankLine = regexp.MustCompile(`\n[ \t]*\n`)
	cueTimes  = regexp.MustCompile(`^\s*(\S+)\s*-->\s*(\S+)`)
	clock     = regexp.MustCompile(`^(?:(\d+):)?(\d{1,2}):(\d{2})(?:[.,](\d+))?$`)
	voice     = regexp.MustCompile(`<v(?:\.[^\s>]*)?\s+([^>]+)>`)
	tags      = regexp.MustCompile(`<[^>]*>`)
	spaces    = regexp.MustCompile(`\s+`)
)

// parseCues reads the blocks of WebVTT and SRT files, which only differ by what
// comes around the times.
func parseCues(text string) []Segment {
	var segments []Segment
	for _, block := range blankLine.Split(text, -1) {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		first := strings.TrimSpace(lines[0])
		if strings.HasPrefix(first, "WEBVTT") || first == "NOTE" || strings.HasPrefix(first, "NOTE ") || first == "STYLE" || first == "REGION" {
			continue
		}
		at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "-->") })
		if at < 0 {
			continue
		}
		m := cueTimes.FindStringSubmatch(lines[at])
		if m == nil {
			continue
		}
		start, ok1 := seconds(m[1])
		end, ok2 := seconds(m[2])
		if !ok1 || !ok2 {
			continue
		}
		speech := strings.Join(lines[at+1:], " ")
		s := Segment{Start: start, End: end}
		if v := voice.FindStringSubmatch(speech); v != nil {
			s.Speaker = strings.TrimSpace(v[1])
		}
		if s.Text = clean(tags.ReplaceAllString(speech, "")); s.Text != "" {
			segments = append(segments, s)
		}
	}
	return segments
}

// seconds reads "HH:MM:SS,mmm", "MM:SS.mmm" and their kin.
func seconds(text string) (float64, bool) {
	m := clock.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	hours, _ := strconv.Atoi(m[1]) // "" is 0
	minutes, _ := strconv.Atoi(m[2])
	secs, _ := strconv.Atoi(m[3])
	total := float64(hours*3600 + minutes*60 + secs)
	if m[4] != "" {
		fraction, _ := strconv.ParseFloat("0."+m[4], 64)
		total += fraction
	}
	return total, true
}

func parseJSONTranscript(text string) ([]Segment, error) {
	var file struct {
		Segments []struct {
			Speaker string   `json:"speaker"`
			Start   float64  `json:"startTime"`
			End     *float64 `json:"endTime"`
			Body    string   `json:"body"`
		} `json:"segments"`
	}
	if err := json.Unmarshal([]byte(text), &file); err != nil {
		return nil, fmt.Errorf("transcript: %w", err)
	}
	var segments []Segment
	for _, s := range file.Segments {
		body := clean(s.Body)
		if body == "" {
			continue
		}
		seg := Segment{Start: s.Start, End: -1, Speaker: strings.TrimSpace(s.Speaker), Text: body}
		if s.End != nil {
			seg.End = *s.End
		}
		segments = append(segments, seg)
	}
	return segments, nil
}

// paragraphs cuts a text at its blank lines. Without times, a paragraph is the unit.
func paragraphs(text string) []Segment {
	var segments []Segment
	for _, block := range blankLine.Split(text, -1) {
		if t := clean(block); t != "" {
			segments = append(segments, Segment{Start: -1, End: -1, Text: t})
		}
	}
	return segments
}

var (
	ignoredHTML = regexp.MustCompile(`(?is)<(head|script|style)\b.*?</(head|script|style)\s*>`)
	blockEnds   = regexp.MustCompile(`(?i)</(p|div|h[1-6]|li|tr|blockquote)\s*>|<br\s*/?>`)
)

// htmlToText keeps the text of a page, a blank line after each block.
func htmlToText(page string) string {
	page = ignoredHTML.ReplaceAllString(page, "")
	page = blockEnds.ReplaceAllString(page, "\n\n")
	return tags.ReplaceAllString(page, "")
}

// clean unescapes the entities of a text and puts it on one line.
func clean(text string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(html.UnescapeString(text), " "))
}
