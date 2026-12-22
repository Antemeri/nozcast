// Package downloads lays out podcasts on disk, in folders that stay readable without the server:
//
//	<slug>/podcast.json, cover.jpg, feed-snapshots/
//	<slug>/<year>/<date> - <title>.mp3, .json and .jpg
package downloads

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Antemeri/nozcast/internal/store"
)

const (
	// PartSuffix and ValidatorSuffix name the files of an unfinished download.
	PartSuffix      = ".part"
	ValidatorSuffix = ".part-validator"

	snapshotSuffix = ".xml.gz"
)

var (
	// AudioExtensions lists the audio formats the downloads folder recognises.
	AudioExtensions = []string{".mp3", ".m4a", ".m4b", ".aac", ".ogg", ".oga", ".opus", ".flac", ".wav"}
	imageExtensions = []string{".jpg", ".png", ".webp", ".gif"}
)

// Folder is the root folder of all podcasts. Paths given and returned are
// relative to it. Nothing here replaces an audio file, and none is deleted except by RemoveAudio.
type Folder struct {
	root string
	mu   sync.Mutex // held while a name is chosen and taken
}

// New returns the downloads folder stored in root, which must exist.
func New(root string) *Folder { return &Folder{root: root} }

// markerName tells the downloads folder from the empty mount point left by an unmounted NAS.
const markerName = ".nozcast-downloads"

// legacyMarkerName is what earlier versions called the marker. A folder that
// has it is still recognised, and UpgradeMarker renames it.
const legacyMarkerName = ".nozcast-archive"

// Mark writes the marker file of a new downloads folder.
func (a *Folder) Mark() error {
	return a.WriteFile(markerName, []byte("Nozcast downloads folder. Do not delete this file: it proves that the disk is mounted.\n"))
}

// UpgradeMarker gives the marker of a folder made by an earlier version its
// current name. The marker is the only file it touches.
func (a *Folder) UpgradeMarker() error {
	if ok, err := a.exists(markerName); err != nil || ok {
		return err
	}
	if ok, err := a.exists(legacyMarkerName); err != nil || !ok {
		return err
	}
	return os.Rename(a.Path(legacyMarkerName), a.Path(markerName))
}

// Check reports an error when the marker is not there, so that nothing is
// written to the wrong disk.
func (a *Folder) Check() error {
	exists, err := a.exists(markerName)
	if err == nil && !exists {
		exists, err = a.exists(legacyMarkerName)
	}
	if err == nil && !exists {
		err = fmt.Errorf("no %s file in %s: is the downloads disk mounted?", markerName, a.root)
	}
	return err
}

// CheckWritable tells why nothing can be written in the downloads folder: a full disk, one mounted read-only, the
// folder of another user. It returns nil when a file can be made there.
func (a *Folder) CheckWritable() error {
	f, err := os.CreateTemp(a.root, ".nozcast-write-test-*")
	if err != nil {
		return err
	}
	_, err = f.WriteString("test")
	return errors.Join(err, f.Close(), os.Remove(f.Name()))
}

// Path returns the path of a file of the downloads folder, usable from the working directory.
func (a *Folder) Path(rel string) string { return filepath.Join(a.root, rel) }

type podcastFile struct {
	Title       string `json:"title"`
	FeedURL     string `json:"feed_url"`
	Description string `json:"description,omitempty"`
	Author      string `json:"author,omitempty"`
	Link        string `json:"link,omitempty"`
	Language    string `json:"language,omitempty"`
	ImageURL    string `json:"image_url,omitempty"`
	// Follow and DownloadMode are what the owner chose, for a database rebuilt from this folder.
	Follow       string             `json:"follow,omitempty"` // empty in the files of the first versions
	DownloadMode store.DownloadMode `json:"download_mode,omitempty"`
}

// The values of podcastFile.Follow.
const (
	followSubscribed   = "subscribed"
	followUnsubscribed = "unsubscribed"
	followPreview      = "preview"
)

func followOf(p store.Podcast) string {
	switch {
	case p.Discovery:
		return followPreview
	case p.Subscribed:
		return followSubscribed
	}
	return followUnsubscribed
}

type episodeFile struct {
	Identity        string     `json:"identity"`
	GUID            string     `json:"guid,omitempty"`
	Title           string     `json:"title"`
	PublishedAt     time.Time  `json:"published_at,omitzero"`
	Description     string     `json:"description,omitempty"`
	Link            string     `json:"link,omitempty"`
	DurationSeconds int        `json:"duration_seconds,omitempty"`
	Type            string     `json:"type,omitempty"`
	Season          *int       `json:"season,omitempty"`
	Number          *int       `json:"number,omitempty"`
	AudioURL        string     `json:"audio_url"`
	ImageURL        string     `json:"image_url,omitempty"`
	ImageFile       string     `json:"image_file,omitempty"`
	Audio           *AudioFile `json:"audio,omitempty"`
	// AudioRemovedAt is when the copy was removed by the rule of its podcast that limits the copies.
	AudioRemovedAt *time.Time `json:"audio_removed_at,omitempty"`
}

// AudioFile describes a downloaded audio file.
type AudioFile struct {
	File         string    `json:"file"` // name, in the folder of the metadata
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256"`
	DownloadedAt time.Time `json:"downloaded_at"`
}

// WritePodcast writes podcast.json.
func (a *Folder) WritePodcast(slug string, p store.Podcast) error {
	return a.writeJSON(filepath.Join(slug, "podcast.json"), podcastFile{
		Title: p.Title, FeedURL: p.FeedURL, Description: p.Description, Author: p.Author,
		Link: p.Link, Language: p.Language, ImageURL: p.ImageURL,
		Follow: followOf(p), DownloadMode: p.DownloadMode,
	})
}

// requestTime matches what some hosts rewrite at every request without any other
// change: the build date, and a timestamp after the address of an image.
var requestTime = regexp.MustCompile(`<lastBuildDate>[^<]*</lastBuildDate>|(?i:\.(?:jpe?g|png|webp|gif))\?\d{10,13}\b`)

// SaveSnapshot keeps a dated, compressed copy of the feed when it differs from
// the last one by more than the time of the request.
func (a *Folder) SaveSnapshot(slug string, feed []byte, now time.Time) (saved bool, err error) {
	dir := filepath.Join(slug, "feed-snapshots")
	last, err := a.lastSnapshot(dir)
	if err != nil {
		return false, err
	}
	if last != nil && bytes.Equal(requestTime.ReplaceAll(last, nil), requestTime.ReplaceAll(feed, nil)) {
		return false, nil
	}

	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return false, err
	}
	if _, err := zw.Write(feed); err != nil {
		return false, err
	}
	if err := zw.Close(); err != nil {
		return false, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	for ; ; now = now.Add(time.Second) { // the name may be taken by a snapshot of the same second
		rel := filepath.Join(dir, now.UTC().Format("2006-01-02T150405Z")+snapshotSuffix)
		exists, err := a.exists(rel)
		if err != nil {
			return false, err
		}
		if !exists {
			return true, a.WriteFile(rel, buf.Bytes())
		}
	}
}

// lastSnapshot returns the content of the newest snapshot, or nil when there is
// none. A damaged snapshot counts as none, so that a new one is taken.
func (a *Folder) lastSnapshot(dir string) ([]byte, error) {
	for feed, err := range a.snapshots(dir) {
		return feed, err
	}
	return nil, nil
}

// lastReadableSnapshot returns the content of the newest snapshot that is not damaged, or nil when there is none.
func (a *Folder) lastReadableSnapshot(dir string) ([]byte, error) {
	for feed, err := range a.snapshots(dir) {
		if feed != nil || err != nil {
			return feed, err
		}
	}
	return nil, nil
}

// snapshots goes through the snapshots of a podcast, the newest first. A damaged one is nil.
func (a *Folder) snapshots(dir string) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		entries, err := a.readDir(dir) // sorted by name, hence by date
		if err != nil {
			yield(nil, err)
			return
		}
		for _, entry := range slices.Backward(entries) {
			if !strings.HasSuffix(entry.Name(), snapshotSuffix) {
				continue
			}
			packed, err := os.ReadFile(a.Path(filepath.Join(dir, entry.Name())))
			if err != nil {
				yield(nil, err)
				return
			}
			if !yield(unpack(packed), nil) {
				return
			}
		}
	}
}

// unpack returns nil for a damaged snapshot.
func unpack(packed []byte) []byte {
	zr, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil
	}
	feed, err := io.ReadAll(zr)
	if err != nil {
		return nil
	}
	return feed
}

// Reserve chooses the base path of an episode (its files without extension) and
// writes its metadata there, which takes the name. It returns the same path
// when called again for the same episode.
func (a *Folder) Reserve(slug string, e store.Episode) (base string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	year, name := baseName(e)
	dir := filepath.Join(slug, year)
	entries, err := a.readDir(dir)
	if err != nil {
		return "", err
	}
	// Names are compared without case: Windows and the NAS do not tell "T" from "t".
	taken := map[string]bool{}
	for _, entry := range entries {
		taken[strings.ToLower(stem(entry.Name()))] = true
	}

	candidate := name
	for n := 2; taken[strings.ToLower(candidate)]; n++ {
		base := filepath.Join(dir, candidate)
		owner, err := a.readIdentity(base)
		if err != nil {
			return "", err
		}
		if owner == e.Identity {
			return base, nil
		}
		candidate = fmt.Sprintf("%s (%d)", name, n)
	}
	base = filepath.Join(dir, candidate)
	return base, a.WriteEpisode(base, e, nil, "")
}

// readIdentity returns the identity of the episode downloaded under base, or "" when there is no metadata.
func (a *Folder) readIdentity(base string) (string, error) {
	b, err := os.ReadFile(a.Path(base + ".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var m episodeFile
	if err := json.Unmarshal(b, &m); err != nil {
		return "", nil // not ours, or damaged: leave it alone
	}
	return m.Identity, nil
}

// WriteEpisode writes the metadata of an episode. audio and imageFile are empty until their files exist.
func (a *Folder) WriteEpisode(base string, e store.Episode, audio *AudioFile, imageFile string) error {
	return a.writeJSON(base+".json", episodeFile{
		Identity: e.Identity, GUID: e.GUID, Title: e.Title, PublishedAt: e.PublishedAt, Description: e.Description,
		Link: e.Link, DurationSeconds: e.DurationSeconds, Type: e.Type, Season: e.Season, Number: e.Number,
		AudioURL: e.EnclosureURL, ImageURL: e.ImageURL, ImageFile: imageFile, Audio: audio,
	})
}

// ErrMetadata indicates that the audio file was deleted, but its JSON metadata file could not be updated.
var ErrMetadata = errors.New("episode metadata not updated")

// RemoveAudio deletes the audio file of an episode, the one rule of a podcast that keeps only its most recent
// copies decided on, and nothing else: the metadata, the cover and the snapshots of the feed stay. The metadata
// says that the audio is gone and when. It refuses any path that is not base plus an audio extension, so that
// no other file can go through here, and a file that is already gone is not an error.
func (a *Folder) RemoveAudio(base, audio string, now time.Time) error {
	ext, found := strings.CutPrefix(audio, base)
	if !found || base == "" || !filepath.IsLocal(base) || filepath.Clean(base) != base || !slices.Contains(AudioExtensions, ext) {
		return fmt.Errorf("%q is not an audio file of %q", audio, base)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := os.Remove(a.Path(audio)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var meta episodeFile
	raw, err := os.ReadFile(a.Path(base + ".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil // nothing was written about it
	} else if err != nil {
		return fmt.Errorf("%w: %v", ErrMetadata, err)
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return fmt.Errorf("%w: metadata of %s: %v", ErrMetadata, base, err)
	}
	removed := now.UTC().Truncate(time.Second)
	meta.Audio, meta.AudioRemovedAt = nil, &removed
	if err := a.writeJSON(base+".json", meta); err != nil {
		return fmt.Errorf("%w: %v", ErrMetadata, err)
	}
	return nil
}

// FindAudio returns the audio file downloaded under base, or "".
func (a *Folder) FindAudio(base string) (string, error) { return a.find(base, AudioExtensions) }

// FindImage returns the image downloaded under base, or "".
func (a *Folder) FindImage(base string) (string, error) { return a.find(base, imageExtensions) }

func (a *Folder) find(base string, extensions []string) (string, error) {
	for _, ext := range extensions {
		if exists, err := a.exists(base + ext); err != nil || exists {
			return base + ext, err
		}
	}
	return "", nil
}

// ImagesIn lists a folder and returns its images by base path.
func (a *Folder) ImagesIn(dir string) (map[string]string, error) {
	entries, err := a.readDir(dir)
	if err != nil {
		return nil, err
	}
	images := map[string]string{}
	for _, entry := range entries {
		if ext := filepath.Ext(entry.Name()); slices.Contains(imageExtensions, ext) {
			path := filepath.Join(dir, entry.Name())
			images[strings.TrimSuffix(path, ext)] = path
		}
	}
	return images, nil
}

// Commit gives a complete temporary file its final name. It never replaces a file.
func (a *Folder) Commit(tmp, final string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	exists, err := a.exists(final)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("%s: %w", final, fs.ErrExist)
	}
	return os.Rename(a.Path(tmp), a.Path(final))
}

// WriteImage stores an image as base plus the extension of its actual format.
func (a *Folder) WriteImage(base string, image []byte) (file string, err error) {
	ext, ok := imageExtension(image)
	if !ok {
		return "", fmt.Errorf("not a supported image: %s", http.DetectContentType(image))
	}
	return base + ext, a.WriteFile(base+ext, image)
}

// ErrNotAnImage is returned for a file that is not an image of a supported format.
var ErrNotAnImage = errors.New("not a supported image")

// ReplaceImage stores image as the image base, in place of the one already there.
// That one is not deleted: it moves to the previous-covers folder next to base.
// An image that is not supported changes nothing.
func (a *Folder) ReplaceImage(base string, image []byte, now time.Time) (file string, err error) {
	if _, ok := imageExtension(image); !ok {
		return "", fmt.Errorf("%w: %s", ErrNotAnImage, http.DetectContentType(image))
	}
	old, err := a.FindImage(base)
	if err != nil {
		return "", err
	}
	if old != "" {
		dir, name := filepath.Split(base)
		kept := filepath.Join(dir, "previous-covers", name+"-"+now.UTC().Format("20060102-150405")+filepath.Ext(old))
		if err := os.MkdirAll(a.Path(filepath.Dir(kept)), 0o755); err != nil {
			return "", err
		}
		if err := a.Commit(old, kept); err != nil {
			return "", err
		}
	}
	return a.WriteImage(base, image)
}

// imageExtension returns the extension of a supported image.
func imageExtension(image []byte) (string, bool) {
	extensions := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif"}
	ext, ok := extensions[http.DetectContentType(image)]
	return ext, ok
}

// stem removes the suffixes added by the downloads folder from a file name.
func stem(name string) string {
	for _, suffix := range slices.Concat([]string{PartSuffix, ValidatorSuffix, ".json"}, AudioExtensions, imageExtensions) {
		if s, ok := strings.CutSuffix(name, suffix); ok {
			return s
		}
	}
	return name
}

func (a *Folder) exists(rel string) (bool, error) {
	_, err := os.Lstat(a.Path(rel))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// readDir lists a folder, which may not exist yet.
func (a *Folder) readDir(rel string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(a.Path(rel))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}

func (a *Folder) writeJSON(rel string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep "<p>" readable
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return a.WriteFile(rel, buf.Bytes())
}

// WriteFile writes a file through a temporary one, so that a crash never leaves it half written.
func (a *Folder) WriteFile(rel string, data []byte) error {
	path := a.Path(rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".nozcast-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails harmlessly once renamed

	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Chmod(0o644), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
