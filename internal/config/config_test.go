package config

import (
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// validEnv returns a complete, valid environment backed by temporary directories.
func validEnv(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"NOZCAST_ADDR":          "127.0.0.1:9000",
		"NOZCAST_DATA_DIR":      t.TempDir(),
		"NOZCAST_DOWNLOADS_DIR": t.TempDir(),
		"NOZCAST_PUBLIC_URL":    "https://nozcast.example.org",
		"NOZCAST_LOG_FORMAT":    "text",
		"NOZCAST_LOG_LEVEL":     "debug",

		"NOZCAST_MIN_FREE_GB": "3",

		"NOZCAST_REFRESH_INTERVAL": "30m",
		"NOZCAST_BACKUP_KEEP":      "5",

		"NOZCAST_EXPLORE_COUNTRIES": "fr,us",

		"NOZCAST_NOTIFY_URL":      "https://ntfy.example.com/nozcast-alice",
		"NOZCAST_FEED_ALERT_DAYS": "5",

		"NOZCAST_AUTO_DELETE":  "true",
		"NOZCAST_UPDATE_CHECK": "false",
	}
}

func load(env map[string]string) (Config, error) {
	return Load(func(key string) string { return env[key] })
}

func TestLoadReadsEveryVariable(t *testing.T) {
	env := validEnv(t)

	got, err := load(env)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	want := Config{
		Addr:         "127.0.0.1:9000",
		DataDir:      env["NOZCAST_DATA_DIR"],
		DownloadsDir: env["NOZCAST_DOWNLOADS_DIR"],
		PublicURL:    "https://nozcast.example.org",
		LogFormat:    "text",
		LogLevel:     slog.LevelDebug,

		MinFreeBytes: 3_000_000_000,

		RefreshInterval: 30 * time.Minute,
		BackupKeep:      5,

		ExploreCountries: "fr,us",

		NotifyURL:     "https://ntfy.example.com/nozcast-alice",
		FeedAlertDays: 5,

		AutoDelete: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestTrustedProxies(t *testing.T) {
	env := validEnv(t)
	env["NOZCAST_TRUSTED_PROXIES"] = "127.0.0.1, 172.16.0.0/12"
	got, err := load(env)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("172.16.0.0/12")}
	if !reflect.DeepEqual(got.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, want %v", got.TrustedProxies, want)
	}
	env["NOZCAST_TRUSTED_PROXIES"] = "not-an-ip"
	if _, err := load(env); err == nil {
		t.Error("invalid NOZCAST_TRUSTED_PROXIES: want error")
	}
}

func TestLoadDefaults(t *testing.T) {
	env := validEnv(t)
	delete(env, "NOZCAST_ADDR")
	delete(env, "NOZCAST_LOG_FORMAT")
	delete(env, "NOZCAST_LOG_LEVEL")
	delete(env, "NOZCAST_MIN_FREE_GB")
	delete(env, "NOZCAST_REFRESH_INTERVAL")
	delete(env, "NOZCAST_BACKUP_KEEP")
	delete(env, "NOZCAST_NOTIFY_URL")
	delete(env, "NOZCAST_FEED_ALERT_DAYS")
	delete(env, "NOZCAST_AUTO_DELETE")
	delete(env, "NOZCAST_UPDATE_CHECK")

	got, err := load(env)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Addr != ":8080" {
		t.Errorf("Addr = %q, want %q", got.Addr, ":8080")
	}
	if got.LogFormat != "json" {
		t.Errorf("LogFormat = %q, want %q", got.LogFormat, "json")
	}
	if got.BackupKeep != 7 {
		t.Errorf("BackupKeep = %d, want 7 daily backups by default", got.BackupKeep)
	}
	if got.RefreshInterval != time.Hour {
		t.Errorf("RefreshInterval = %v, want 1h", got.RefreshInterval)
	}
	if got.MinFreeBytes != 10_000_000_000 {
		t.Errorf("MinFreeBytes = %d, want 10 GB", got.MinFreeBytes)
	}
	if got.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want %v", got.LogLevel, slog.LevelInfo)
	}
	if !got.UpdateCheck {
		t.Error("UpdateCheck = false, want it on by default")
	}
	if got.AutoDelete {
		t.Error("AutoDelete = true, want it off by default: nothing is deleted unless the owner turns it on")
	}
	if got.NotifyURL != "" || got.FeedAlertDays != 3 {
		t.Errorf("NotifyURL = %q, FeedAlertDays = %d, want no notification and 3 days", got.NotifyURL, got.FeedAlertDays)
	}
}

func TestLoadTrimsTrailingSlashOfPublicURL(t *testing.T) {
	env := validEnv(t)
	env["NOZCAST_PUBLIC_URL"] = "https://nozcast.example.org/"

	got, err := load(env)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if want := "https://nozcast.example.org"; got.PublicURL != want {
		t.Errorf("PublicURL = %q, want %q", got.PublicURL, want)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing")

	tests := []struct {
		name, key, value string
	}{
		{"address without port", "NOZCAST_ADDR", "localhost"},
		{"data dir not set", "NOZCAST_DATA_DIR", ""},
		{"data dir missing on disk", "NOZCAST_DATA_DIR", missing},
		{"downloads dir not set", "NOZCAST_DOWNLOADS_DIR", ""},
		{"downloads dir missing on disk", "NOZCAST_DOWNLOADS_DIR", missing},
		{"downloads dir is a file", "NOZCAST_DOWNLOADS_DIR", file},
		{"public URL not set", "NOZCAST_PUBLIC_URL", ""},
		{"public URL without scheme", "NOZCAST_PUBLIC_URL", "nozcast.example.org"},
		{"public URL with other scheme", "NOZCAST_PUBLIC_URL", "ftp://nozcast.example.org"},
		{"unknown log format", "NOZCAST_LOG_FORMAT", "xml"},
		{"unknown log level", "NOZCAST_LOG_LEVEL", "loud"},
		{"negative free space", "NOZCAST_MIN_FREE_GB", "-1"},
		{"huge free space", "NOZCAST_MIN_FREE_GB", "99999999999"},
		{"negative backups to keep", "NOZCAST_BACKUP_KEEP", "-1"},
		{"backups to keep not a number", "NOZCAST_BACKUP_KEEP", "week"},
		{"notification address without scheme", "NOZCAST_NOTIFY_URL", "ntfy.example.com/topic"},
		{"notification address with other scheme", "NOZCAST_NOTIFY_URL", "ftp://ntfy.example.com/topic"},
		{"no day to wait before an alert", "NOZCAST_FEED_ALERT_DAYS", "0"},
		{"alert days not a number", "NOZCAST_FEED_ALERT_DAYS", "soon"},
		{"auto delete not a yes or a no", "NOZCAST_AUTO_DELETE", "sometimes"},
		{"update check not a yes or a no", "NOZCAST_UPDATE_CHECK", "sometimes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv(t)
			env[tt.key] = tt.value

			_, err := load(env)
			if err == nil {
				t.Fatal("Load() error = nil, want an error")
			}
			if !strings.Contains(err.Error(), tt.key) {
				t.Errorf("error %q does not name %s", err, tt.key)
			}
		})
	}
}

func TestLoadReportsAllErrorsAtOnce(t *testing.T) {
	env := validEnv(t)
	env["NOZCAST_ADDR"] = "localhost"
	env["NOZCAST_LOG_FORMAT"] = "xml"

	_, err := load(env)
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
	for _, key := range []string{"NOZCAST_ADDR", "NOZCAST_LOG_FORMAT"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error %q does not name %s", err, key)
		}
	}
}

func TestLoadDoesNotCreateMissingDownloadsDir(t *testing.T) {
	env := validEnv(t)
	missing := filepath.Join(t.TempDir(), "unmounted")
	env["NOZCAST_DOWNLOADS_DIR"] = missing

	if _, err := load(env); err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Errorf("downloads dir was created, stat error = %v", err)
	}
}

func TestLoadRejectsBadRefreshIntervals(t *testing.T) {
	for _, value := range []string{"60", "soon", "-1h", "0", "4m"} { // hosts must not be asked too often
		env := validEnv(t)
		env["NOZCAST_REFRESH_INTERVAL"] = value
		if _, err := load(env); err == nil || !strings.Contains(err.Error(), "NOZCAST_REFRESH_INTERVAL") {
			t.Errorf("%q: error = %v, want it to name NOZCAST_REFRESH_INTERVAL", value, err)
		}
	}
}

func TestLoadAllowsTurningBackupsOff(t *testing.T) {
	env := validEnv(t)
	env["NOZCAST_BACKUP_KEEP"] = "0"

	got, err := load(env)
	if err != nil {
		t.Fatal(err)
	}
	if got.BackupKeep != 0 {
		t.Errorf("BackupKeep = %d, want 0 (no daily backup)", got.BackupKeep)
	}
}

func TestExploreCountries(t *testing.T) {
	env := validEnv(t)
	delete(env, "NOZCAST_EXPLORE_COUNTRIES")
	got, err := load(env)
	if err != nil || got.ExploreCountries != "fr" {
		t.Errorf("default = %q, %v, want fr", got.ExploreCountries, err)
	}
	env["NOZCAST_EXPLORE_COUNTRIES"] = " FR, us ,fr"
	if got, err = load(env); err != nil || got.ExploreCountries != "fr,us" {
		t.Errorf("list = %q, %v, want fr,us: lower case, no repeat", got.ExploreCountries, err)
	}
	for _, bad := range []string{"france", "fr;us", "f", ","} {
		env["NOZCAST_EXPLORE_COUNTRIES"] = bad
		if _, err := load(env); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// The notification address holds the secret of the topic: an error, which ends in the logs, never repeats it.
func TestLoadDoesNotRepeatTheNotificationAddress(t *testing.T) {
	env := validEnv(t)
	env["NOZCAST_NOTIFY_URL"] = "ftp://ntfy.example.com/the-secret-topic"
	_, err := load(env)
	if err == nil || strings.Contains(err.Error(), "the-secret-topic") {
		t.Errorf("Load() error = %v, want an error that does not hold the address", err)
	}
}

func TestPodcastIndexKeysMustBePairedAndStaySecret(t *testing.T) {
	env := validEnv(t)
	env["NOZCAST_PODCASTINDEX_KEY"] = "only-key"
	if _, err := load(env); err == nil || strings.Contains(err.Error(), "only-key") {
		t.Errorf("key alone: error = %v, want paired error without echoing key", err)
	}
	env["NOZCAST_PODCASTINDEX_SECRET"] = "top-secret-value"
	got, err := load(env)
	if err != nil || got.PodcastIndexKey != "only-key" || got.PodcastIndexSecret != "top-secret-value" {
		t.Errorf("paired keys: got (%q, %q), err = %v", got.PodcastIndexKey, got.PodcastIndexSecret, err)
	}
}
