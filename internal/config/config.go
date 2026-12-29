// Package config reads and validates the server settings from NOZCAST_* environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config holds the validated settings of the server.
type Config struct {
	Addr         string     // listen address, e.g. ":8080"
	DataDir      string     // SQLite database; must be on a local disk, never on SMB/NFS
	DownloadsDir string     // root of the podcast downloads folder
	PublicURL    string     // base URL seen by clients, without trailing slash
	LogFormat    string     // "text" or "json"
	LogLevel     slog.Level // minimum level written to the log

	MinFreeBytes int64 // downloads pause when the downloads disk has less free space

	RefreshInterval time.Duration // between two checks of a feed

	BackupKeep int // daily database backups kept in DataDir/backups; 0 turns them off

	ExploreCountries string // countries whose charts the Explore page shows, comma separated, the first is the default

	NotifyURL     string // where to tell that a feed seems gone, a secret; empty: nowhere, the home page shows it anyway
	FeedAlertDays int    // days a feed has to fail, without a good check, for that

	PodcastIndexKey    string // optional API key for Podcast Index directory search
	PodcastIndexSecret string // matching secret; never logged or shown in errors

	AutoDelete bool // the rules that limit the copies of a podcast may delete audio files; off by default

	UpdateCheck bool // ask GitHub once a day whether a newer version is out

	TrustedProxies []netip.Prefix // reverse proxies allowed to supply X-Forwarded-For; empty trusts none
}

// Load builds a Config from getenv, usually os.Getenv.
// It reports every invalid variable at once rather than stopping at the first one.
func Load(getenv func(string) string) (Config, error) {
	get := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}

	cfg := Config{
		Addr:         get("NOZCAST_ADDR", ":8080"),
		DataDir:      get("NOZCAST_DATA_DIR", ""),
		DownloadsDir: get("NOZCAST_DOWNLOADS_DIR", ""),
		PublicURL:    strings.TrimRight(get("NOZCAST_PUBLIC_URL", ""), "/"),
		LogFormat:    get("NOZCAST_LOG_FORMAT", "json"),
	}

	var errs []error
	check := func(key string, err error) {
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", key, err))
		}
	}
	_, _, err := net.SplitHostPort(cfg.Addr)
	check("NOZCAST_ADDR", err)
	check("NOZCAST_DATA_DIR", checkDir(cfg.DataDir))
	check("NOZCAST_DOWNLOADS_DIR", checkDir(cfg.DownloadsDir))
	check("NOZCAST_PUBLIC_URL", checkPublicURL(cfg.PublicURL))
	check("NOZCAST_LOG_FORMAT", checkLogFormat(cfg.LogFormat))
	check("NOZCAST_LOG_LEVEL", cfg.LogLevel.UnmarshalText([]byte(get("NOZCAST_LOG_LEVEL", "info"))))

	minFreeGB, err := parseCount(get("NOZCAST_MIN_FREE_GB", "10"))
	check("NOZCAST_MIN_FREE_GB", err)
	cfg.MinFreeBytes = int64(minFreeGB) * 1_000_000_000

	cfg.RefreshInterval, err = parseInterval(get("NOZCAST_REFRESH_INTERVAL", "1h"))
	check("NOZCAST_REFRESH_INTERVAL", err)

	cfg.BackupKeep, err = parseCount(get("NOZCAST_BACKUP_KEEP", "7"))
	check("NOZCAST_BACKUP_KEEP", err)

	cfg.ExploreCountries, err = parseCountries(get("NOZCAST_EXPLORE_COUNTRIES", "fr"))
	check("NOZCAST_EXPLORE_COUNTRIES", err)

	cfg.NotifyURL = get("NOZCAST_NOTIFY_URL", "")
	if cfg.NotifyURL != "" {
		if u, err := url.Parse(cfg.NotifyURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			check("NOZCAST_NOTIFY_URL", errors.New("is not an http(s) address")) // never the value: it is a secret
		}
	}
	cfg.FeedAlertDays, err = parseCount(get("NOZCAST_FEED_ALERT_DAYS", "3"))
	if err == nil && (cfg.FeedAlertDays < 1 || cfg.FeedAlertDays > 365) {
		err = fmt.Errorf("%d is not a number of days from 1 to 365", cfg.FeedAlertDays)
	}
	check("NOZCAST_FEED_ALERT_DAYS", err)

	cfg.PodcastIndexKey = strings.TrimSpace(get("NOZCAST_PODCASTINDEX_KEY", ""))
	cfg.PodcastIndexSecret = strings.TrimSpace(get("NOZCAST_PODCASTINDEX_SECRET", ""))
	if (cfg.PodcastIndexKey == "") != (cfg.PodcastIndexSecret == "") {
		check("NOZCAST_PODCASTINDEX_KEY", errors.New("must be set together with NOZCAST_PODCASTINDEX_SECRET"))
	}

	cfg.AutoDelete, err = parseSwitch(get("NOZCAST_AUTO_DELETE", "false"))
	check("NOZCAST_AUTO_DELETE", err)

	cfg.UpdateCheck, err = parseSwitch(get("NOZCAST_UPDATE_CHECK", "true"))
	check("NOZCAST_UPDATE_CHECK", err)

	cfg.TrustedProxies, err = parsePrefixes(get("NOZCAST_TRUSTED_PROXIES", ""))
	check("NOZCAST_TRUSTED_PROXIES", err)

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// checkDir requires an existing directory and never creates it: a missing
// downloads directory may mean that the NAS is not mounted.
func checkDir(path string) error {
	if path == "" {
		return errors.New("required")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", path)
	}
	return nil
}

func checkPublicURL(raw string) error {
	if raw == "" {
		return errors.New("required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%q is not an absolute http(s) URL", raw)
	}
	return nil
}

// parseCount reads a number from 0 to a million, which keeps gigabytes far from overflowing.
// parseSwitch reads a yes or a no, and nothing else: a typo must not turn a deletion on.
func parseSwitch(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "true", "1", "yes", "on":
		return true, nil
	case "false", "0", "no", "off", "":
		return false, nil
	}
	return false, errors.New("must be true or false")
}

func parseCount(text string) (int, error) {
	n, err := strconv.Atoi(text)
	if err != nil || n < 0 || n > 1_000_000 {
		return 0, fmt.Errorf("%q is not a number from 0 to 1000000", text)
	}
	return n, nil
}

// parseInterval reads a duration such as "1h" or "90m", long enough to spare the podcast hosts.
func parseInterval(text string) (time.Duration, error) {
	d, err := time.ParseDuration(text)
	if err != nil || d < 5*time.Minute {
		return 0, fmt.Errorf(`%q is not a duration of at least 5 minutes, such as "1h" or "30m"`, text)
	}
	return d, nil
}

func checkLogFormat(format string) error {
	if format != "text" && format != "json" {
		return fmt.Errorf(`%q is neither "text" nor "json"`, format)
	}
	return nil
}

// parseCountries reads two-letter country codes separated by commas, in lower case and without repeats.
func parseCountries(text string) (string, error) {
	var codes []string
	for _, code := range strings.Split(text, ",") {
		code = strings.ToLower(strings.TrimSpace(code))
		if len(code) != 2 || code[0] < 'a' || code[0] > 'z' || code[1] < 'a' || code[1] > 'z' {
			return "", fmt.Errorf("%q is not a two-letter country code such as fr", code)
		}
		if !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	return strings.Join(codes, ","), nil
}

// parsePrefixes reads comma-separated IP addresses or CIDR ranges (e.g. "127.0.0.1,172.16.0.0/12").
func parsePrefixes(text string) ([]netip.Prefix, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for _, part := range strings.Split(text, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			p, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, fmt.Errorf("%q is not a valid IP or CIDR range", part)
			}
			out = append(out, p.Masked())
		} else {
			addr, err := netip.ParseAddr(part)
			if err != nil {
				return nil, fmt.Errorf("%q is not a valid IP or CIDR range", part)
			}
			addr = addr.Unmap()
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return out, nil
}
