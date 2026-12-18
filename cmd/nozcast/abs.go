package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Antemeri/nozcast/internal/absimport"
	"github.com/Antemeri/nozcast/internal/store"
)

// parseABS reads the arguments of nozcast abs. Without --copy, nothing is copied.
func parseABS(params []string) (command, error) {
	usage := errors.New("usage: nozcast abs [--copy <title> | --copy-all] <absdatabase.sqlite> <podcasts folder>")
	var title string
	var all bool
	switch {
	case len(params) == 4 && params[0] == "--copy":
		title, params = params[1], params[2:]
	case len(params) == 3 && params[0] == "--copy-all":
		all, params = true, params[1:]
	}
	if len(params) != 2 || strings.HasPrefix(params[0], "-") {
		return nil, usage
	}
	return func(ctx context.Context, a app) error {
		source, err := absimport.Open(ctx, params[0], params[1])
		if err != nil {
			return err
		}
		defer source.Close()
		podcasts, err := source.Podcasts(ctx)
		if err != nil {
			return err
		}
		if title == "" && !all {
			return listABS(ctx, a, podcasts)
		}
		return copyABS(ctx, a, podcasts, title)
	}, nil
}

// listABS compares Audiobookshelf with the downloads folder.
func listABS(ctx context.Context, a app, podcasts []absimport.Podcast) error {
	tw := tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PODCAST\tEPISODES\tSIZE\tMISSING FILES\tALREADY IN NOZCAST")
	var episodes int
	var size int64
	for _, p := range podcasts {
		downloaded := 0
		if known, err := a.db.PodcastByFeedURL(ctx, p.Podcast.FeedURL); err == nil {
			if _, downloaded, err = a.db.ListEpisodeViews(ctx, store.EpisodeFilter{PodcastID: known.ID, State: store.StateDownloaded, Limit: 1}); err != nil {
				return err
			}
		} else if !errors.Is(err, store.ErrPodcastNotFound) {
			return err
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\t%d\t%d\n", p.Podcast.Title, len(p.Episodes), gigabytes(p.Size), p.Missing, downloaded)
		episodes += len(p.Episodes)
		size += p.Size
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(a.out, "Total: %d podcasts, %d episodes, %s. Nothing was copied.\n", len(podcasts), episodes, gigabytes(size))
	return err
}

// copyABS copies the podcast with this title, or all of them without a title.
func copyABS(ctx context.Context, a app, podcasts []absimport.Podcast, title string) error {
	files, err := openDownloads(ctx, a.cfg, a.db)
	if err != nil {
		return err
	}
	done := 0
	for _, p := range podcasts {
		if title != "" && store.Fold(p.Podcast.Title) != store.Fold(title) {
			continue
		}
		done++
		fmt.Fprintf(a.out, "%s: %d episodes, %s\n", p.Podcast.Title, len(p.Episodes), gigabytes(p.Size))
		res, err := absimport.Copy(ctx, a.db, files, p, absimport.Options{
			MinFreeBytes: a.cfg.MinFreeBytes,
			Progress: func(done, total int) {
				if done%25 == 0 && done < total {
					fmt.Fprintf(a.out, "  %d/%d\n", done, total)
				}
			},
		}, time.Now())
		for _, problem := range res.Problems {
			fmt.Fprintf(a.out, "  to check: %v\n", problem)
		}
		fmt.Fprintf(a.out, "  copied: %d, already there: %d\n", res.Copied, res.Known)
		if err != nil {
			return fmt.Errorf("%s: %w", p.Podcast.Title, err)
		}
	}
	if done == 0 {
		return fmt.Errorf("no podcast called %q in Audiobookshelf", title)
	}
	return nil
}

func gigabytes(size int64) string {
	return strings.Replace(fmt.Sprintf("%.1f Go", float64(size)/1e9), ".", ",", 1)
}
