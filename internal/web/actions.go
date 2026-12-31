package web

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/i18n"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/store"
)

// refuseAddress shows the page to add a podcast again, with the address and what is wrong with it.
func (w *web) refuseAddress(rw http.ResponseWriter, r *http.Request, address string, err error) {
	status, text := w.explain(r, err)
	w.render(rw, r, status, page{template: "add", Title: translator(r).T("add.title"), Section: "library", Data: form{address, text}})
}

// feedAddress reads the address of a feed from a form, and checks it looks like one.
func feedAddress(r *http.Request) (string, error) {
	address := strings.TrimSpace(r.PostFormValue("adresse"))
	if u, err := url.Parse(address); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return address, userErr("err.feed_scheme")
	}
	return address, nil
}

// lookAtFeed reads the feed that an address leads to and shows what it is, for the administrator to
// confirm that it is the right one. Nothing is subscribed to or downloaded yet: the podcast
// is saved as a preview, like those of Explore.
func (w *web) lookAtFeed(rw http.ResponseWriter, r *http.Request) {
	address, err := feedAddress(r)
	if err != nil {
		w.refuseAddress(rw, r, address, err)
		return
	}
	p, err := w.Scheduler.Preview(r.Context(), address)
	if err != nil {
		w.refuseAddress(rw, r, address, err)
		return
	}
	if p.Subscribed {
		w.answer(rw, r, fmt.Sprintf("/podcasts/%d", p.ID), translator(r).T("msg.already_subscribed"), nil)
		return
	}
	http.Redirect(rw, r, fmt.Sprintf("/podcasts/%d/confirmer", p.ID), http.StatusSeeOther)
}

func (w *web) addPodcast(rw http.ResponseWriter, r *http.Request) {
	address, err := feedAddress(r)
	if err != nil {
		w.refuseAddress(rw, r, address, err)
		return
	}
	fail := func(err error) { w.refuseAddress(rw, r, address, err) }
	before, err := w.DB.PodcastByFeedURL(r.Context(), address)
	alreadySubscribed := err == nil && before.Subscribed
	res, err := w.Scheduler.Add(r.Context(), address)
	if err != nil {
		fail(err)
		return
	}
	message := translator(r).T("msg.already_subscribed")
	if !alreadySubscribed {
		message = subscribedMessage(translator(r), res.Podcast, res.Podcast.EpisodeCount)
	}
	w.answer(rw, r, fmt.Sprintf("/podcasts/%d", res.Podcast.ID), message, nil)
}

func (w *web) importOPML(r *http.Request) (string, error) {
	f, _, err := r.FormFile("fichier")
	if err != nil {
		return "", userErr("err.opml_missing")
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	added, known, err := w.ImportUnsubscribed(r.Context(), data)
	if err != nil && added+known == 0 {
		return "", userErr("err.opml_unreadable")
	}
	tr := translator(r)
	return tr.T("msg.import", tr.N("msg.import.added", added), tr.N("msg.import.known", known)), err
}

// podcast returns the podcast of the path.
func (w *web) podcast(r *http.Request) (store.Podcast, error) {
	id, err := pathID(r)
	if err != nil {
		return store.Podcast{}, err
	}
	return w.DB.GetPodcast(r.Context(), id)
}

func (w *web) refresh(r *http.Request) (string, error) {
	p, err := w.podcast(r)
	if err != nil {
		return "", err
	}
	if !p.Subscribed {
		return "", errNotSubscribed
	}
	res, err := w.Scheduler.Refresh(r.Context(), p)
	tr := translator(r)
	switch {
	case res.Added == 0:
		return tr.T("msg.refresh.nothing"), err
	case res.Queued > 0:
		return tr.T("msg.refresh.queued", tr.N("msg.refresh.new", res.Added), tr.N("msg.refresh.download", res.Queued)), err
	}
	return tr.T("msg.refresh.added", tr.N("msg.refresh.new", res.Added)), err
}

var errNotSubscribed = userErr("err.not_subscribed")

// subscribedMessage tells what subscribing does for a podcast, as its mode sets it.
func subscribedMessage(tr *i18n.Translator, p store.Podcast, episodes int) string {
	tail := map[store.DownloadMode]string{
		store.ModeAuto:   tr.T("msg.subscribed.auto"),
		store.ModeManual: tr.T("msg.subscribed.manual"),
		store.ModeStream: tr.T("msg.subscribed.stream"),
	}[p.DownloadMode]
	return tr.T("msg.subscribed", p.Title, tr.N("msg.subscribed.episodes", episodes), tail)
}

func (w *web) subscribe(r *http.Request) (string, error) {
	p, err := w.podcast(r)
	if err != nil {
		return "", err
	}
	res, err := w.Scheduler.Subscribe(r.Context(), p)
	if err != nil {
		return "", err
	}
	return subscribedMessage(translator(r), res.Podcast, res.Podcast.EpisodeCount), nil
}

func (w *web) unsubscribe(r *http.Request) (string, error) {
	p, err := w.podcast(r)
	if err != nil {
		return "", err
	}
	return translator(r).T("msg.unsubscribed", p.Title), w.Unsubscribe(r.Context(), p.ID)
}

// downloadError explains why a download cannot be asked for.
func downloadError(err error) error {
	switch {
	case errors.Is(err, library.ErrNotSubscribed):
		return userErr("err.download_not_subscribed")
	case errors.Is(err, library.ErrStreamOnly):
		return userErr("err.download_stream_only")
	}
	return err
}

func (w *web) downloadAll(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	var group int64 // 0 for the whole podcast
	if value := r.PostFormValue("groupe"); value != "" {
		if group, err = strconv.ParseInt(value, 10, 64); err != nil {
			return "", userErr("err.group_missing")
		}
	}
	n, err := w.DownloadAll(r.Context(), id, group)
	if err != nil {
		return "", downloadError(err)
	}
	if n == 0 {
		return translator(r).T("msg.nothing_to_download"), nil
	}
	return translator(r).N("msg.will_download", n), nil
}

func (w *web) renewFeed(r *http.Request) (string, error) {
	p, err := w.podcast(r)
	if err != nil {
		return "", err
	}
	_, err = w.LocalFeed(r.Context(), p.ID, true)
	return translator(r).T("msg.feed_renewed"), err
}

func (w *web) download(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	e, err := w.Episode(r.Context(), id)
	if err != nil {
		return "", err
	}
	if err := w.RequestDownload(r.Context(), id); err != nil {
		return "", downloadError(err)
	}
	return translator(r).T("msg.episode_will_download", e.Episode.Title), nil
}

func (w *web) retryAll(r *http.Request) (string, error) {
	failed, _, err := w.Episodes(r.Context(), store.EpisodeFilter{State: store.StateFailed})
	for _, e := range failed {
		if err == nil {
			err = w.DB.RetryDownload(r.Context(), e.Episode.ID)
		}
	}
	return translator(r).N("msg.retried", len(failed)), err
}

// markPlayed marks an episode as played, or as not started.
func (w *web) markPlayed(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	played := r.PostFormValue("ecoute") == "oui"
	_, err = w.SaveProgress(r.Context(), store.Listening{EpisodeID: id, Played: played, Marked: true, UpdatedAt: time.Now()})
	if played {
		return translator(r).T("msg.marked_played"), err
	}
	return translator(r).T("msg.marked_unplayed"), err
}

func (w *web) changeQueue(r *http.Request) (string, error) {
	action := r.PostFormValue("action")
	if action == "vider" {
		return translator(r).T("msg.queue_emptied"), w.DB.ReplaceQueue(r.Context(), nil)
	}
	id, err := strconv.ParseInt(r.PostFormValue("episode"), 10, 64)
	if err != nil {
		return "", errNotFound
	}
	switch action {
	case "ajouter":
		return translator(r).T("msg.queue_added"), w.DB.Enqueue(r.Context(), id, false)
	case "ensuite":
		return translator(r).T("msg.queue_next"), w.DB.Enqueue(r.Context(), id, true)
	case "retirer":
		return translator(r).T("msg.queue_removed"), w.DB.Dequeue(r.Context(), id)
	case "monter", "descendre", "deplacer":
		before, moves, err := w.destination(r, store.EpisodeFilter{Queued: true}, id)
		if err != nil || !moves {
			return "", err
		}
		return "", w.DB.MoveInQueue(r.Context(), id, before)
	}
	return "", errNotFound
}

// destination reads where a form wants an episode of an ordered list to go: just before another one, or
// at the end when before is 0. An episode that is at the edge already does not move.
func (w *web) destination(r *http.Request, list store.EpisodeFilter, id int64) (before int64, moves bool, err error) {
	action := r.PostFormValue("action")
	if action == "deplacer" { // a row that was dragged above another one, or below them all
		if above := r.PostFormValue("avant"); above != "" {
			if before, err = strconv.ParseInt(above, 10, 64); err != nil {
				return 0, false, errNotFound
			}
		}
		return before, true, nil
	}
	episodes, _, err := w.Episodes(r.Context(), list)
	if err != nil {
		return 0, false, err
	}
	at := slices.IndexFunc(episodes, func(e store.EpisodeView) bool { return e.Episode.ID == id })
	above := at - 1
	if action == "descendre" {
		above = at + 2 // over the next one
	}
	switch {
	case at < 0, above < 0, above > len(episodes):
		return 0, false, nil
	case above == len(episodes):
		return 0, true, nil
	}
	return episodes[above].Episode.ID, true, nil
}

// The longest texts the owner may write over a feed.
const (
	longestTitle       = 200
	longestDescription = 10_000
	largestCover       = 5 << 20 // bytes
)

func tooLong(key string, text string, most int) error {
	if utf8.RuneCountInString(text) > most {
		return userErr(key, most)
	}
	return nil
}

// saveDetails changes what is shown of a podcast, and its feed address. A text left
// empty, or the same as the feed's, gives the feed's again whatever it says later.
func (w *web) saveDetails(r *http.Request) (string, error) {
	p, err := w.podcast(r)
	if err != nil {
		return "", err
	}
	title, author, description := strings.TrimSpace(r.PostFormValue("titre")), strings.TrimSpace(r.PostFormValue("auteur")), strings.TrimSpace(r.PostFormValue("description"))
	address := strings.TrimSpace(r.PostFormValue("flux"))
	for _, check := range []error{tooLong("err.title_too_long", title, longestTitle), tooLong("err.author_too_long", author, longestTitle), tooLong("err.description_too_long", description, longestDescription)} {
		if check != nil {
			return "", check
		}
	}
	if address != "" && address != p.FeedURL {
		if u, err := url.Parse(address); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", userErr("err.feed_scheme")
		}
		if err := w.DB.MoveFeed(r.Context(), p.ID, address, time.Now()); errors.Is(err, store.ErrFeedAddressTaken) {
			return "", userErr("err.feed_taken")
		} else if err != nil {
			return "", err
		}
	}
	custom := store.Details{Title: title, Author: author, Description: description}
	if title == p.Feed.Title {
		custom.Title = ""
	}
	if author == p.Feed.Author {
		custom.Author = ""
	}
	if description == p.Feed.Description {
		custom.Description = ""
	}
	return translator(r).T("msg.details_saved"), w.DB.UpdateDetails(r.Context(), p.ID, custom)
}

// saveSettings changes how a podcast is followed.
func (w *web) saveSettings(r *http.Request) (string, error) {
	p, err := w.podcast(r)
	if err != nil {
		return "", err
	}
	refused := userErr("err.settings_refused", store.MaxNewPerCheckLimit)
	max, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("max")))
	if err != nil {
		return "", refused
	}
	every, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue("frequence")))
	if err != nil {
		return "", refused
	}
	set := store.Settings{
		Mode: store.DownloadMode(r.PostFormValue("mode")), MaxNewPerCheck: max, CheckEvery: time.Duration(every) * time.Minute,
	}
	if set.Mode == store.ModeAuto { // the rule that limits the copies only lives in the automatic mode
		set.KeepLast, set.DeletePlayedOnly = p.KeepLast, p.DeletePlayedOnly
	}
	err = w.UpdateSettings(r.Context(), p.ID, set)
	if errors.Is(err, store.ErrInvalidSettings) {
		return "", refused
	}
	return translator(r).T("msg.settings_saved"), err
}

// uploadCover replaces the cover of a podcast with an image of the owner. The cover it
// had stays in the podcast folder.
func (w *web) uploadCover(r *http.Request) (string, error) {
	p, err := w.podcast(r)
	if err != nil {
		return "", err
	}
	f, _, err := r.FormFile("image")
	if err != nil {
		return "", userErr("err.image_missing")
	}
	defer f.Close()
	image, err := io.ReadAll(io.LimitReader(f, largestCover+1))
	switch {
	case err != nil:
		return "", err
	case len(image) == 0:
		return "", userErr("err.image_missing")
	case len(image) > largestCover:
		return "", userErr("err.image_too_big")
	}
	if err := w.Files.Check(); err != nil {
		return "", err
	}
	slug, err := w.DB.EnsureSlug(r.Context(), p.ID, downloads.Slug(p.Title))
	if err != nil {
		return "", err
	}
	if _, err := w.Files.ReplaceImage(slug+"/cover", image, time.Now()); err != nil {
		if errors.Is(err, downloads.ErrNotAnImage) {
			return "", userErr("err.image_unknown")
		}
		return "", err
	}
	return translator(r).T("msg.cover_saved"), nil
}

// saveGroupsOption turns on or off the sorting of the episodes of a podcast in groups.
func (w *web) saveGroupsOption(r *http.Request) (string, error) {
	p, err := w.podcast(r)
	if err != nil {
		return "", err
	}
	on := r.PostFormValue("actif") == "oui"
	if err := w.DB.SetGroupsEnabled(r.Context(), p.ID, on); err != nil {
		return "", err
	}
	if on {
		return translator(r).T("msg.groups_on"), nil
	}
	return translator(r).T("msg.groups_off"), nil
}

// createGroups makes the groups the owner ticked in the result of the analysis.
func (w *web) createGroups(rw http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		w.answer(rw, r, "/", "", err)
		return
	}
	to := fmt.Sprintf("/podcasts/%d/modifier?onglet=groupes", id)
	const most = 100
	n, _ := strconv.Atoi(r.PostFormValue("n"))
	var wanted []store.NewGroup
	for i := range min(max(n, 0), most) {
		if r.PostFormValue(fmt.Sprintf("garder-%d", i)) == "" {
			continue
		}
		wanted = append(wanted, store.NewGroup{
			Name: r.PostFormValue(fmt.Sprintf("nom-%d", i)),
			Rule: store.Rule{Kind: store.RuleKind(r.PostFormValue(fmt.Sprintf("genre-%d", i))), Value: r.PostFormValue(fmt.Sprintf("valeur-%d", i))},
		})
	}
	if len(wanted) == 0 {
		w.answer(rw, r, to, "", userErr("err.groups_none"))
		return
	}
	created, err := w.DB.AddGroups(r.Context(), id, wanted...)
	if errors.Is(err, store.ErrInvalidGroup) {
		err = userErr("err.groups_refused")
	}
	w.answer(rw, r, to, translator(r).N("msg.groups_created", len(created)), err)
}

// saveGroup renames a group and chooses what happens to its episodes.
func (w *web) saveGroup(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	var mode *store.DownloadMode
	if m := store.DownloadMode(r.PostFormValue("mode")); m != "" {
		mode = &m
	}
	refused := userErr("err.group_refused")
	if mode != nil && !mode.Valid() {
		return "", refused
	}
	if err := w.DB.RenameGroup(r.Context(), id, r.PostFormValue("nom")); err != nil {
		if errors.Is(err, store.ErrInvalidGroup) {
			return "", refused
		}
		return "", err
	}
	return translator(r).T("msg.group_saved"), w.DB.SetGroupMode(r.Context(), id, mode)
}

// deleteGroup removes a group; its episodes and their files stay.
func (w *web) deleteGroup(r *http.Request) (string, error) {
	id, err := pathID(r)
	if err != nil {
		return "", err
	}
	return translator(r).T("msg.group_deleted"), w.DB.DeleteGroup(r.Context(), id)
}
