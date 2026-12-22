package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/Antemeri/nozcast/internal/auth"
	"github.com/Antemeri/nozcast/internal/config"
	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/localrss"
	"github.com/Antemeri/nozcast/internal/scheduler"
	"github.com/Antemeri/nozcast/internal/store"
)

// app holds what the commands work with.
type app struct {
	cfg config.Config
	db  *store.Store
	log *slog.Logger
	out io.Writer
}

type command func(context.Context, app) error

// parseCommand returns the command described by args, or nil for the server.
// It checks the arguments first, so that a typo touches neither the database
// nor the network.
func parseCommand(args []string) (command, error) {
	if len(args) == 0 {
		return nil, nil
	}
	name, params := args[0], args[1:]
	switch name {
	case "add":
		if len(params) != 1 {
			return nil, fmt.Errorf("usage: nozcast add <url>")
		}
		return func(ctx context.Context, a app) error { return addPodcast(ctx, a, params[0]) }, nil
	case "podcasts":
		if len(params) != 0 {
			return nil, fmt.Errorf("usage: nozcast podcasts")
		}
		return listPodcasts, nil
	case "episodes":
		if len(params) != 1 {
			return nil, fmt.Errorf("usage: nozcast episodes <id>")
		}
		id, err := strconv.ParseInt(params[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a podcast id, see: nozcast podcasts", params[0])
		}
		return func(ctx context.Context, a app) error { return listEpisodes(ctx, a, id) }, nil
	case "downloads":
		if len(params) != 0 {
			return nil, fmt.Errorf("usage: nozcast downloads")
		}
		return listDownloads, nil
	case "retry":
		if len(params) != 1 {
			return nil, fmt.Errorf("usage: nozcast retry <id>")
		}
		id, err := strconv.ParseInt(params[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not an episode id, see: nozcast episodes", params[0])
		}
		return func(ctx context.Context, a app) error { return retryDownload(ctx, a, id) }, nil
	case "import":
		unsubscribed := len(params) > 0 && params[0] == "--unsubscribed"
		if unsubscribed {
			params = params[1:]
		}
		if len(params) != 1 {
			return nil, fmt.Errorf("usage: nozcast import [--unsubscribed] <file.opml>")
		}
		return func(ctx context.Context, a app) error { return importOPML(ctx, a, params[0], unsubscribed) }, nil
	case "export":
		local := len(params) > 0 && params[0] == "--local"
		if local {
			params = params[1:]
		}
		if len(params) > 1 {
			return nil, fmt.Errorf("usage: nozcast export [--local] [file.opml]")
		}
		target := ""
		if len(params) == 1 {
			target = params[0]
		}
		return func(ctx context.Context, a app) error { return exportOPML(ctx, a, local, target) }, nil
	case "subscribe":
		if len(params) != 1 {
			return nil, fmt.Errorf("usage: nozcast subscribe <id>")
		}
		id, err := strconv.ParseInt(params[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a podcast id, see: nozcast podcasts", params[0])
		}
		return func(ctx context.Context, a app) error { return subscribePodcast(ctx, a, id) }, nil
	case "feed":
		renew := len(params) > 0 && params[0] == "--new"
		if renew {
			params = params[1:]
		}
		if len(params) != 1 {
			return nil, fmt.Errorf("usage: nozcast feed [--new] <id>")
		}
		id, err := strconv.ParseInt(params[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a podcast id, see: nozcast podcasts", params[0])
		}
		return func(ctx context.Context, a app) error { return showFeed(ctx, a, id, renew) }, nil
	case "abs":
		return parseABS(params)
	case "rebuild", "check":
		if len(params) != 0 {
			return nil, fmt.Errorf("usage: nozcast %s", name)
		}
		if name == "check" {
			return checkDownloads, nil
		}
		return rebuild, nil
	case "backup":
		if len(params) != 1 {
			return nil, fmt.Errorf("usage: nozcast backup <file>")
		}
		return func(ctx context.Context, a app) error { return backup(ctx, a, params[0]) }, nil
	case "password":
		if len(params) > 1 {
			return nil, fmt.Errorf("usage: nozcast password [name]")
		}
		name := ""
		if len(params) == 1 {
			name = params[0]
		}
		return func(ctx context.Context, a app) error { return resetPassword(ctx, a, name) }, nil
	case "refresh":
		if len(params) > 1 {
			return nil, fmt.Errorf("usage: nozcast refresh [id]")
		}
		var id int64
		if len(params) == 1 {
			var err error
			if id, err = strconv.ParseInt(params[0], 10, 64); err != nil || id < 1 {
				return nil, fmt.Errorf("%q is not a podcast id, see: nozcast podcasts", params[0])
			}
		}
		return func(ctx context.Context, a app) error { return refreshPodcasts(ctx, a, id) }, nil
	default:
		return nil, fmt.Errorf("unknown command %q, see: nozcast help", name)
	}
}

// scheduler returns what subscribes to feeds and checks them.
func (a app) scheduler(ctx context.Context) (*scheduler.Scheduler, error) {
	files, err := openDownloads(ctx, a.cfg, a.db)
	if err != nil {
		return nil, err
	}
	sched := scheduler.New(a.db, files, a.log, userAgent(), a.cfg.RefreshInterval).WithDirectory(directory.New(userAgent()))
	if testLocalHTTP {
		sched.WithClient(feeds.NewClient(userAgent()))
	}
	return sched, nil
}

// Enabled only by commands_test.go so CLI/server tests can reach httptest.NewServer on 127.0.0.1.
var testLocalHTTP bool

func addPodcast(ctx context.Context, a app, feedURL string) error {
	sched, err := a.scheduler(ctx)
	if err != nil {
		return err
	}
	res, err := sched.Add(ctx, feedURL)
	if err != nil {
		return err
	}
	return printResult(a, res)
}

// subscribePodcast subscribes to a podcast that is known; on a subscribed one it is a mere check.
// The episodes the feed already holds are listed, not downloaded.
func subscribePodcast(ctx context.Context, a app, podcastID int64) error {
	p, err := a.db.GetPodcast(ctx, podcastID)
	if err != nil {
		return err
	}
	sched, err := a.scheduler(ctx)
	if err != nil {
		return err
	}
	var res scheduler.Result
	if p.Subscribed {
		res, err = sched.Refresh(ctx, p)
	} else {
		res, err = sched.Subscribe(ctx, p)
	}
	if err != nil {
		return err
	}
	return printResult(a, res)
}

func printResult(a app, res scheduler.Result) error {
	_, err := fmt.Fprintf(a.out, "Podcast %d: %s\nEpisodes added: %d, updated: %d\n",
		res.Podcast.ID, res.Podcast.Title, res.Added, res.Updated)
	return err
}

func notSubscribedError(p store.Podcast) error {
	return fmt.Errorf("%s is not subscribed, to subscribe: nozcast subscribe %d", p.Title, p.ID)
}

// exportOPML writes the library podcasts as OPML 2.0 to file, or stdout when file is empty.
func exportOPML(ctx context.Context, a app, local bool, file string) error {
	lib := library.New(a.db, nil, nil, library.Options{PublicURL: a.cfg.PublicURL})
	defer lib.Close()
	data, err := lib.ExportOPML(ctx, local)
	if err != nil {
		return err
	}
	if file == "" {
		_, err = a.out.Write(data)
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

// importOPML adds the podcasts of an OPML file and subscribes to them, or leaves them
// unsubscribed and without episodes when unsubscribed is set.
func importOPML(ctx context.Context, a app, file string, unsubscribed bool) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if unsubscribed {
		added, known, err := library.New(a.db, nil, nil, library.Options{}).ImportUnsubscribed(ctx, data)
		if err != nil {
			return err
		}
		return printImport(a, added, known, 0)
	}
	subs, err := feeds.ParseOPML(data)
	if err != nil {
		return err
	}
	sched, err := a.scheduler(ctx)
	if err != nil {
		return err
	}

	var added, known, failed int
	for i, sub := range subs {
		res, err := sched.Add(ctx, sub.FeedURL)
		if ctx.Err() != nil {
			return ctx.Err() // interrupted: importing again goes on from there
		}
		fmt.Fprintf(a.out, "[%d/%d] ", i+1, len(subs))
		switch {
		case err != nil:
			failed++
			fmt.Fprintf(a.out, "failed: %s (%v)\n", sub.Title, err)
		case res.New:
			added++
			fmt.Fprintf(a.out, "added: %s (%d episodes)\n", res.Podcast.Title, res.Added)
		default:
			known++
			fmt.Fprintf(a.out, "already there: %s\n", res.Podcast.Title)
		}
	}
	return printImport(a, added, known, failed)
}

func printImport(a app, added, known, failed int) error {
	_, err := fmt.Fprintf(a.out, "Added: %d, already there: %d, failed: %d\n", added, known, failed)
	return err
}

// showFeed prints the address of the local feed, which is a secret: it belongs on
// stdout, never in the log.
func showFeed(ctx context.Context, a app, podcastID int64, renew bool) error {
	p, err := a.db.GetPodcast(ctx, podcastID)
	if err != nil {
		return err
	}
	token, err := a.db.FeedToken(ctx, podcastID, renew)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(a.out, "Local feed of %s (secret address, do not share):\n%s\n", p.Title, a.cfg.PublicURL+localrss.FeedPath(token))
	return err
}

// rebuild fills an empty database from the downloads folder.
func rebuild(ctx context.Context, a app) error {
	res, err := library.Rebuild(ctx, a.db, downloads.New(a.cfg.DownloadsDir), time.Now())
	if err != nil {
		return err
	}
	for _, problem := range res.Problems {
		fmt.Fprintf(a.out, "to check: %v\n", problem)
	}
	_, err = fmt.Fprintf(a.out, "Recovered: %d podcasts, %d episodes, %d of them downloaded.\n"+
		"The account, the listening positions and the addresses of the local feeds are not in the downloaded files: only a backup of the database keeps them.\n",
		res.Podcasts, res.Episodes, res.Downloaded)
	return err
}

// checkDownloads compares the downloaded files with what was downloaded.
func checkDownloads(ctx context.Context, a app) error {
	checked, problems, err := library.CheckDownloads(ctx, a.db, downloads.New(a.cfg.DownloadsDir), func(done, total int) {
		if done%100 == 0 && done < total {
			fmt.Fprintf(a.out, "%d/%d files read\n", done, total)
		}
	})
	if err != nil {
		return err
	}
	for _, p := range problems {
		fmt.Fprintf(a.out, "episode %d: %s (%s)\n", p.EpisodeID, p.Reason, p.Path)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d of %d downloaded files have a problem", len(problems), checked)
	}
	_, err = fmt.Fprintf(a.out, "Files checked: %d, all intact.\n", checked)
	return err
}

// backup copies the database, also while the server is running.
func backup(ctx context.Context, a app, file string) error {
	if err := a.db.Backup(ctx, file); err != nil {
		return err
	}
	_, err := fmt.Fprintf(a.out, "Database backed up to %s. This file holds the secret addresses of the local feeds: keep it to yourself.\n", file)
	return err
}

// resetPassword prints a new password, for someone who has access to the server
// but not to the account. Without an account, name is the one to create, as an
// administrator. Otherwise it names the account to reset: by default the first
// administrator.
func resetPassword(ctx context.Context, a app, name string) error {
	accounts := auth.New(a.db)
	ready, err := accounts.HasAccount(ctx)
	if err != nil {
		return err
	}
	if !ready {
		if name == "" {
			name = "admin" // the first account, when nobody chose a name
		}
		if err := accounts.CreateAccount(ctx, name, rand.Text()); err != nil {
			return err
		}
	}
	user, err := whoseAccount(ctx, accounts, name)
	if err != nil {
		return err
	}
	password, err := accounts.ResetPassword(ctx, user.ID)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(a.out, "Name: %s\nPassword: %s\nChange it in the settings of the web interface. Every device of this account is signed out.\n", user.Name, password)
	return err
}

// whoseAccount finds the account named name, or the first enabled administrator when there is no name.
func whoseAccount(ctx context.Context, accounts *auth.Service, name string) (store.User, error) {
	if name != "" {
		user, err := accounts.UserByName(ctx, name)
		if errors.Is(err, store.ErrUserNotFound) {
			return store.User{}, fmt.Errorf("no account named %q", name)
		}
		return user, err
	}
	users, err := accounts.Users(ctx)
	if err != nil {
		return store.User{}, err
	}
	for _, u := range users {
		if u.Admin && !u.Disabled {
			return u, nil
		}
	}
	return store.User{}, errors.New("no active administrator: give the name of an account")
}

// refreshPodcasts checks all active podcasts, or a single one when podcastID is not 0.
func refreshPodcasts(ctx context.Context, a app, podcastID int64) error {
	sched, err := a.scheduler(ctx)
	if err != nil {
		return err
	}
	var podcasts []store.Podcast
	if podcastID == 0 {
		podcasts, err = a.db.ListPodcasts(ctx)
	} else {
		podcasts = make([]store.Podcast, 1)
		podcasts[0], err = a.db.GetPodcast(ctx, podcastID)
	}
	if err != nil {
		return err
	}

	for _, p := range podcasts {
		if !p.Subscribed && podcastID != 0 {
			return notSubscribedError(p)
		}
		if !p.Subscribed {
			continue
		}
		res, err := sched.Refresh(ctx, p)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil && podcastID != 0:
			return err
		case err != nil:
			fmt.Fprintf(a.out, "%s: failed (%v)\n", p.Title, err)
		case res.NotModified:
			fmt.Fprintf(a.out, "%s : rien de nouveau\n", p.Title)
		default:
			fmt.Fprintf(a.out, "%s: episodes added: %d, updated: %d, to download: %d\n", p.Title, res.Added, res.Updated, res.Queued)
		}
	}
	return nil
}

func listPodcasts(ctx context.Context, a app) error {
	podcasts, err := a.db.ListPodcasts(ctx)
	if err != nil {
		return err
	}
	if len(podcasts) == 0 {
		_, err := fmt.Fprintln(a.out, "No podcast. To add one: nozcast add <url>")
		return err
	}
	w := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tEPISODES\tCHECKED\tMODE\tTITLE\tNOTE")
	for _, p := range podcasts {
		checked, remark := formatMoment(p.LastFetchedAt), ""
		mode := string(p.DownloadMode)
		if !p.Subscribed {
			checked, mode = "unsubscribed", "-"
		} else if p.LastError != "" {
			remark = fmt.Sprintf("%s, next try %s", p.LastError, formatMoment(p.NextFetchAt))
		}
		fmt.Fprintf(w, "%d\t%d\t%s\t%s\t%s\t%s\n", p.ID, p.EpisodeCount, checked, mode, p.Title, remark)
	}
	return w.Flush() // reports any error of the writes above
}

func listEpisodes(ctx context.Context, a app, podcastID int64) error {
	episodes, err := a.db.ListEpisodes(ctx, podcastID)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tDATE\tLENGTH\tTITLE")
	for _, e := range episodes {
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\n", e.ID, formatDate(e.PublishedAt), formatDuration(e.DurationSeconds), e.Title)
	}
	return w.Flush()
}

func listDownloads(ctx context.Context, a app) error {
	downloads, err := a.db.ListDownloads(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSTATUS\tSIZE\tDATE\tTITLE\tNOTE")
	for _, d := range downloads {
		size := "?"
		if d.Size > 0 {
			size = fmt.Sprintf("%.1f Mo", float64(d.Size)/1e6)
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\n", d.Episode.ID, formatStatus(d), size,
			formatDate(d.Episode.PublishedAt), d.Episode.Title, d.LastError)
	}
	return w.Flush()
}

func retryDownload(ctx context.Context, a app, episodeID int64) error {
	if err := a.db.RetryDownload(ctx, episodeID); err != nil {
		return err
	}
	_, err := fmt.Fprintf(a.out, "Episode %d put back in the queue: the server takes care of it if it is running.\n", episodeID)
	return err
}

func formatStatus(d store.Download) string {
	switch {
	case d.Status == store.DownloadDone:
		return "done"
	case d.Status == store.DownloadFailed:
		return "failed"
	case !d.NextAttemptAt.IsZero():
		return "next try " + formatMoment(d.NextAttemptAt)
	default:
		return "pending"
	}
}

// formatMoment writes a recent or coming date with its time.
func formatMoment(t time.Time) string { return t.Local().Format("02/01 15:04") }

func formatDate(t time.Time) string {
	if t.IsZero() {
		return "?"
	}
	return t.Local().Format(time.DateOnly)
}

// formatDuration writes "MM:SS" or "H:MM:SS", and "?" when the duration is unknown.
func formatDuration(seconds int) string {
	if seconds == 0 {
		return "?"
	}
	h, m, s := seconds/3600, seconds/60%60, seconds%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}
