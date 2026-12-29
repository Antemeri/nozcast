// Command nozcast runs the Nozcast podcast server.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // time zones for TZ: the Docker image has none

	"github.com/Antemeri/nozcast/internal/api"
	"github.com/Antemeri/nozcast/internal/auth"
	daily "github.com/Antemeri/nozcast/internal/backup"
	"github.com/Antemeri/nozcast/internal/config"
	"github.com/Antemeri/nozcast/internal/directory"
	"github.com/Antemeri/nozcast/internal/downloader"
	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/library"
	"github.com/Antemeri/nozcast/internal/localrss"
	"github.com/Antemeri/nozcast/internal/notify"
	"github.com/Antemeri/nozcast/internal/scheduler"
	"github.com/Antemeri/nozcast/internal/server"
	"github.com/Antemeri/nozcast/internal/store"
	"github.com/Antemeri/nozcast/internal/updates"
	"github.com/Antemeri/nozcast/internal/web"
)

// version is set at build time, see the Makefile.
var version = "dev"

// main only turns the error of run into an exit code, so that run stays testable.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "nozcast: %v\n", err)
		os.Exit(1)
	}
}

const usage = `Usage:
  nozcast                  start the server
  nozcast add <url>        add a podcast and its episodes, or update them; the address is the one of
                           its feed, of its page on Apple Podcasts or of its website
  nozcast import [--unsubscribed] <file.opml>
                           add the podcasts of an OPML export and subscribe to them; with --unsubscribed, without a subscription or episodes
  nozcast export [--local] [file.opml]
                           export the library as OPML 2.0 (stdout if no file given); with --local, use the local Nozcast RSS feeds
  nozcast subscribe <id>   subscribe to a known podcast: list its episodes (without downloading them), then follow its feed
  nozcast refresh [id]     check all the feeds now, or the one of a podcast
  nozcast podcasts         list the podcasts and the state of their feed
  nozcast episodes <id>    list the episodes of a podcast, newest first
  nozcast feed [--new] <id>
                           give the local feed address of a podcast, to subscribe to from a podcast app;
                           with --new, change this address and disable the old one
  nozcast downloads        list the downloads and their state
  nozcast retry <id>       put an episode back in the download queue
  nozcast password [name]  give a new password to the named account (the first administrator by default), or create the first account
  nozcast abs <database> <folder>
                           compare the podcasts of Audiobookshelf (absdatabase.sqlite and the podcasts folder)
                           with the downloaded episodes, without copying anything
  nozcast abs --copy <title> <database> <folder>
                           copy the episodes of this podcast to the downloads folder; --copy-all for all the podcasts
  nozcast check            read all the downloaded episodes again and report the ones that are missing or damaged
  nozcast backup <file>    back up the database, even while the server is running
  nozcast rebuild          fill an empty database from the downloaded files
  nozcast health           succeed if the server answers (for the Docker health check)
  nozcast help             show this help
`

// run executes the command in args, or the server when there is none, and
// blocks until it is done or ctx is cancelled.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	if len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help") {
		_, err := io.WriteString(stdout, usage)
		return err
	}
	if len(args) == 1 && args[0] == "health" {
		return checkHealth(ctx, getenv)
	}
	cmd, err := parseCommand(args)
	if err != nil {
		return err
	}

	cfg, err := config.Load(getenv)
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	db, err := store.Open(ctx, filepath.Join(cfg.DataDir, "nozcast.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	if cmd == nil {
		return serve(ctx, cfg, db, newLogger(stdout, cfg))
	}
	// stdout is for the result of the command, so its log goes to stderr.
	return cmd(ctx, app{cfg: cfg, db: db, log: newLogger(stderr, cfg), out: stdout})
}

// openDownloads returns the downloads folder, marking it as such the first time. Once the
// database knows of downloaded podcasts, a missing marker means a missing disk.
func openDownloads(ctx context.Context, cfg config.Config, db *store.Store) (*downloads.Folder, error) {
	files := downloads.New(cfg.DownloadsDir)
	missing := files.Check()
	if missing == nil {
		_ = files.UpgradeMarker() // best effort: the old name is still recognised
		return files, nil
	}
	used, err := db.DownloadsUsed(ctx)
	if err != nil {
		return nil, err
	}
	if used {
		return nil, missing
	}
	return files, files.Mark()
}

// serve runs the HTTP server, the feed checks and the downloads until ctx is cancelled.
func serve(ctx context.Context, cfg config.Config, db *store.Store, logger *slog.Logger) error {
	files, err := openDownloads(ctx, cfg, db)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	logger.Info("server started",
		"version", version,
		"addr", ln.Addr().String(),
		"public_url", cfg.PublicURL,
		"data_dir", cfg.DataDir,
		"downloads_dir", cfg.DownloadsDir,
		"refresh_interval", cfg.RefreshInterval.String(),
		"backup_keep", cfg.BackupKeep,
		"auto_delete", cfg.AutoDelete,
		"update_check", cfg.UpdateCheck,
	)

	// The background work stops with the server, whatever makes it stop.
	ctx, stop := context.WithCancel(ctx)
	var background sync.WaitGroup
	find := directory.New(userAgent()).WithCountries(strings.Split(cfg.ExploreCountries, ",")...).WithPodcastIndex(cfg.PodcastIndexKey, cfg.PodcastIndexSecret) // one for the web page, the API and the scheduler: they remember the same answers
	sched := scheduler.New(db, files, logger, userAgent(), cfg.RefreshInterval).WithDirectory(find)
	downloads := downloader.New(db, files, logger, downloader.Options{
		UserAgent: userAgent(), MinFreeBytes: cfg.MinFreeBytes,
	})
	if testLocalHTTP {
		sched.WithClient(feeds.NewClient(userAgent()))
		downloads.WithLocalClients()
	}
	sched.WithAutoDelete(cfg.AutoDelete)
	if cfg.NotifyURL != "" {
		sched.WithAlerts(time.Duration(cfg.FeedAlertDays)*24*time.Hour, notify.New(cfg.NotifyURL, userAgent()))
	}
	background.Go(func() { sched.Run(ctx) })
	background.Go(func() { downloads.Run(ctx) })
	if cfg.BackupKeep > 0 {
		saves := daily.New(db, filepath.Join(cfg.DataDir, "backups"), cfg.BackupKeep, logger)
		background.Go(func() { saves.Run(ctx) })
	}
	var news *updates.Checker // nil: nothing is asked and nothing is counted
	if cfg.UpdateCheck && updates.Published(version) {
		news = updates.New(version, userAgent(), cfg.DataDir, logger)
		background.Go(func() { news.Run(ctx) })
	}
	defer background.Wait()
	defer stop() // runs before Wait: deferred calls go from last to first

	accounts := auth.New(db).WithTrustedProxies(cfg.TrustedProxies)
	lib := library.New(db, files, sched, library.Options{
		PublicURL: cfg.PublicURL, DataDir: cfg.DataDir, FeedAlertAfter: time.Duration(cfg.FeedAlertDays) * 24 * time.Hour,
		MinFreeBytes: cfg.MinFreeBytes, StartedAt: time.Now(), ThumbDir: filepath.Join(cfg.DataDir, "thumbs"), WaveformDir: filepath.Join(cfg.DataDir, "waveforms"),
		UserAgent: userAgent(), Downloading: downloads.Active, Updates: news,
	})
	if testLocalHTTP {
		lib.WithLocalClients()
	}
	defer lib.Close()
	handler, err := server.NewHandler(version, cfg.PublicURL, server.Routes{
		LocalRSS: localrss.NewHandler(db, files, logger, cfg.PublicURL),
		API:      api.NewHandler(lib, accounts, find, logger, version),
		Web:      web.NewHandler(lib, accounts, find, logger, version),
	})
	if err != nil {
		return err
	}
	if ready, err := accounts.HasAccount(ctx); err == nil && !ready {
		logger.Warn("no account yet: open the web interface from the local network to create it, or run nozcast password")
	}
	if err := server.Serve(ctx, ln, handler); err != nil {
		return fmt.Errorf("http server: %w", err)
	}
	logger.Info("server stopped")
	return nil
}

func userAgent() string { return "Nozcast/" + version }

func newLogger(w io.Writer, cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "text" {
		return slog.New(slog.NewTextHandler(w, opts))
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}
