package web

import (
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/store"
)

func TestFailuresAreToldInTheLanguageOfThePage(t *testing.T) {
	for _, c := range []struct{ failure, fr, en string }{
		{"unexpected HTTP status 404 Not Found", "cette adresse n'existe plus (404)", "this address no longer exists (404)"},
		{"fetch feed: unexpected HTTP status 410 Gone", "cette adresse n'existe plus (410)", "this address no longer exists (410)"},
		{"unexpected HTTP status 403 Forbidden", "l'hébergeur refuse l'accès (403)", "the host refuses access (403)"},
		{"unexpected HTTP status 429 Too Many Requests", "l'hébergeur demande d'attendre un peu (429)", "the host asks to wait a little (429)"},
		{"unexpected HTTP status 503 Service Unavailable", "l'hébergeur a un problème (503)", "the host is having trouble (503)"},
		{"unexpected HTTP status 418 I'm a teapot", "réponse inattendue de l'hébergeur (418)", "unexpected answer from the host (418)"},
		{"received text/html; charset=utf-8 instead of audio", "l'hébergeur a envoyé autre chose que de l'audio (text/html)", "the host sent something other than audio (text/html)"},
		{"received an empty file", "l'hébergeur a envoyé un fichier vide", "the host sent an empty file"},
		{"received 1200 bytes instead of 48000000", "le fichier reçu est incomplet", "the file arrived incomplete"},
		{"unexpected EOF", "la connexion a été coupée", "the connection was cut"},
		{"no data received for too long", "l'hébergeur n'envoie plus rien", "the host stopped sending data"},
		{"audio file larger than 4294967296 bytes", "le fichier est trop gros", "the file is too big"},
		{"not a valid audio URL", "l'adresse n'est pas valable", "the address is not valid"},
		{"fetch feed: not an absolute http(s) URL", "l'adresse n'est pas valable", "the address is not valid"},
		{`Get "https://radio.example.org/1.mp3": stopped after 10 redirects`, "l'adresse renvoie sans fin vers une autre", "the address keeps leading to another one"},
		{`fetch feed: Get "http://192.168.1.2/rss": address of a local network`, "l'adresse mène à un réseau local, ce qui n'est pas permis", "the address leads to a local network, which is not allowed"},
		{`fetch feed: Get "https://radio.example.org/0.xml": dial tcp: lookup radio.example.org on 192.0.2.53:53: no such host`, "l'hébergeur radio.example.org est introuvable", "the host radio.example.org cannot be found"},
		{`Get "https://radio.example.org/1.mp3": dial tcp 192.0.2.1:443: connect: connection refused`, "l'hébergeur est injoignable", "the host cannot be reached"},
		{`Get "https://radio.example.org/1.mp3": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`, "l'hébergeur ne répond pas", "the host does not answer"},
		{`Get "https://radio.example.org/1.mp3": tls: failed to verify certificate: x509: certificate has expired or is not yet valid`, "la connexion sécurisée avec l'hébergeur a échoué", "the secure connection to the host failed"},
		{"fetch feed: feed larger than 33554432 bytes", "le flux est trop gros", "the feed is too big"},
		{"read feed: Failed to detect feed type", "cette adresse ne mène pas à un flux de podcast", "this address does not lead to a podcast feed"},
		{"look up the podcast: " + directory.ErrNoFeed.Error(), "Apple Podcasts ne donne pas l'adresse du flux de ce podcast", "Apple Podcasts does not give the feed address of this podcast"},
		{"look up the podcast: " + directory.ErrUnavailable.Error() + ": status 503", "Apple Podcasts ne répond pas", "Apple Podcasts does not answer"},
		{"the feed now redirects to one without any known episode", "le flux renvoie vers un autre, où aucun épisode n'est connu", "the feed leads to another one, where no episode is known"},
		{"open /downloads/phare/1.mp3.part: permission denied", "le dossier des téléchargements ne se laisse pas utiliser (permission denied)", "the downloads folder cannot be used (permission denied)"},
		{"image: unexpected HTTP status 404 Not Found", "l'image de l'épisode manque : cette adresse n'existe plus (404)", "the picture of the episode is missing: this address no longer exists (404)"},
		{"image: not a supported image: text/html; charset=utf-8", "l'image de l'épisode manque : ce n'est pas une image (text/html)", "the picture of the episode is missing: it is not a picture (text/html)"},
		{"file missing", "fichier absent", "file missing"},
		{"file damaged or modified: 10 bytes instead of 12000", "fichier abîmé ou modifié : 10 octets au lieu de 12000", "file damaged or modified: 10 bytes instead of 12000"},
		{"something never seen", "something never seen", "something never seen"}, // better in English than not at all
		{"", "", ""},
	} {
		for lang, want := range map[string]string{"fr": c.fr, "en": c.en} {
			if got := reason(i18n.New(lang), c.failure); got != want {
				t.Errorf("%s: %q is told as %q, want %q", lang, c.failure, got, want)
			}
		}
	}
	for _, r := range reasons { // each has its message, which takes all that the expression captures
		captured := make([]any, r.failure.NumSubexp())
		for i := range captured {
			captured[i] = "x"
		}
		for _, lang := range i18n.Supported {
			if text := i18n.New(lang).T(r.key, captured...); text == r.key || strings.Contains(text, "%!") {
				t.Errorf("%s: the message of %s is %q", lang, r.failure, text)
			}
		}
	}
}

func TestPagesTellWhyADownloadOrAFeedFailed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	ctx, now := t.Context(), time.Now().UTC()
	v.check(v.lib.DB.SaveDownload(ctx, store.Download{Episode: store.Episode{ID: v.ids["Raté"]}, Status: store.DownloadFailed, LastError: "unexpected HTTP status 404 Not Found"}))
	v.check(v.lib.DB.SaveDownload(ctx, store.Download{Episode: store.Episode{ID: v.ids["Absent"]}, Status: store.DownloadPending, Attempts: 1, LastError: "received text/html instead of audio", NextAttemptAt: now.Add(time.Hour)}))
	v.check(v.lib.DB.MarkFetchFailed(ctx, 1, "fetch feed: unexpected HTTP status 503 Service Unavailable", now.Add(time.Hour), now))

	downloads := v.get("/telechargements", 200)
	has(t, downloads, "Cette adresse n'existe plus (404)", "L'hébergeur a envoyé autre chose que de l'audio (text/html). Nouvel essai", `title="L'hébergeur a un problème (503)"`)
	episode := v.get("/episodes/3", 200)
	has(t, episode, "Cette adresse n'existe plus (404)")
	podcast := v.get("/podcasts/1", 200)
	has(t, podcast, "Dernière vérification en échec : l'hébergeur a un problème (503). Nouvel essai", `title="L'hébergeur a envoyé autre chose que de l'audio (text/html)"`)
	for _, page := range []string{downloads, episode, podcast} {
		hasNot(t, page, "HTTP status", "instead of audio")
	}

	v.headers["Accept-Language"] = "en"
	has(t, v.get("/telechargements", 200), "This address no longer exists (404)")
}
