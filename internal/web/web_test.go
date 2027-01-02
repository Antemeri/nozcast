package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"image"
	_ "image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Antemeri/nozcast/internal/auth"
	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/scheduler"
	"github.com/Antemeri/nozcast/internal/store"
)

const password = "un mot de passe long"

// visitor is a browser on the interface, with podcast 1 "Pod <b>" (episodes
// "Archivé", "Absent", "Raté" from the newest) and podcast 2 "Dort", not subscribed.
type visitor struct {
	t       *testing.T
	h       http.Handler
	lib     *library.Library
	dir     *fakeDirectory
	cookies map[string]*http.Cookie
	headers map[string]string
	remote  string
	ids     map[string]int64 // episodes by title
	people  *auth.Service
}

func newVisitor(t *testing.T) *visitor {
	t.Helper()
	t.Parallel() // the passwords are slow to check, on purpose
	v := &visitor{t: t, cookies: map[string]*http.Cookie{}, headers: map[string]string{"Accept-Language": "fr"}, remote: "192.168.1.20:5000", ids: map[string]int64{}}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	v.check(err)
	t.Cleanup(func() { db.Close() })
	root := t.TempDir()
	files := downloads.New(root)
	v.check(files.Mark())
	log := slog.New(slog.NewTextHandler(t.Output(), nil))
	v.dir = newFakeDirectory(t)
	find := directory.NewAt("test", v.dir.srv.URL)
	v.lib = library.New(db, files, scheduler.New(db, files, log, "test", time.Hour).WithClient(feeds.NewClient("test")).WithDirectory(find), library.Options{PublicURL: "https://noz.example", ThumbDir: t.TempDir()}).WithLocalClients()
	t.Cleanup(v.lib.Close)
	v.people = auth.New(db)
	v.h = NewHandler(v.lib, v.people, find, log, "1.2.3")

	day := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	res, err := db.SavePodcast(t.Context(), store.Podcast{FeedURL: "u1", Title: "Pod <b>", Description: "<p>Bon</p>"}, []store.Episode{
		{Identity: "a", Title: "Archivé", Description: `<p onclick="x()">Notes<script>alert(1)</script></p>`, PublishedAt: day, DurationSeconds: 3900, EnclosureURL: "a"},
		{Identity: "b", Title: "Absent", PublishedAt: day.AddDate(0, 0, -1), EnclosureURL: "b"},
		{Identity: "c", Title: "Raté", PublishedAt: day.AddDate(0, 0, -2), EnclosureURL: "c"},
	}, day)
	v.check(err)
	_, err = db.EnsureSlug(t.Context(), res.PodcastID, "pod")
	v.check(err)
	_, err = db.AddUnsubscribed(t.Context(), store.Podcast{FeedURL: "u2", Title: "Dort"}, day)
	v.check(err)
	eps, err := db.ListEpisodes(t.Context(), res.PodcastID)
	v.check(err)
	for _, e := range eps {
		v.ids[e.Title] = e.ID
	}
	v.check(os.MkdirAll(filepath.Join(root, "pod"), 0o755))
	v.check(os.WriteFile(filepath.Join(root, "pod", "a.mp3"), []byte("0123456789"), 0o644))
	v.check(db.SaveDownload(t.Context(), store.Download{Episode: store.Episode{ID: v.ids["Archivé"]}, Status: store.DownloadDone, BasePath: "pod/a", AudioPath: "pod/a.mp3", Size: 10}))
	v.check(db.SaveDownload(t.Context(), store.Download{Episode: store.Episode{ID: v.ids["Raté"]}, Status: store.DownloadFailed, LastError: "boum"}))
	return v
}

func (v *visitor) check(err error) {
	v.t.Helper()
	if err != nil {
		v.t.Fatal(err)
	}
}

func (v *visitor) send(r *http.Request) *httptest.ResponseRecorder {
	v.t.Helper()
	r.RemoteAddr = v.remote
	for k, value := range v.headers {
		r.Header.Set(k, value)
	}
	for _, c := range v.cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	v.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(v.cookies, c.Name)
		} else {
			v.cookies[c.Name] = c
		}
	}
	return w
}

// get returns a page, which must have the given status.
func (v *visitor) get(path string, status int) string {
	v.t.Helper()
	w := v.send(httptest.NewRequest("GET", path, nil))
	if w.Code != status {
		v.t.Fatalf("GET %s = %d %s, want %d", path, w.Code, w.Body, status)
	}
	return w.Body.String()
}

// post sends a form and returns the status and either where it redirects or the page.
func (v *visitor) post(path string, form url.Values, from string) (int, string) {
	v.t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Referer", "http://example.com"+from)
	w := v.send(r)
	if to := w.Header().Get("Location"); to != "" {
		return w.Code, to
	}
	return w.Code, w.Body.String()
}

// do sends a form from a page and returns the page that follows.
func (v *visitor) do(path string, form url.Values, from string) string {
	v.t.Helper()
	status, to := v.post(path, form, from)
	if status != http.StatusSeeOther || to != from {
		v.t.Fatalf("POST %s = %d %s, want to come back to %s", path, status, to, from)
	}
	return v.get(from, 200)
}

func (v *visitor) signUp() {
	v.t.Helper()
	status, to := v.post("/bienvenue", url.Values{"nom": {"alice"}, "mot_de_passe": {password}, "confirmation": {password}}, "/bienvenue")
	if status != http.StatusSeeOther || to != "/" {
		v.t.Fatalf("sign up = %d %s", status, to)
	}
}

// addMember creates a member of the household, who has not logged in yet.
func (v *visitor) addMember(name string) {
	v.t.Helper()
	_, err := v.people.CreateUser(v.t.Context(), name, password, false)
	v.check(err)
}

// logInAs leaves the current session and opens that of another account.
func (v *visitor) logInAs(name string) {
	v.t.Helper()
	v.post("/deconnexion", nil, "/")
	status, to := v.post("/connexion", url.Values{"nom": {name}, "mot_de_passe": {password}}, "/connexion")
	if status != http.StatusSeeOther || to != "/" {
		v.t.Fatalf("login as %s = %d %s", name, status, to)
	}
}

// asFirst is a context that acts for the first account, the one signUp creates.
func (v *visitor) asFirst() context.Context { return store.WithUser(v.t.Context(), 1) }

func has(t *testing.T, page string, wanted ...string) {
	t.Helper()
	for _, text := range wanted {
		if !strings.Contains(page, text) && !strings.Contains(html.UnescapeString(page), text) {
			t.Errorf("the page does not have %q:\n%s", text, page[max(strings.Index(page, "<body"), 0):])
		}
	}
}

func hasNot(t *testing.T, page string, unwanted ...string) {
	t.Helper()
	for _, text := range unwanted {
		if strings.Contains(page, text) {
			t.Errorf("the page has %q", text)
		}
	}
}

func TestNothingIsShownBeforeLogin(t *testing.T) {
	v := newVisitor(t)
	for _, path := range []string{"/", "/bibliotheque", "/podcasts/1", "/episodes/1", "/telechargements", "/reglages", "/nimporte", "/chercher?q=pod&annuaire=1", "/annuaire/image?u=x"} {
		w := v.send(httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/connexion" || strings.Contains(w.Body.String(), "Pod") {
			t.Errorf("GET %s = %d %q", path, w.Code, w.Header().Get("Location"))
		}
	}
	for _, path := range []string{"/podcasts/ajouter", "/file", "/podcasts/1/desabonner", "/podcasts/1/modifier/details", "/podcasts/1/tout-telecharger", "/reglages/jetons", "/reglages/apercus/nettoyer", "/telechargements/reessayer"} {
		if status, to := v.post(path, url.Values{}, "/"); status != http.StatusSeeOther || to != "/connexion" {
			t.Errorf("POST %s = %d %q", path, status, to)
		}
	}
	v.headers["HX-Request"] = "true"
	if w := v.send(httptest.NewRequest("GET", "/telechargements", nil)); w.Header().Get("HX-Redirect") != "/connexion" {
		t.Errorf("htmx request: headers = %v", w.Header())
	}
}

func TestFirstAccountOnlyFromTheLocalNetwork(t *testing.T) {
	v := newVisitor(t)
	form := url.Values{"nom": {"x"}, "mot_de_passe": {password}, "confirmation": {password}}
	v.remote = "203.0.113.9:1"
	hasNot(t, v.get("/bienvenue", 200), "<form")
	if status, page := v.post("/bienvenue", form, "/"); status != http.StatusBadRequest {
		t.Errorf("from the Internet = %d %s", status, page)
	}
	v.remote, v.headers["X-Forwarded-For"] = "172.18.0.2:1", "192.168.1.5" // a proxy may be open to the world
	hasNot(t, v.get("/bienvenue", 200), "<form")
	if status, _ := v.post("/bienvenue", form, "/"); status != http.StatusBadRequest {
		t.Errorf("through a proxy = %d", status)
	}

	delete(v.headers, "X-Forwarded-For")
	v.remote = "192.168.1.20:1"
	_, page := v.post("/bienvenue", url.Values{"nom": {"x"}, "mot_de_passe": {password}, "confirmation": {"autre"}}, "/")
	has(t, page, "sont différents", `value="x"`)
	_, page = v.post("/bienvenue", url.Values{"nom": {"x"}, "mot_de_passe": {"court"}, "confirmation": {"court"}}, "/")
	has(t, page, "au moins 10 caractères")
	v.signUp()
	has(t, v.get("/", 200), "alice")
	if status, to := v.post("/bienvenue", form, "/"); status != http.StatusSeeOther || to != "/connexion" {
		t.Errorf("second account = %d %s", status, to)
	}
}

func TestLoginAndLogout(t *testing.T) {
	v := newVisitor(t)
	if w := v.send(httptest.NewRequest("GET", "/connexion", nil)); w.Header().Get("Location") != "/bienvenue" {
		t.Errorf("without account: %v", w.Header())
	}
	v.signUp()
	if status, to := v.post("/deconnexion", nil, "/"); status != http.StatusSeeOther || to != "/connexion" {
		t.Errorf("logout = %d %s", status, to)
	}
	v.send(httptest.NewRequest("GET", "/", nil))
	_, page := v.post("/connexion", url.Values{"nom": {"alice"}, "mot_de_passe": {"faux"}}, "/connexion")
	has(t, page, "Nom ou mot de passe incorrect", `value="alice"`)
	if status, to := v.post("/connexion", url.Values{"nom": {"alice"}, "mot_de_passe": {password}}, "/connexion"); status != http.StatusSeeOther || to != "/" {
		t.Errorf("login = %d %s", status, to)
	}
	has(t, v.get("/", 200), "alice")
}

func TestPages(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	id := v.ids["Archivé"]
	for path, wanted := range map[string][]string{
		"/":                                      {"Nouveaux épisodes", "Archivé", "data-volume", `data-do="mute"`, "Pod &lt;b&gt;", fmt.Sprintf(`data-play="%d"`, id), "1 h 05"},
		"/bibliotheque":                          {"Pod &lt;b&gt;", "1 épisode à écouter", "Pas abonné", "Dort", "/podcasts/2/abonner", "S'abonner"},
		"/podcasts/1":                            {"Archivé", "Absent", "Raté", "3 épisodes", "Téléchargement automatique", "Se désabonner", "Réglages", "<span>Écouter</span>"},
		"/podcasts/1?filtre=telecharges":         {"Archivé"},
		"/podcasts/1?q=rate":                     {"Raté", `value="rate"`},
		"/podcasts/2":                            {"Dort", "Pas abonné", "Pas encore d'épisodes", "S'abonner"},
		fmt.Sprint("/episodes/", id):             {"Archivé", "<p>Notes</p>", "pod/a.mp3", "Ajouter à la file"},
		"/chercher?q=pod":                        {"/podcasts/1"},
		"/chercher?q=archive":                    {"1 épisode", "Archivé"},
		"/chercher?q=zzz":                        {"Nouveaux podcasts", "Recherche dans l'annuaire"},
		"/chercher":                              {"Chercher"},
		"/chercher?q=z":                          {"Aucun résultat", "au moins deux lettres"},
		"/file":                                  {"La file est vide"},
		"/telechargements":                       {"1 épisode téléchargé", "En erreur", "Boum"},
		"/reglages":                              {"Jetons d'API", "1.2.3"},
		"/podcasts/ajouter":                      {"Adresse du podcast", "Apple Podcasts", "OPML"},
		"/podcasts/1/modifier":                   {"Titre", "Auteur", "Adresse du flux RSS", "Flux RSS pour une autre appli", "https://noz.example/rss/", "pcast:https://noz.example/rss/"},
		"/podcasts/1/modifier?onglet=couverture": {"Téléverser une image", "Pochette"},
		"/podcasts/1/modifier?onglet=programmation": {"Téléchargement automatique", "Toutes les heures", "Nouveaux épisodes téléchargés par vérification"},
		"/podcasts/1?filtre=inconnu":                {"Archivé"},
		"/podcasts/1?filtre=non-ecoutes":            {"Archivé"},
	} {
		page := v.get(path, 200)
		has(t, page, wanted...)
		hasNot(t, page, "<script>", "onclick", "<b>", "ZgotmplZ", "style=")
	}
	hasNot(t, v.get("/podcasts/1?filtre=telecharges", 200), "Raté")
	has(t, v.get("/nimporte", 404), "n'existe pas")
	v.get("/podcasts/99", 404)
	v.get("/episodes/99", 404)
	v.get("/podcasts/x", 404)
}

func TestLongListsComeInParts(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	var eps []store.Episode
	for i := range perPage + 5 {
		eps = append(eps, store.Episode{Identity: fmt.Sprint(i), Title: fmt.Sprintf("Long %03d", i), EnclosureURL: "x"})
	}
	res, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "u3", Title: "Long"}, eps, time.Now())
	v.check(err)
	path := fmt.Sprint("/podcasts/", res.PodcastID)
	page := v.get(path, 200)
	if n := strings.Count(page, `<li class="row`); n != perPage {
		t.Errorf("first part: %d rows", n)
	}
	has(t, page, `hx-get="`+path+`?page=2"`)
	page = v.get(path+"?page=2", 200)
	if n := strings.Count(page, `<li class="row`); n != 5 || strings.Contains(page, "page=3") {
		t.Errorf("second part: %d rows", n)
	}
}

func TestQueueActions(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	a, b := fmt.Sprint(v.ids["Archivé"]), fmt.Sprint(v.ids["Absent"])
	do := func(action, id string) string {
		return v.do("/file", url.Values{"action": {action}, "episode": {id}}, "/file")
	}
	order := func(page string) string {
		var got []string
		for _, m := range regexp.MustCompile(`class="row-title"[^>]*>([^<]*)`).FindAllStringSubmatch(page, -1) {
			got = append(got, m[1])
		}
		return strings.Join(got, ",")
	}
	has(t, do("ajouter", a), "Ajouté à la file", "Archivé")
	for _, step := range []struct{ action, id, want string }{
		{"ajouter", b, "Archivé,Absent"}, {"monter", b, "Absent,Archivé"}, {"monter", b, "Absent,Archivé"},
		{"descendre", b, "Archivé,Absent"}, {"ensuite", b, "Absent,Archivé"}, {"retirer", b, "Archivé"},
	} {
		if got := order(do(step.action, step.id)); got != step.want {
			t.Errorf("%s: queue = %s, want %s", step.action, got, step.want)
		}
	}
	has(t, do("brûler", a), "n'existe pas")
}

// A row that is dragged says which one it was dropped above.
func TestARowOfTheQueueIsDroppedElsewhere(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	a, b, c := v.ids["Archivé"], v.ids["Absent"], v.ids["Raté"]
	v.check(v.lib.DB.ReplaceQueue(v.asFirst(), []int64{a, b, c}))
	order := func() (got []int64) {
		t.Helper()
		views, _, err := v.lib.Episodes(v.asFirst(), store.EpisodeFilter{Queued: true})
		v.check(err)
		for _, e := range views {
			got = append(got, e.Episode.ID)
		}
		return got
	}
	drop := func(id, before string) string {
		return v.do("/file", url.Values{"action": {"deplacer"}, "episode": {id}, "avant": {before}}, "/file")
	}
	drop(fmt.Sprint(c), fmt.Sprint(a))
	if got, want := order(), []int64{c, a, b}; !slices.Equal(got, want) {
		t.Errorf("dropped at the top: %v, want %v", got, want)
	}
	drop(fmt.Sprint(c), "")
	if got, want := order(), []int64{a, b, c}; !slices.Equal(got, want) {
		t.Errorf("dropped at the bottom: %v, want %v", got, want)
	}
	has(t, drop(fmt.Sprint(c), "x"), "n'existe pas")
	if got, want := order(), []int64{a, b, c}; !slices.Equal(got, want) {
		t.Errorf("after a wrong request: %v, want %v", got, want)
	}
}

func TestTheQueueIsEmptied(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.check(v.lib.DB.ReplaceQueue(v.asFirst(), []int64{v.ids["Archivé"], v.ids["Absent"]}))
	page := v.get("/file", 200)
	has(t, page, `value="vider"`, "hx-confirm=", "Vider la file")
	has(t, v.do("/file", url.Values{"action": {"vider"}}, "/file"), "File d'attente vidée", "La file est vide")
	hasNot(t, v.get("/file", 200), `value="vider"`)
	has(t, v.get(fmt.Sprint("/episodes/", v.ids["Archivé"]), 200), "Ajouter à la file") // the episodes themselves are still there
}

func TestTheQueueSaysHowLongItLasts(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	add := func(title string, seconds int) int64 {
		t.Helper()
		res, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "u-" + title, Title: title}, []store.Episode{{Identity: title, Title: title, DurationSeconds: seconds, EnclosureURL: "x"}}, time.Now())
		v.check(err)
		return res.AddedIDs[0]
	}
	hour, half, unknown := add("Heure", 3600), add("Demie", 1800), add("Inconnu", 0)
	v.check(v.lib.DB.ReplaceQueue(v.asFirst(), []int64{hour}))
	has(t, v.get("/file", 200), "1 épisode, 1 h 00 à écouter")
	// What was already heard is not to be listened to again.
	_, err := v.lib.DB.SaveListening(v.asFirst(), store.Listening{EpisodeID: hour, Position: 600, Duration: 3600, UpdatedAt: time.Now()})
	v.check(err)
	v.check(v.lib.DB.ReplaceQueue(v.asFirst(), []int64{hour, half}))
	has(t, v.get("/file", 200), "2 épisodes, 1 h 20 à écouter")
	// One that is over is listened to again from its start.
	_, err = v.lib.DB.SaveListening(v.asFirst(), store.Listening{EpisodeID: hour, Position: 3500, Duration: 3600, Played: true, UpdatedAt: time.Now()})
	v.check(err)
	v.check(v.lib.DB.ReplaceQueue(v.asFirst(), []int64{hour}))
	has(t, v.get("/file", 200), "1 épisode, 1 h 00 à écouter")
	_, err = v.lib.DB.SaveListening(v.asFirst(), store.Listening{EpisodeID: hour, Position: 600, Duration: 3600, UpdatedAt: time.Now()})
	v.check(err)
	// The feed does not always tell how long an episode is.
	v.check(v.lib.DB.ReplaceQueue(v.asFirst(), []int64{hour, half, unknown}))
	has(t, v.get("/file", 200), "3 épisodes, au moins 1 h 20 à écouter")
	v.check(v.lib.DB.ReplaceQueue(v.asFirst(), []int64{unknown}))
	page := v.get("/file", 200)
	has(t, page, "1 épisode")
	hasNot(t, page, "à écouter")
}

func TestEpisodeActions(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	page := fmt.Sprint("/episodes/", v.ids["Archivé"])
	has(t, v.do(page+"/ecoute", url.Values{"ecoute": {"oui"}}, page), "Marquer comme non écouté")
	has(t, v.do(page+"/ecoute", url.Values{"ecoute": {"non"}}, page), "Marquer comme écouté")

	has(t, v.do(fmt.Sprintf("/episodes/%d/telecharger", v.ids["Absent"]), nil, "/podcasts/1"), "« Absent » va être téléchargé")
	has(t, v.do("/telechargements/reessayer", nil, "/telechargements"), "1 téléchargement relancé", "Prochains téléchargements", "Raté")
	v.check(v.lib.DB.SaveDownload(t.Context(), store.Download{Episode: store.Episode{ID: v.ids["Absent"]}, Status: store.DownloadPending, Attempts: 1, LastError: "403 Forbidden", NextAttemptAt: time.Now()}))
	has(t, v.get("/podcasts/1", 200), "Échec, nouvel essai aujourd'hui", "403 Forbidden")
	has(t, v.do("/podcasts/1/desabonner", nil, "/podcasts/1"), "Vous n'êtes plus abonné", "Pas abonné")
	has(t, v.do(fmt.Sprintf("/episodes/%d/telecharger", v.ids["Absent"]), nil, "/podcasts/1"), "Abonnez-vous d'abord")
	has(t, v.do("/podcasts/1/verifier", nil, "/podcasts/1"), "Abonnez-vous d'abord")
}

func TestFollowPodcasts(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	feeds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/feed" {
			io.WriteString(w, `<rss version="2.0"><channel><title>Neuf</title><item><title>E</title><guid>g</guid><enclosure url="https://h/1.mp3" type="audio/mpeg"/></item></channel></rss>`)
		} else {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(feeds.Close)
	_, page := v.post("/podcasts/ajouter", url.Values{"adresse": {"rien"}}, "/podcasts/ajouter")
	has(t, page, "doit commencer par http", `value="rien"`)
	_, page = v.post("/podcasts/ajouter", url.Values{"adresse": {feeds.URL + "/non"}}, "/podcasts/ajouter")
	has(t, page, "pas pu être lu", "404")
	status, to := v.post("/podcasts/ajouter", url.Values{"adresse": {feeds.URL + "/feed"}}, "/podcasts/ajouter")
	if status != http.StatusSeeOther || to != "/podcasts/3" {
		t.Fatalf("add = %d %s", status, to)
	}
	page = v.get(to, 200)
	has(t, page, "Neuf", "Vous êtes abonné", "1 épisode dans le flux", "Téléchargement automatique")
	has(t, v.do("/podcasts/3/verifier", nil, to), "rien de nouveau")
	has(t, v.do("/podcasts/2/abonner", nil, "/bibliotheque"), "pas pu être lu") // "u2" is not an address
	if _, to := v.post("/podcasts/ajouter", url.Values{"adresse": {feeds.URL + "/feed"}}, "/podcasts/ajouter"); to != "/podcasts/3" {
		t.Errorf("adding again = %s, want the same podcast", to)
	}
	has(t, v.get("/podcasts/3", 200), "Vous êtes déjà abonné")

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("fichier", "a.opml")
	v.check(err)
	io.WriteString(part, `<opml version="2.0"><body><outline type="rss" text="Importé" xmlUrl="https://i.example/rss"/></body></opml>`)
	v.check(form.Close())
	r := httptest.NewRequest("POST", "/podcasts/importer", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	v.send(r)
	has(t, v.get("/bibliotheque", 200), "1 podcast ajouté sans abonnement", "Importé", "Pas abonné")
	has(t, v.do("/podcasts/importer", nil, "/podcasts/ajouter"), "Choisissez d'abord")
}

func TestLocalFeedAddressCanBeRenewed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	address := regexp.MustCompile(`value="(https://noz.example/rss/[^"]*)"`)
	before := address.FindStringSubmatch(v.get("/podcasts/1/modifier", 200))
	after := address.FindStringSubmatch(v.do("/podcasts/1/nouvelle-adresse", nil, "/podcasts/1/modifier"))
	if before == nil || after == nil || before[1] == after[1] {
		t.Errorf("addresses: %v, then %v", before, after)
	}
}

func TestSettings(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	status, page := v.post("/reglages/jetons", url.Values{"nom": {"Pixel"}}, "/reglages")
	if status != 200 || !regexp.MustCompile(`value="noz_[A-Z0-9]{20,}"`).MatchString(page) {
		t.Errorf("new token = %d %s", status, page)
	}
	page = v.get("/reglages", 200)
	has(t, page, "Pixel", "Jamais utilisé")
	hasNot(t, page, "noz_")
	hasNot(t, v.do("/reglages/jetons/1/revoquer", nil, "/reglages"), "<strong>Pixel")

	change := func(current, next, again string) string {
		return v.do("/reglages/mot-de-passe", url.Values{"actuel": {current}, "nouveau": {next}, "confirmation": {again}}, "/reglages")
	}
	has(t, change("faux", "un autre mot de passe", "un autre mot de passe"), "actuel est incorrect")
	has(t, change(password, "un autre mot de passe", "différent"), "sont différents")
	has(t, change(password, "un autre mot de passe", "un autre mot de passe"), "Mot de passe changé")
}

func TestPlayerOffersTheLastEpisode(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	hasNot(t, v.get("/reglages", 200), "data-play=")
	_, err := v.lib.SaveProgress(v.asFirst(), store.Listening{EpisodeID: v.ids["Archivé"], Position: 600, Duration: 3600})
	v.check(err)
	has(t, v.get("/reglages", 200), `data-position="600.0"`)
	has(t, v.get("/", 200), "Reprendre", "50 min restantes")
}

// In the row of episodes to resume, the cover plays and the title only opens the page of the episode.
func TestResumeTitleOpensTheEpisode(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	id := v.ids["Archivé"]
	_, err := v.lib.SaveProgress(v.asFirst(), store.Listening{EpisodeID: id, Position: 600, Duration: 3600})
	v.check(err)
	_, row, _ := strings.Cut(v.get("/", 200), `<ul class="cards">`)
	row, _, _ = strings.Cut(row, "</ul>")
	has(t, row, fmt.Sprintf(`<a class="card-title" href="/episodes/%d">Archivé</a>`, id))
	button := regexp.MustCompile(`(?s)<button[^>]*data-play="\d+".*?</button>`).FindString(row)
	has(t, button, fmt.Sprintf(`data-play="%d"`, id), "Reprendre Archivé")
	hasNot(t, button, "href=")
}

func TestStaticFilesAndHeaders(t *testing.T) {
	v := newVisitor(t)
	page := v.send(httptest.NewRequest("GET", "/bienvenue", nil))
	if csp := page.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe") {
		t.Errorf("CSP = %q", csp)
	}
	css := regexp.MustCompile(`href="(/static/[^"]*app.css)"`).FindStringSubmatch(page.Body.String())
	if css == nil {
		t.Fatal("no stylesheet")
	}
	for _, file := range []string{"app.css", "app.js", "htmx.min.js", "icons.svg", "icon-512.png", "figtree-latin-wght-normal.woff2"} {
		w := v.send(httptest.NewRequest("GET", strings.Replace(css[1], "app.css", file, 1), nil))
		if w.Code != 200 || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || w.Header().Get("Content-Type") == "" {
			t.Errorf("%s = %d %v", file, w.Code, w.Header())
		}
	}
	has(t, "<body"+v.get("/manifest.webmanifest", 200), `"name":"Nozcast"`)
}

// The logo is the face of the app: in the menu, on the doors, in the tab and
// on the home screen of a phone.
func TestTheLogoIsEverywhere(t *testing.T) {
	v := newVisitor(t)
	mark := regexp.MustCompile(`<img class="brand-mark" src="(/static/[^"]*logo\.svg)"`)
	favicon := regexp.MustCompile(`<link rel="icon" href="(/static/[^"]*logo\.svg)"`)

	door := v.get("/bienvenue", 200)
	has(t, door, "Nozcast")
	if mark.FindStringSubmatch(door) == nil {
		t.Errorf("no logo on the welcome page:\n%s", door)
	}
	v.signUp()
	home := v.get("/", 200)
	found := mark.FindStringSubmatch(home)
	if found == nil {
		t.Fatalf("no logo in the menu:\n%s", home)
	}
	if favicon.FindStringSubmatch(home) == nil {
		t.Errorf("the tab does not show the logo:\n%s", home[:strings.Index(home, "<body")])
	}
	v.post("/deconnexion", nil, "/")
	if mark.FindStringSubmatch(v.get("/connexion", 200)) == nil {
		t.Error("no logo on the login page")
	}

	svg := v.send(httptest.NewRequest("GET", found[1], nil))
	if svg.Code != 200 || svg.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("logo = %d %v", svg.Code, svg.Header())
	}
	has(t, svg.Body.String(), "#E58B64", "#A9BC8E") // the terracotta moon and the sage waves

	// What a phone installs: every icon of the manifest exists, at the size it says.
	var manifest struct {
		Icons []struct{ Src, Sizes, Type, Purpose string }
	}
	if err := json.Unmarshal([]byte(v.get("/manifest.webmanifest", 200)), &manifest); err != nil {
		t.Fatal(err)
	}
	sizes := map[string]bool{}
	for _, icon := range manifest.Icons {
		w := v.send(httptest.NewRequest("GET", icon.Src, nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != icon.Type {
			t.Errorf("icon %s = %d %v, the manifest says %s", icon.Src, w.Code, w.Header().Get("Content-Type"), icon.Type)
			continue
		}
		if icon.Type != "image/png" {
			continue
		}
		cfg, _, err := image.DecodeConfig(w.Body)
		if err != nil {
			t.Errorf("icon %s: %v", icon.Src, err)
			continue
		}
		if got := fmt.Sprintf("%dx%d", cfg.Width, cfg.Height); got != icon.Sizes {
			t.Errorf("icon %s is %s, the manifest says %s", icon.Src, got, icon.Sizes)
		}
		sizes[icon.Sizes] = true
	}
	if !sizes["192x192"] || !sizes["512x512"] {
		t.Errorf("a phone needs a 192 and a 512 icon, the manifest has %v", sizes)
	}
}

// Every icon used by a template must be in the sprite.
func TestIconsExist(t *testing.T) {
	sprite, err := staticFiles.ReadFile("static/icons.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, pattern := range []string{"templates/*.html", "templates/shared/*.html"} {
		names, _ := filepath.Glob(pattern)
		for _, name := range names {
			b, _ := os.ReadFile(name)
			for _, m := range regexp.MustCompile(`\{\{icon "([^"]*)"\}\}`).FindAllSubmatch(b, -1) {
				if !bytes.Contains(sprite, fmt.Appendf(nil, `id="%s"`, m[1])) {
					t.Errorf("%s uses unknown icon %s", name, m[1])
				}
			}
		}
	}
}

// streamed adds podcast "Direct", whose episodes ("Frais", "Vieux") were not downloaded
// but have an address, and returns their IDs by title.
func (v *visitor) streamed() map[string]int64 {
	v.t.Helper()
	day := time.Date(2026, 12, 17, 5, 0, 0, 0, time.UTC)
	res, err := v.lib.DB.SavePodcast(v.t.Context(), store.Podcast{FeedURL: "u3", Title: "Direct", ImageURL: "https://h.example/direct.jpg"}, []store.Episode{
		{Identity: "f", Title: "Frais", PublishedAt: day, DurationSeconds: 600, EnclosureURL: "https://h.example/frais.mp3"},
		{Identity: "v", Title: "Vieux", PublishedAt: day.AddDate(-1, 0, 0), DurationSeconds: 600, EnclosureURL: "https://h.example/vieux.mp3"},
	}, day)
	v.check(err)
	eps, err := v.lib.DB.ListEpisodes(v.t.Context(), res.PodcastID)
	v.check(err)
	ids := map[string]int64{}
	for _, e := range eps {
		ids[e.Title] = e.ID
	}
	v.check(v.lib.DB.QueueDownloads(v.t.Context(), ids["Frais"])) // asked for, not downloaded yet
	return ids
}

func TestEpisodesThatAreNotDownloadedCanBePlayed(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	ids := v.streamed()
	frais, vieux := ids["Frais"], ids["Vieux"]

	// "Vieux" is not asked for: it is played from its host, or downloaded on demand.
	page := v.get(fmt.Sprint("/episodes/", vieux), 200)
	has(t, page, fmt.Sprintf(`data-play="%d"`, vieux), `data-downloaded="false"`, "<span>Écouter</span>", "Écoute en streaming", "Rien n'est gardé", "Télécharger cet épisode", "Ajouter à la file")
	hasNot(t, page, "Votre copie")
	// "Frais" will be downloaded, which streaming does not stop.
	has(t, v.get(fmt.Sprint("/episodes/", frais), 200), fmt.Sprintf(`data-play="%d"`, frais), "en attendant la fin du téléchargement")
	// A downloaded episode is not a stream, and what has no address cannot be played at all.
	page = v.get(fmt.Sprint("/episodes/", v.ids["Archivé"]), 200)
	has(t, page, `data-downloaded="true"`, "Votre copie")
	hasNot(t, page, "Écoute en streaming")
	page = v.get(fmt.Sprint("/episodes/", v.ids["Absent"]), 200)
	has(t, page, "Télécharger cet épisode")
	hasNot(t, page, "data-play=", "Écoute en streaming")

	// The list offers to play every episode that can be, and to download those that are not.
	list := v.get("/podcasts/3", 200)
	if n := strings.Count(list, `class="play"`); n != 2 {
		t.Errorf("podcast page has %d play buttons, want 2", n)
	}
	has(t, list, "Télécharger Vieux", "Ajouter à la file d'attente")
	hasNot(t, list, "Télécharger Frais") // it is on its way
	if n := strings.Count(v.get("/podcasts/1", 200), `class="play"`); n != 1 {
		t.Errorf("podcast 1 has %d play buttons, want 1: the others have no address", n)
	}

	// The queue plays them too.
	has(t, v.do("/file", url.Values{"action": {"ajouter"}, "episode": {fmt.Sprint(vieux)}}, "/file"), fmt.Sprintf(`data-play="%d"`, vieux))
}

func TestWhatWasStartedIsOfferedWhateverItsState(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	vieux := v.streamed()["Vieux"]
	_, err := v.lib.SaveProgress(v.asFirst(), store.Listening{EpisodeID: vieux, Position: 120, Duration: 600})
	v.check(err)
	has(t, v.get("/", 200), "Vieux", "8 min restantes")
	has(t, v.get("/reglages", 200), fmt.Sprintf(`data-play="%d"`, vieux)) // the player resumes it
	has(t, v.get("/podcasts/3", 200), "Reprendre")
}

func TestEveryPodcastAsksForItsCover(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.streamed()
	// "Dort" has no folder on the disk: its cover, if its feed names one, comes from its host.
	has(t, v.get("/bibliotheque", 200), "/api/v1/podcasts/2/cover?size=small", "/api/v1/podcasts/3/cover?size=small")
	has(t, v.get("/podcasts/3", 200), "/api/v1/episodes/", "/image?size=small")
}

func TestSubscribingFromThePodcastPage(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	// The page of a podcast that is not subscribed offers to subscribe, and nothing that needs a subscription.
	page := v.get("/podcasts/2", 200)
	has(t, page, "S'abonner", "/podcasts/2/abonner")
	hasNot(t, page, "Se désabonner", "Vérifier le flux", "Tout télécharger")
	page = v.get("/podcasts/1", 200)
	has(t, page, "Se désabonner", "Vérifier le flux")
	hasNot(t, page, "/podcasts/1/abonner")
}

func TestPodcastSettingsPage(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	edit := "/podcasts/1/modifier?onglet=programmation"
	save := func(mode, max, every string) string {
		return v.do("/podcasts/1/modifier/programmation", url.Values{"mode": {mode}, "max": {max}, "frequence": {every}}, edit)
	}
	has(t, save("manual", "5", "360"), "Réglages enregistrés")
	p, err := v.lib.DB.GetPodcast(t.Context(), 1)
	v.check(err)
	if p.DownloadMode != store.ModeManual || p.MaxNewPerCheck != 5 || p.CheckEvery != 6*time.Hour {
		t.Errorf("podcast = %+v, want manual, 5 per check, every 6 hours", p)
	}
	has(t, v.get("/podcasts/1", 200), "Téléchargement manuel")
	for name, args := range map[string][3]string{
		"unknown mode": {"parfois", "3", "0"}, "no episode": {"auto", "0", "0"}, "too many": {"auto", "500", "0"},
		"odd delay": {"auto", "3", "7"}, "text": {"auto", "trois", "0"},
	} {
		has(t, save(args[0], args[1], args[2]), "pas acceptés")
		if p, _ := v.lib.DB.GetPodcast(t.Context(), 1); p.DownloadMode != store.ModeManual {
			t.Errorf("%s: a refused change altered the podcast: %+v", name, p)
		}
	}
}

func TestStreamingOnlyPodcastHasNoDownloadButtons(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	absent := fmt.Sprint("/episodes/", v.ids["Absent"])
	has(t, v.get(absent, 200), "Télécharger cet épisode")
	has(t, v.get("/podcasts/1", 200), "Tout télécharger", "Télécharger Absent")

	v.check(v.lib.DB.UpdateSettings(t.Context(), 1, store.Settings{Mode: store.ModeStream, MaxNewPerCheck: 3}))
	hasNot(t, v.get(absent, 200), "Télécharger cet épisode")
	page := v.get("/podcasts/1", 200)
	hasNot(t, page, "Tout télécharger", "Télécharger Absent")
	has(t, page, "Streaming seulement")
	has(t, v.do(fmt.Sprintf("/episodes/%d/telecharger", v.ids["Absent"]), nil, "/podcasts/1"), "streaming")
}

func TestDownloadAllFromThePodcastPage(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	// Of the three episodes, one is downloaded, one failed, one was never asked for.
	has(t, v.do("/podcasts/1/tout-telecharger", nil, "/podcasts/1"), "1 épisode va être téléchargé")
	has(t, v.do("/podcasts/1/tout-telecharger", nil, "/podcasts/1"), "Rien à télécharger")
}

func TestEditingThePodcastDetails(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	edit := "/podcasts/1/modifier"
	details := func(title, author, description, feed string) string {
		return v.do("/podcasts/1/modifier/details", url.Values{"titre": {title}, "auteur": {author}, "description": {description}, "flux": {feed}}, edit)
	}
	has(t, details("Mon titre", "Moi", "Mes mots", "u1"), "Détails enregistrés", `value="Mon titre"`)
	has(t, v.get("/podcasts/1", 200), "Mon titre", "Moi", "Mes mots")
	has(t, details("", "", "", "u1"), "Détails enregistrés")
	has(t, v.get("/podcasts/1", 200), "Pod &lt;b&gt;")

	has(t, details("T", "A", "D", "pas une adresse"), "doit commencer par http")
	has(t, details("T", "A", "D", "https://neuf.example/rss"), "Détails enregistrés")
	if p, err := v.lib.DB.GetPodcast(t.Context(), 1); err != nil || p.FeedURL != "https://neuf.example/rss" || p.Title != "T" {
		t.Errorf("podcast = %+v, %v, want the new address and title", p, err)
	}
	// Another podcast's address is refused, and so are texts that are too long.
	_, err := v.lib.DB.AddUnsubscribed(t.Context(), store.Podcast{FeedURL: "https://pris.example/rss", Title: "Pris"}, time.Now())
	v.check(err)
	has(t, details("T", "A", "D", "https://pris.example/rss"), "déjà")
	has(t, details(strings.Repeat("x", 300), "A", "D", "https://neuf.example/rss"), "trop long")
}

func TestUploadingACover(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	upload := func(name string, data []byte) string {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("image", name)
		v.check(err)
		part.Write(data)
		v.check(form.Close())
		r := httptest.NewRequest("POST", "/podcasts/1/modifier/couverture", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		r.Header.Set("Referer", "http://example.com/podcasts/1/modifier?onglet=couverture")
		v.send(r)
		return v.get("/podcasts/1/modifier?onglet=couverture", 200)
	}
	jpeg := []byte("\xff\xd8\xff\xe0" + strings.Repeat("0", 64))
	marker := v.lib.Files.Path(".nozcast-downloads")
	v.check(os.Rename(marker, marker+"-away"))
	has(t, upload("c.jpg", jpeg), "dossier des téléchargements")
	if got, err := v.lib.Files.FindImage("pod/cover"); err == nil && got != "" {
		t.Errorf("cover = %q, want none written where the disk is not", got)
	}
	v.check(os.Rename(marker+"-away", marker))
	has(t, upload("c.jpg", jpeg), "Pochette changée")
	if got, err := v.lib.Files.FindImage("pod/cover"); err != nil || got != "pod/cover.jpg" {
		t.Errorf("cover = %q, %v, want pod/cover.jpg", got, err)
	}
	has(t, upload("c.txt", []byte("pas une image")), "pas une image")
	has(t, upload("vide.jpg", nil), "Choisissez d'abord")
}

// seasonal saves a podcast whose feed numbers its episodes, and returns its page.
func (v *visitor) seasonal() (path string, ids map[string]int64) {
	v.t.Helper()
	two, one := 2, 1
	res, err := v.lib.DB.SavePodcast(v.t.Context(), store.Podcast{FeedURL: "u-saisons", Title: "Saisonnier"}, []store.Episode{
		{Identity: "1", Title: "Premier", EnclosureURL: "x", Season: &one, Number: &one},
		{Identity: "2", Title: "Deuxième", EnclosureURL: "x", Season: &two, Number: &one},
		{Identity: "3", Title: "Troisième", EnclosureURL: "x", Season: &two, Number: &two},
		{Identity: "4", Title: "Sans numéro", EnclosureURL: "x"},
	}, time.Now())
	v.check(err)
	eps, err := v.lib.DB.ListEpisodes(v.t.Context(), res.PodcastID)
	v.check(err)
	ids = map[string]int64{}
	for _, e := range eps {
		ids[e.Title] = e.ID
	}
	return fmt.Sprint("/podcasts/", res.PodcastID), ids
}

func TestSeasonsAndNumbersAreShownDiscreetlyAndFilter(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	path, ids := v.seasonal()

	page := v.get(path, 200)
	has(t, page, "S1 · É1", "S2 · É2", `name="saison"`, "Saison 2")
	if n := strings.Count(page, "S2 · É"); n != 2 {
		t.Errorf("tags of season 2 = %d, want 2", n)
	}
	// The feed says nothing about this episode: nothing is made up.
	row := page[strings.Index(page, "Sans numéro"):]
	row = row[:strings.Index(row, "</li>")]
	hasNot(t, row, "S0", "É0", "S1", "S2")

	filtered := v.get(path+"?saison=2", 200)
	has(t, filtered, "Deuxième", "Troisième")
	hasNot(t, filtered, "Premier", "Sans numéro")
	has(t, filtered, `href="`+path+`?saison=2"`, `href="`+path+`?filtre=en-cours&amp;saison=2"`) // the other filters keep the season

	has(t, v.get(path+"?saison=abc", 200), "Premier", "Deuxième") // not a number: no filter
	has(t, v.get(fmt.Sprint("/episodes/", ids["Troisième"]), 200), "S2 · É2")
}

func TestNoSeasonMenuWithoutSeasons(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	hasNot(t, v.get("/podcasts/1", 200), `name="saison"`)
	// Only one season is not worth a menu either.
	one := 1
	res, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "u-une", Title: "Une saison"},
		[]store.Episode{{Identity: "1", Title: "Seul", EnclosureURL: "x", Season: &one}}, time.Now())
	v.check(err)
	page := v.get(fmt.Sprint("/podcasts/", res.PodcastID), 200)
	hasNot(t, page, `name="saison"`)
	has(t, page, "S1")
}

// grouped saves a podcast whose titles show two series and a few episodes of neither.
func (v *visitor) grouped() (podcast int64, path string) {
	v.t.Helper()
	var eps []store.Episode
	add := func(format string, n int) {
		for i := range n {
			title := fmt.Sprintf(format, string(rune('a'+i))+fmt.Sprint(len(eps)))
			eps = append(eps, store.Episode{Identity: title, Title: title, EnclosureURL: "https://radio.example/" + title,
				PublishedAt: time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC).Add(-time.Duration(len(eps)) * time.Hour)})
		}
	}
	add("[Marée] sujet %s", 5)
	add("Veillée : sujet %s", 6)
	add("Hors série sujet %s", 2)
	res, err := v.lib.DB.SavePodcast(v.t.Context(), store.Podcast{FeedURL: "u-groupes", Title: "Groupé"}, eps, time.Now())
	v.check(err)
	return res.PodcastID, fmt.Sprint("/podcasts/", res.PodcastID)
}

// groupsTab turns the groups of a podcast on and returns the address of its tab.
func (v *visitor) groupsTab(path string) string {
	v.t.Helper()
	tab := path + "/modifier?onglet=groupes"
	has(v.t, v.do(path+"/modifier/groupes", url.Values{"actif": {"oui"}}, tab), "Groupes activés")
	return tab
}

func (v *visitor) groupNamed(podcast int64, name string) store.Group {
	v.t.Helper()
	groups, err := v.lib.DB.ListGroups(v.t.Context(), podcast)
	v.check(err)
	for _, g := range groups {
		if g.Name == name {
			return g
		}
	}
	v.t.Fatalf("no group %q in %v", name, groups)
	return store.Group{}
}

func TestGroupsAreOffUntilTheOwnerAsksForThem(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	_, path := v.grouped()

	hasNot(t, v.get(path, 200), `name="groupe"`)
	tab := v.get(path+"/modifier?onglet=groupes", 200)
	has(t, tab, "Ranger les épisodes en groupes", `name="actif"`)
	hasNot(t, tab, "Analyser les titres", " checked")
}

func TestTheOwnerAnalysesTheTitlesThenChoosesTheGroups(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	podcast, path := v.grouped()
	tab := v.groupsTab(path)

	// Nothing is proposed until the owner asks.
	page := v.get(tab, 200)
	has(t, page, "Analyser les titres", `name="actif" value="oui" checked`)
	hasNot(t, page, "Créer les groupes", "Marée")
	if groups, _ := v.lib.DB.ListGroups(t.Context(), podcast); len(groups) != 0 {
		t.Fatalf("%d groups made by turning the option on, want none", len(groups))
	}

	analysis := v.get(tab+"&analyser=1", 200)
	has(t, analysis, "Veillée", "6 épisodes", "Marée", "5 épisodes", "[Marée] sujet", `name="garder-0"`, `name="nom-0"`, "Créer les groupes")
	hasNot(t, analysis, "Hors série") // two episodes make no group
	if groups, _ := v.lib.DB.ListGroups(t.Context(), podcast); len(groups) != 0 {
		t.Errorf("%d groups after the analysis alone, want none", len(groups))
	}

	// Ticking one of the two, and renaming it.
	form := url.Values{"n": {"2"},
		"genre-0": {"before"}, "valeur-0": {"Veillée"}, "nom-0": {"Les veillées"}, "garder-0": {"oui"},
		"genre-1": {"bracket"}, "valeur-1": {"Marée"}, "nom-1": {"Marée"}}
	status, to := v.post(path+"/groupes", form, tab+"&analyser=1")
	if status != http.StatusSeeOther || to != tab {
		t.Fatalf("creating groups = %d %s, want to go back to %s", status, to, tab)
	}
	groups, _ := v.lib.DB.ListGroups(t.Context(), podcast)
	if len(groups) != 1 || groups[0].Name != "Les veillées" || groups[0].Episodes != 6 {
		t.Fatalf("groups = %+v, want only the renamed one, with its 6 episodes", groups)
	}
	page = v.get(tab, 200)
	has(t, page, "Les veillées", "6 épisodes")
	// The analysis then proposes the one that is left, and not the one that exists.
	again := v.get(tab+"&analyser=1", 200)
	has(t, again, "Marée")
	hasNot(t, again, `value="Veillée"`)
}

func TestRefusedGroupsAreNotCreated(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	podcast, path := v.grouped()
	tab := v.groupsTab(path)

	_, to := v.post(path+"/groupes", url.Values{"n": {"1"}, "genre-0": {"before"}, "valeur-0": {"Veillée"}, "nom-0": {"x"}}, tab)
	has(t, v.get(to, 200), "Cochez au moins un groupe")
	_, to = v.post(path+"/groupes", url.Values{"n": {"1"}, "genre-0": {"before"}, "valeur-0": {"Veillée"}, "nom-0": {"  "}, "garder-0": {"oui"}}, tab)
	has(t, v.get(to, 200), "nom")
	_, to = v.post(path+"/groupes", url.Values{"n": {"1"}, "genre-0": {"regex"}, "valeur-0": {"x"}, "nom-0": {"x"}, "garder-0": {"oui"}}, tab)
	has(t, v.get(to, 200), "nom")
	_, to = v.post(path+"/groupes", url.Values{"n": {"abc"}}, tab)
	has(t, v.get(to, 200), "Cochez au moins un groupe")
	if groups, _ := v.lib.DB.ListGroups(t.Context(), podcast); len(groups) != 0 {
		t.Errorf("%d groups, want none: every request was refused", len(groups))
	}
}

// withGroups makes the two series of grouped() into groups.
func (v *visitor) withGroups() (podcast int64, path string) {
	v.t.Helper()
	podcast, path = v.grouped()
	tab := v.groupsTab(path)
	form := url.Values{"n": {"2"},
		"genre-0": {"before"}, "valeur-0": {"Veillée"}, "nom-0": {"Veillée"}, "garder-0": {"oui"},
		"genre-1": {"bracket"}, "valeur-1": {"Marée"}, "nom-1": {"Marée"}, "garder-1": {"oui"}}
	status, _ := v.post(path+"/groupes", form, tab)
	if status != http.StatusSeeOther {
		v.t.Fatalf("creating groups = %d", status)
	}
	return podcast, path
}

func TestThePodcastPageFiltersByGroup(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	podcast, path := v.withGroups()
	veillee := v.groupNamed(podcast, "Veillée")

	page := v.get(path, 200)
	has(t, page, `name="groupe"`, "Tous les groupes", "Veillée (6)", "Marée (5)", "Sans groupe (2)")
	has(t, page, "Veillée", "Hors série sujet")

	filtered := v.get(fmt.Sprintf("%s?groupe=%d", path, veillee.ID), 200)
	has(t, filtered, "Veillée : sujet", fmt.Sprintf(`<option value="%d" selected>`, veillee.ID))
	hasNot(t, filtered, "[Marée] sujet", "Hors série sujet")
	has(t, filtered, fmt.Sprintf(`href="%s?filtre=en-cours&amp;groupe=%d"`, path, veillee.ID)) // the other filters keep the group

	others := v.get(path+"?groupe=-1", 200)
	has(t, others, "Hors série sujet")
	hasNot(t, others, "[Marée] sujet", "Veillée : sujet")
	has(t, v.get(path+"?groupe=abc", 200), "Hors série sujet", "[Marée] sujet") // not a number: no filter

	// A podcast whose groups are off has no menu, and no filter.
	v.do(path+"/modifier/groupes", url.Values{}, path+"/modifier?onglet=groupes")
	off := v.get(fmt.Sprintf("%s?groupe=%d", path, veillee.ID), 200)
	hasNot(t, off, `name="groupe"`)
	has(t, off, "Hors série sujet", "[Marée] sujet")
}

func TestAGroupHasItsOwnDownloadModeAndCanBeRenamedOrDeleted(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	podcast, path := v.withGroups()
	tab := path + "/modifier?onglet=groupes"
	maree := v.groupNamed(podcast, "Marée")
	one := func(title string) int64 {
		eps, _, err := v.lib.DB.ListEpisodeViews(t.Context(), store.EpisodeFilter{PodcastID: podcast, Search: title})
		v.check(err)
		return eps[0].Episode.ID
	}

	has(t, v.get(tab, 200), "Marée", "Comme le podcast")
	form := url.Values{"nom": {"Marées"}, "mode": {"stream"}}
	has(t, v.do(fmt.Sprintf("/groupes/%d/modifier", maree.ID), form, tab), "Groupe enregistré", "Marées")
	g, _ := v.lib.DB.GetGroup(t.Context(), maree.ID)
	if g.Name != "Marées" || g.Mode == nil || *g.Mode != store.ModeStream {
		t.Fatalf("group = %+v, want renamed and streamed", g)
	}
	// Its episodes cannot be downloaded, the others can.
	stream := v.get(fmt.Sprint("/episodes/", one("[Marée] sujet")), 200)
	hasNot(t, stream, "Télécharger cet épisode")
	has(t, v.get(fmt.Sprint("/episodes/", one("Veillée : sujet")), 200), "Télécharger cet épisode")
	has(t, v.do(fmt.Sprintf("/episodes/%d/telecharger", one("[Marée] sujet")), nil, path), "streaming")

	// Back to the mode of the podcast.
	v.do(fmt.Sprintf("/groupes/%d/modifier", maree.ID), url.Values{"nom": {"Marées"}, "mode": {""}}, tab)
	if g, _ := v.lib.DB.GetGroup(t.Context(), maree.ID); g.Mode != nil {
		t.Errorf("mode = %v, want to follow the podcast", *g.Mode)
	}
	// Refused: an unknown mode, an empty name, the name of another group.
	for name, f := range map[string]url.Values{
		"mode": {"nom": {"Marées"}, "mode": {"parfois"}}, "empty name": {"nom": {""}, "mode": {""}}, "taken name": {"nom": {"veillée"}, "mode": {""}},
	} {
		status, to := v.post(fmt.Sprintf("/groupes/%d/modifier", maree.ID), f, tab)
		if status != http.StatusSeeOther {
			t.Fatalf("%s: status %d", name, status)
		}
		has(t, v.get(to, 200), "pas accepté")
	}
	if g, _ := v.lib.DB.GetGroup(t.Context(), maree.ID); g.Name != "Marées" || g.Mode != nil {
		t.Errorf("a refused change altered the group: %+v", g)
	}

	// Deleting a group keeps every episode.
	has(t, v.do(fmt.Sprintf("/groupes/%d/supprimer", maree.ID), nil, tab), "Groupe supprimé")
	if _, total, _ := v.lib.DB.ListEpisodeViews(t.Context(), store.EpisodeFilter{PodcastID: podcast}); total != 13 {
		t.Errorf("%d episodes after deleting a group, want all 13", total)
	}
	if status, _ := v.post("/groupes/9999/supprimer", nil, tab); status != http.StatusSeeOther {
		t.Errorf("deleting an unknown group: status %d", status)
	}
}

func TestDownloadOneGroupOfThePodcast(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	podcast, path := v.withGroups()
	veillee := v.groupNamed(podcast, "Veillée")

	has(t, v.get(fmt.Sprintf("%s?groupe=%d", path, veillee.ID), 200), "Télécharger ce groupe", fmt.Sprintf(`name="groupe" value="%d"`, veillee.ID))
	has(t, v.do(path+"/tout-telecharger", url.Values{"groupe": {fmt.Sprint(veillee.ID)}}, path), "6 épisodes vont être téléchargés")
	views, _, err := v.lib.DB.ListEpisodeViews(t.Context(), store.EpisodeFilter{PodcastID: podcast, State: store.StatePending})
	v.check(err)
	if len(views) != 6 {
		t.Errorf("%d episodes waiting, want the 6 of the group only", len(views))
	}
	if status, _ := v.post(path+"/tout-telecharger", url.Values{"groupe": {"abc"}}, path); status != http.StatusSeeOther {
		t.Errorf("a group that is not a number: status %d", status)
	}
}

func TestEpisodesShowTheirGroupDiscreetly(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	_, path := v.withGroups()
	page := v.get(path, 200)
	row := page[strings.Index(page, "[Marée] sujet"):]
	row = row[:strings.Index(row, "</li>")]
	has(t, row, `<span class="numbering" title="Groupe">Marée</span>`)
	row = page[strings.Index(page, "Hors série sujet"):]
	row = row[:strings.Index(row, "</li>")]
	hasNot(t, row, `title="Groupe"`)
}

// A member of the household listens; the library is looked after by the administrator.

func TestMembersSeeNoButtonsToManageTheLibrary(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	v.logInAs("bob")

	podcast := v.get("/podcasts/1", 200)
	has(t, podcast, "Archivé", "<span>Écouter</span>", "Ajouter à la file")
	hasNot(t, podcast, "Se désabonner", "Vérifier le flux", "/podcasts/1/modifier", "/telecharger", "tout-telecharger")
	hasNot(t, v.get("/podcasts/2", 200), "S'abonner", "/abonner")
	library := v.get("/bibliotheque", 200)
	has(t, library, "Pod &lt;b&gt;", "Dort")
	hasNot(t, library, "/podcasts/ajouter", "/abonner")
	episode := v.get(fmt.Sprint("/episodes/", v.ids["Absent"]), 200)
	hasNot(t, episode, "/telecharger")
	home := v.get("/", 200)
	hasNot(t, home, "/podcasts/ajouter")

	nav := v.get("/reglages", 200)
	has(t, nav, `href="/chercher"`, `href="/bibliotheque"`, `href="/reglages"`)
	hasNot(t, nav, `href="/telechargements"`, `href="/utilisateurs"`, "Comptes")
	// The search covers the library, not the directory of Apple.
	has(t, v.get("/chercher?q=archive", 200), "Archivé")
	hasNot(t, v.get("/chercher?q=archive", 200), "Nouveaux podcasts", "annuaire=1")
}

func TestMembersCannotReachTheAdministrationPages(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	v.logInAs("bob")
	for _, path := range []string{"/podcasts/ajouter", "/podcasts/1/modifier", "/podcasts/1/modifier?onglet=groupes", "/telechargements", "/utilisateurs", "/annuaire/image?u=x", "/chercher?q=pod&annuaire=1"} {
		w := v.send(httptest.NewRequest("GET", path, nil))
		if path == "/chercher?q=pod&annuaire=1" {
			if w.Code != 200 || strings.Contains(w.Body.String(), "Nouveaux podcasts") || v.dir.hits.Load() != 0 {
				t.Errorf("GET %s = %d: a member reached the directory (%d hits)", path, w.Code, v.dir.hits.Load())
			}
			continue
		}
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "réservé") {
			t.Errorf("GET %s = %d, want 403 and an explanation", path, w.Code)
		}
	}
	for _, path := range []string{
		"/podcasts/ajouter", "/podcasts/importer", "/podcasts/1/verifier", "/podcasts/2/abonner", "/podcasts/1/desabonner", "/podcasts/1/tout-telecharger",
		"/podcasts/1/modifier/details", "/podcasts/1/modifier/programmation", "/podcasts/1/modifier/groupes", "/podcasts/1/groupes", "/groupes/1/modifier",
		"/groupes/1/supprimer", "/podcasts/1/nouvelle-adresse", fmt.Sprintf("/episodes/%d/telecharger", v.ids["Absent"]), "/telechargements/reessayer",
		"/utilisateurs", "/utilisateurs/1/desactiver", "/utilisateurs/1/mot-de-passe",
	} {
		if status, page := v.post(path, url.Values{"adresse": {"https://x.example/feed"}}, "/"); status != http.StatusForbidden || !strings.Contains(page, "réservé") {
			t.Errorf("POST %s = %d, want 403 and an explanation", path, status)
		}
	}
	// Nothing changed.
	if p, err := v.lib.Podcast(t.Context(), 1); err != nil || !p.Subscribed {
		t.Errorf("podcast 1 = %+v, %v: a member unsubscribed it", p, err)
	}
	if p, err := v.lib.Podcast(t.Context(), 2); err != nil || p.Subscribed {
		t.Errorf("podcast 2 = %+v, %v: a member subscribed to it", p, err)
	}
}

func TestEachMemberHasTheirOwnQueueAndPosition(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	id := v.ids["Archivé"]
	v.do("/file", url.Values{"episode": {fmt.Sprint(id)}, "action": {"ajouter"}}, "/file")
	has(t, v.get("/file", 200), "Archivé")
	v.addMember("bob")
	v.logInAs("bob")
	has(t, v.get("/file", 200), "La file est vide")
	v.do(fmt.Sprintf("/episodes/%d/ecoute", id), url.Values{"ecoute": {"oui"}}, fmt.Sprintf("/episodes/%d", id))
	has(t, v.get(fmt.Sprint("/episodes/", id), 200), "Marquer comme non écouté")

	v.logInAs("alice")
	has(t, v.get("/file", 200), "Archivé")
	hasNot(t, v.get(fmt.Sprint("/episodes/", id), 200), "Marquer comme non écouté")
}

func TestTokensAndPasswordsAreThoseOfTheirOwner(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	v.addMember("bob")
	_, page := v.post("/reglages/jetons", url.Values{"nom": {"Pixel d'alice"}}, "/reglages")
	has(t, page, "Pixel d&#39;alice", "noz_")
	has(t, v.get("/reglages", 200), "Pixel d&#39;alice")

	v.logInAs("bob")
	hasNot(t, v.get("/reglages", 200), "Pixel d&#39;alice")
	// Bob cannot revoke the token of alice by guessing its number.
	v.post("/reglages/jetons/1/revoquer", url.Values{}, "/reglages")
	if tokens, err := v.lib.DB.ListAPITokens(t.Context(), 1); err != nil || len(tokens) != 1 {
		t.Errorf("tokens of alice = %v, %v: bob revoked one", tokens, err)
	}
	// His own password: alice can still log in with hers.
	v.do("/reglages/mot-de-passe", url.Values{"actuel": {password}, "nouveau": {"le nouveau de bob"}, "confirmation": {"le nouveau de bob"}}, "/reglages")
	v.logInAs("alice")
}

func TestTheAdministratorManagesTheAccounts(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	page := v.get("/utilisateurs", 200)
	has(t, page, "Comptes", "alice", "Administrateur")
	has(t, v.get("/reglages", 200), `href="/utilisateurs"`)

	// create sends the form and returns the page that tells how it went.
	create := func(name, pw string, admin bool) string {
		form := url.Values{"nom": {name}, "mot_de_passe": {pw}}
		if admin {
			form.Set("administrateur", "oui")
		}
		if status, to := v.post("/utilisateurs", form, "/utilisateurs"); status != http.StatusSeeOther || to != "/utilisateurs" {
			t.Fatalf("creating %s = %d %s", name, status, to)
		}
		return v.get("/utilisateurs", 200)
	}
	has(t, create("bob", password, false), "bob", "Membre")
	has(t, create("BOB", password, false), "déjà pris")
	has(t, create("claire", "court", false), "au moins 10 caractères")
	has(t, create("claire", password, true), "claire", "Administrateur")
	v.logInAs("bob") // the new account can log in
	v.logInAs("claire")
	has(t, v.get("/utilisateurs", 200), "claire") // and an administrator manages the accounts too

	// Disabling keeps the account and its data, and only stops the access.
	v.logInAs("alice")
	v.do("/utilisateurs/2/desactiver", url.Values{}, "/utilisateurs")
	has(t, v.get("/utilisateurs", 200), "Désactivé", "Réactiver")
	v.post("/deconnexion", nil, "/")
	_, got := v.post("/connexion", url.Values{"nom": {"bob"}, "mot_de_passe": {password}}, "/connexion")
	has(t, got, "désactivé")
	v.logInAs("alice")
	v.do("/utilisateurs/2/activer", url.Values{}, "/utilisateurs")
	v.logInAs("bob")

	// A new password is shown once, and the old one stops working.
	v.logInAs("alice")
	_, got = v.post("/utilisateurs/2/mot-de-passe", url.Values{}, "/utilisateurs")
	has(t, got, "Nouveau mot de passe de bob", "Copiez-le maintenant")
	v.post("/deconnexion", nil, "/")
	if status, _ := v.post("/connexion", url.Values{"nom": {"bob"}, "mot_de_passe": {password}}, "/connexion"); status == http.StatusSeeOther {
		t.Error("the old password of bob still works")
	}
}

func TestTheLastAdministratorCannotBeDisabled(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	status, to := v.post("/utilisateurs/1/desactiver", url.Values{}, "/utilisateurs")
	if status != http.StatusSeeOther || to != "/utilisateurs" {
		t.Fatalf("POST = %d %s", status, to)
	}
	has(t, v.get("/utilisateurs", 200), "au moins un administrateur", "alice")
	hasNot(t, v.get("/utilisateurs", 200), "Désactivé")
	v.get("/", 200) // alice is still logged in
}

// withExtras makes the feed announce chapters and a transcript for "Archivé", and keeps their files as if they were already asked for.
func (v *visitor) withExtras(transcript, mime, body string) int64 {
	v.t.Helper()
	day := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	_, err := v.lib.DB.SavePodcast(v.t.Context(), store.Podcast{FeedURL: "u1", Title: "Pod <b>"}, []store.Episode{{
		Identity: "a", Title: "Archivé", PublishedAt: day, DurationSeconds: 3900, EnclosureURL: "a",
		ChaptersURL: "https://h.example/c.json", TranscriptURL: "https://h.example/t", TranscriptType: mime,
	}}, day)
	v.check(err)
	id := v.ids["Archivé"]
	v.check(v.lib.DB.SaveChapters(v.t.Context(), id, store.Fetched{URL: "https://h.example/c.json", At: day, Body: `{"chapters":[
	  {"startTime":0,"title":"Ouverture <i>"},{"startTime":95,"title":"Le phare de nuit","url":"https://example.org/phare"},
	  {"startTime":200,"title":"Piège","url":"javascript:alert(1)"}]}`}))
	v.check(v.lib.DB.SaveTranscript(v.t.Context(), id, store.Fetched{URL: "https://h.example/t", Type: mime, At: day, Body: body}))
	return id
}

func TestAnEpisodeWithoutChaptersNorTranscriptShowsNothingAboutThem(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	id := v.ids["Archivé"]
	for _, path := range []string{fmt.Sprint("/episodes/", id), fmt.Sprint("/episodes/", id, "?chapitres=1"), fmt.Sprint("/episodes/", id, "?transcription=1")} {
		hasNot(t, v.get(path, 200), "Chapitres", "Transcription", "data-at=")
	}
}

func TestChaptersAreAskedForAfterThePageThenPlayFromTheirStart(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	id := v.withExtras("", "", "")
	path := fmt.Sprint("/episodes/", id)

	// The page itself does not wait for the host: it only says that chapters are coming.
	first := v.get(path, 200)
	has(t, first, "Chapitres", `hx-get="`+path+`?chapitres=1`)
	hasNot(t, first, "Le phare de nuit")

	page := v.get(path+"?chapitres=1", 200)
	has(t, page, "Ouverture &lt;i&gt;", "Le phare de nuit", `data-at="95"`, `data-at="0"`, "1:35", fmt.Sprintf(`data-play="%d"`, id), `href="https://example.org/phare"`)
	hasNot(t, page, "javascript:", "<i>")
}

func TestTranscriptHasTimesThatPlayFromThere(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	id := v.withExtras("/t", "text/vtt", "WEBVTT\n\n00:01.000 --> 00:03.000\n<v Alice>Bonsoir à tous.</v>\n\n01:05:00.000 --> 01:05:02.000\nUn <script>alert(1)</script>mot.\n")
	path := fmt.Sprint("/episodes/", id)
	first := v.get(path, 200)
	has(t, first, "Transcription", `hx-get="`+path+`?transcription=1`)
	hasNot(t, first, "Bonsoir")

	page := v.get(path+"?transcription=1", 200)
	has(t, page, "Bonsoir à tous.", "Alice", `data-at="1"`, `data-at="3900"`, "1:05:00")
	hasNot(t, page, "<script>")
}

func TestTranscriptWithoutTimesIsJustText(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	id := v.withExtras("/t", "text/plain", "Premier paragraphe.\n\nDeuxième paragraphe.\n")
	page := v.get(fmt.Sprint("/episodes/", id, "?transcription=1"), 200)
	has(t, page, "Premier paragraphe.", "Deuxième paragraphe.")
	hasNot(t, page, "data-at=")
}

func TestAHostThatDoesNotAnswerLeavesTheRestOfThePageAlone(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	day := time.Date(2026, 12, 16, 5, 0, 0, 0, time.UTC)
	_, err := v.lib.DB.SavePodcast(t.Context(), store.Podcast{FeedURL: "u1", Title: "Pod <b>"}, []store.Episode{{
		Identity: "a", Title: "Archivé", PublishedAt: day, EnclosureURL: "a", ChaptersURL: "http://127.0.0.1:9/c.json"}}, day)
	v.check(err)
	page := v.get(fmt.Sprint("/episodes/", v.ids["Archivé"], "?chapitres=1"), 200)
	has(t, page, "Chapitres", "pas disponibles pour le moment", "Archivé")
}

func TestMembersSeeChaptersToo(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	id := v.withExtras("", "", "")
	v.addMember("bob")
	v.logInAs("bob")
	has(t, v.get(fmt.Sprint("/episodes/", id, "?chapitres=1"), 200), "Le phare de nuit")
}

func TestWebRefusesAPIBearerToken(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	admin, err := v.people.UserByName(t.Context(), "alice")
	v.check(err)
	token, err := v.people.CreateAPIToken(t.Context(), admin.ID, "Phone")
	v.check(err)

	r := httptest.NewRequest("GET", "/utilisateurs", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	v.h.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/connexion" {
		t.Errorf("GET /utilisateurs with Bearer token = %d %q, want 303 /connexion", w.Code, w.Header().Get("Location"))
	}
}

func TestMaySetupRefusesProxyHeaders(t *testing.T) {
	for _, header := range []string{"X-Forwarded-For", "Forwarded", "X-Real-IP", "CF-Connecting-IP", "True-Client-IP", "X-Forwarded-Host", "X-Forwarded-Proto"} {
		r := httptest.NewRequest("GET", "/bienvenue", nil)
		r.RemoteAddr = "192.168.1.20:5000"
		r.Header.Set(header, "1.2.3.4")
		if maySetup(r) {
			t.Errorf("maySetup allowed request with %s header", header)
		}
	}
}

// An episode shows what one does with it most of the time. The rest is behind one button.
func TestTheEpisodePageShowsFewButtons(t *testing.T) {
	v := newVisitor(t)
	v.signUp()
	road, err := v.lib.DB.CreatePlaylist(v.asFirst(), "Route")
	v.check(err)
	parts := func(title string) (shown, more string) {
		t.Helper()
		page := v.get(fmt.Sprint("/episodes/", v.ids[title]), 200)
		_, shown, _ = strings.Cut(page, `<div class="actions">`)
		shown, _, _ = strings.Cut(shown, "</header>")
		shown, more, _ = strings.Cut(shown, `<div class="menu" id="more" popover`)
		return shown, more
	}
	shown, more := parts("Archivé")
	has(t, shown, "<span>Écouter</span>", "Ajouter à la file", `popovertarget="more"`, `aria-label="Autres actions"`)
	if n := strings.Count(shown, "<button"); n != 3 {
		t.Errorf("%d buttons are shown, want 3:\n%s", n, shown)
	}
	has(t, more, "Ajouter à une playlist", fmt.Sprintf(`name="playlist" value="%d"`, road.ID), "Route", "Marquer comme écouté", "Ignorer", "Marquer les plus anciens comme écoutés", "hx-confirm=")
	hasNot(t, more, "<select")

	// Nothing can be done with one that cannot be played, except download it.
	shown, more = parts("Raté")
	has(t, shown, "/telecharger")
	hasNot(t, shown, "popovertarget")
	if more != "" {
		t.Errorf("an episode that cannot be played has more actions:\n%s", more)
	}
}
