package extras

import (
	"errors"
	"reflect"
	"testing"
)

func TestParseChaptersSortsThemAndKeepsOnlyThoseToShow(t *testing.T) {
	body := `{"version":"1.2.0","title":"Épisode fictif","chapters":[
	  {"startTime": 125.5, "title": "Le grand débat", "url": "https://example.org/debat", "img": "https://example.org/debat.jpg"},
	  {"startTime": 0, "title": "Introduction"},
	  {"startTime": 60, "title": "Publicité", "toc": false},
	  {"startTime": 90, "title": "   "},
	  {"startTime": -3, "title": "Avant le début"},
	  {"startTime": 300, "title": "Conclusion", "endTime": 360}
	]}`
	got, err := ParseChapters([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	want := []Chapter{
		{Start: 0, Title: "Introduction"},
		{Start: 125.5, Title: "Le grand débat", URL: "https://example.org/debat", Image: "https://example.org/debat.jpg"},
		{Start: 300, Title: "Conclusion"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("chapters = %+v\nwant %+v", got, want)
	}
}

func TestParseChaptersRefusesWhatIsNotAChaptersFile(t *testing.T) {
	for _, body := range []string{"", "<html>404</html>", `{"chapters": "non"}`, `[1,2]`} {
		if got, err := ParseChapters([]byte(body)); err == nil {
			t.Errorf("ParseChapters(%q) = %v, want an error", body, got)
		}
	}
	if got, err := ParseChapters([]byte(`{"chapters": []}`)); err != nil || len(got) != 0 {
		t.Errorf("an empty list = %v, %v, want no chapters and no error", got, err)
	}
	// Only javascript: and the like must never become a link.
	got, err := ParseChapters([]byte(`{"chapters":[{"startTime":1,"title":"Un","url":"javascript:alert(1)","img":"data:text/html,x"}]}`))
	if err != nil || len(got) != 1 || got[0].URL != "" || got[0].Image != "" {
		t.Errorf("unsafe addresses = %+v, %v, want them dropped", got, err)
	}
}

func TestParseSRT(t *testing.T) {
	body := "\ufeff1\r\n00:00:00,600 --> 00:00:06,839\r\nBonjour à toutes et à tous,\r\nbienvenue.\r\n\r\n" +
		"2\r\n00:01:02,5 --> 01:00:03,000\r\n<i>Un</i> deuxième bloc &amp; sa suite.\r\n\r\n" +
		"3\r\n00:02:00,000 --> 00:02:01,000\r\n\r\n"
	got, err := ParseTranscript([]byte(body), "application/srt")
	if err != nil {
		t.Fatal(err)
	}
	want := []Segment{
		{Start: 0.6, End: 6.839, Text: "Bonjour à toutes et à tous, bienvenue."},
		{Start: 62.5, End: 3603, Text: "Un deuxième bloc & sa suite."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("segments = %+v\nwant %+v", got, want)
	}
}

func TestParseWebVTT(t *testing.T) {
	body := "WEBVTT - fictif\n\nNOTE un commentaire\nsur deux lignes\n\n" +
		"intro\n00:00.500 --> 00:04.000 align:start position:0%\n<v Alice>Bonjour <c.fort>à tous</c></v>\n\n" +
		"01:00:00.000 --> 01:00:02.250\n<v Bob Martin>Et moi aussi.</v>\nSuite sans voix.\n\n"
	got, err := ParseTranscript([]byte(body), "text/vtt")
	if err != nil {
		t.Fatal(err)
	}
	want := []Segment{
		{Start: 0.5, End: 4, Speaker: "Alice", Text: "Bonjour à tous"},
		{Start: 3600, End: 3602.25, Speaker: "Bob Martin", Text: "Et moi aussi. Suite sans voix."},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("segments = %+v\nwant %+v", got, want)
	}
}

func TestParseJSONTranscript(t *testing.T) {
	body := `{"version":"1.0.0","segments":[
	  {"speaker":"Alice","startTime":1.5,"endTime":3,"body":"Bonjour"},
	  {"startTime":3,"endTime":4,"body":"  "},
	  {"speaker":"Bob","startTime":4,"body":"Salut"}]}`
	got, err := ParseTranscript([]byte(body), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	want := []Segment{
		{Start: 1.5, End: 3, Speaker: "Alice", Text: "Bonjour"},
		{Start: 4, End: -1, Speaker: "Bob", Text: "Salut"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("segments = %+v\nwant %+v", got, want)
	}
}

func TestParsePlainAndHTMLTranscriptsHaveNoTimes(t *testing.T) {
	plain, err := ParseTranscript([]byte("Premier paragraphe,\nsur deux lignes.\n\n\n  Deuxième.  \n"), "text/plain")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Segment{{Start: -1, End: -1, Text: "Premier paragraphe, sur deux lignes."}, {Start: -1, End: -1, Text: "Deuxième."}}; !reflect.DeepEqual(plain, want) {
		t.Errorf("plain = %+v\nwant %+v", plain, want)
	}
	page, err := ParseTranscript([]byte(`<html><head><style>p{}</style><script>alert(1)</script></head><body><h1>Titre</h1><p>Un &eacute;pisode <b>fictif</b>.</p><p>Fin.</p></body></html>`), "text/html")
	if err != nil {
		t.Fatal(err)
	}
	if want := []Segment{{Start: -1, End: -1, Text: "Titre"}, {Start: -1, End: -1, Text: "Un épisode fictif."}, {Start: -1, End: -1, Text: "Fin."}}; !reflect.DeepEqual(page, want) {
		t.Errorf("html = %+v\nwant %+v", page, want)
	}
}

func TestParseTranscriptRefusesWhatItCannotRead(t *testing.T) {
	if _, err := ParseTranscript([]byte("%PDF-1.4"), "application/pdf"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("pdf: error = %v, want ErrUnsupported", err)
	}
	for _, mime := range []string{"text/vtt", "application/srt", "application/json", "text/plain"} {
		if got, err := ParseTranscript([]byte("   \n"), mime); err != nil || len(got) != 0 {
			t.Errorf("%s with nothing = %v, %v, want no segments and no error", mime, got, err)
		}
	}
	if _, err := ParseTranscript([]byte("pas du json"), "application/json"); err == nil {
		t.Error("broken JSON accepted")
	}
	// A malformed cue line containing "-->" must be skipped cleanly without panicking.
	got, err := ParseTranscript([]byte("WEBVTT\n\n--> 00:01:00.000\nTexte ignoré\n\n00:00:01.000 --> 00:00:02.000\nValide\n"), "text/vtt")
	if err != nil || len(got) != 1 || got[0].Text != "Valide" {
		t.Errorf("malformed cue = %+v, %v, want only the valid segment", got, err)
	}
}
