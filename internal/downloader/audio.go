package downloader

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/downloads"
	"github.com/Antemeri/nozcast/internal/feeds"
	"github.com/Antemeri/nozcast/internal/store"
)

const (
	maxAudioBytes   int64 = 4 << 30  // 4 GiB hard cap against unbounded chunked responses
	checkSpaceEvery int64 = 16 << 20 // re-check free disk space every 16 MiB written
)

var errStalled = errors.New("no data received for too long")

// fetchAudio downloads the audio file of an episode and returns its path in the downloads
// folder. The file only gets its final name once complete and checked.
func (d *Downloader) fetchAudio(ctx context.Context, e store.Episode, base string) (string, error) {
	contentType, err := d.fetchPart(ctx, e.EnclosureURL, base)
	if err != nil {
		return "", err
	}
	part := base + downloads.PartSuffix
	actual, err := sniff(d.files.Path(part))
	if err != nil {
		return "", err
	}
	// Error and login pages often come with status 200 and an audio type.
	if strings.HasPrefix(actual, "text/") || strings.HasPrefix(actual, "image/") || actual == "application/pdf" {
		return "", errors.Join(fmt.Errorf("received %s instead of audio", actual), d.discardPart(base))
	}

	audio := base + audioExtension(e.EnclosureURL, contentType, e.EnclosureType, actual)
	if err := d.files.Commit(part, audio); err != nil {
		return "", err
	}
	return audio, d.discardPart(base) // only the validator is left
}

// fetchPart downloads audioURL into the .part file of base, resuming it when
// the host proves that the file has not changed. Feeds often announce a wrong
// length, so only the one given by the host counts.
func (d *Downloader) fetchPart(ctx context.Context, audioURL, base string) (contentType string, err error) {
	u, err := url.Parse(audioURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("not a valid audio URL")
	}
	part, validatorFile := d.files.Path(base+downloads.PartSuffix), d.files.Path(base+downloads.ValidatorSuffix)
	offset, validator, err := resumePoint(part, validatorFile)
	if err != nil {
		return "", err
	}

	// Keep the parent context so a recursive restart creates a fresh idle timer instead of nesting under an old one.
	parentCtx := ctx
	// The timer cancels the request when no data comes in; each read restarts it.
	ctx, cancel := context.WithCancelCause(parentCtx)
	defer cancel(nil)
	idle := time.AfterFunc(d.idleTimeout, func() { cancel(errStalled) })
	defer idle.Stop()
	explain := func(err error) error {
		if errors.Is(context.Cause(ctx), errStalled) {
			return errStalled
		}
		return feeds.HideURL(err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", errors.New("not a valid audio URL")
	}
	req.Header.Set("User-Agent", d.opts.UserAgent)
	req.Header.Set("Accept-Encoding", "identity") // a compressed answer would hide the real length
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		req.Header.Set("If-Range", validator)
	}
	resp, err := d.audio.Do(req)
	if err != nil {
		return "", explain(err)
	}
	defer resp.Body.Close()

	var whole int64 // size of the whole file, when it is resumed
	flags := os.O_CREATE | os.O_WRONLY
	switch {
	case resp.StatusCode == http.StatusOK:
		offset = 0
		flags |= os.O_TRUNC
	case resp.StatusCode == http.StatusPartialContent && offset > 0 &&
		wholeSize(resp.Header.Get("Content-Range"), offset) > offset && validatorOf(resp.Header) == validator:
		whole = wholeSize(resp.Header.Get("Content-Range"), offset)
		flags |= os.O_APPEND
		d.log.Debug("download resumed", "file", base, "offset", offset)
	case offset > 0 && (resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable):
		// The host resumes something else, or does not tell where the file ends: start over, without a part file this time.
		resp.Body.Close()
		idle.Stop()
		cancel(nil)
		if err := d.discardPart(base); err != nil {
			return "", err
		}
		return d.fetchPart(parentCtx, audioURL, base)
	default:
		return "", fmt.Errorf("unexpected HTTP status %s", resp.Status)
	}
	if offset+max(resp.ContentLength, 0) > maxAudioBytes {
		return "", fmt.Errorf("audio file larger than %d bytes", maxAudioBytes)
	}
	if err := d.checkSpace(max(resp.ContentLength, 0)); err != nil {
		return "", err
	}

	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close() // harmless when already closed below
	// Written once the old content is gone, so that it never describes another file.
	if err := os.WriteFile(validatorFile, []byte(validatorOf(resp.Header)), 0o644); err != nil {
		return "", err
	}
	remaining := maxAudioBytes - offset
	var totalRead, nextSpaceCheck int64
	nextSpaceCheck = checkSpaceEvery
	written, err := io.Copy(f, readerFunc(func(p []byte) (int, error) {
		n, err := resp.Body.Read(p)
		if n > 0 {
			idle.Reset(d.idleTimeout)
			totalRead += int64(n)
			if totalRead > remaining {
				return n, fmt.Errorf("audio file larger than %d bytes", maxAudioBytes)
			}
			if totalRead >= nextSpaceCheck {
				nextSpaceCheck = totalRead + checkSpaceEvery
				if spaceErr := d.checkSpace(0); spaceErr != nil {
					return n, spaceErr
				}
			}
		}
		return n, err
	}))
	if err != nil {
		return "", explain(err)
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return "", err
	}
	if offset+written == 0 {
		return "", errors.New("received an empty file")
	}
	if resp.ContentLength >= 0 && written != resp.ContentLength {
		return "", fmt.Errorf("received %d bytes instead of %d", written, resp.ContentLength)
	}
	if whole > 0 && offset+written != whole {
		// The host may answer with less than what was asked. What came is kept: the next try goes on from there.
		return "", fmt.Errorf("received %d bytes of a file of %d", offset+written, whole)
	}
	return resp.Header.Get("Content-Type"), nil
}

// wholeSize returns the size of the whole file told by a Content-Range that starts at offset, else 0.
func wholeSize(contentRange string, offset int64) int64 {
	rest, ok := strings.CutPrefix(contentRange, fmt.Sprintf("bytes %d-", offset))
	if !ok {
		return 0
	}
	_, size, _ := strings.Cut(rest, "/")
	n, err := strconv.ParseInt(size, 10, 64)
	if err != nil {
		return 0 // "*": the host does not know
	}
	return n
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// resumePoint returns the size of the part file and the validator of its
// content, or zero values when the download must start from the beginning.
func resumePoint(part, validatorFile string) (offset int64, validator string, err error) {
	info, err := os.Stat(part)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", err
	}
	b, err := os.ReadFile(validatorFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, "", err
	}
	if len(b) == 0 {
		return 0, "", nil
	}
	return info.Size(), string(b), nil
}

// validatorOf returns what identifies the exact content of a response: its
// ETag, unless weak, or its date. Without either, a resume is not safe.
func validatorOf(h http.Header) string {
	if etag := h.Get("ETag"); etag != "" {
		if strings.HasPrefix(etag, "W/") {
			return ""
		}
		return etag
	}
	return h.Get("Last-Modified")
}

// discardPart removes the files of an unfinished download.
func (d *Downloader) discardPart(base string) error {
	for _, suffix := range []string{downloads.PartSuffix, downloads.ValidatorSuffix} {
		if err := os.Remove(d.files.Path(base + suffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// sniff guesses the type of a file from its first bytes.
func sniff(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	return http.DetectContentType(head[:n]), nil
}

var extensionByType = map[string]string{
	"audio/mpeg": ".mp3", "audio/mp3": ".mp3",
	"audio/mp4": ".m4a", "audio/x-m4a": ".m4a", "audio/m4a": ".m4a", "video/mp4": ".m4a",
	"audio/aac": ".aac", "audio/ogg": ".ogg", "application/ogg": ".ogg", "audio/opus": ".opus",
	"audio/flac": ".flac", "audio/x-flac": ".flac", "audio/wav": ".wav", "audio/x-wav": ".wav", "audio/wave": ".wav",
}

// audioExtension returns the extension of the URL when it is an audio one, or
// that of the first known type. Nearly all podcasts being MP3, it is the default.
func audioExtension(audioURL string, mimeTypes ...string) string {
	if u, err := url.Parse(audioURL); err == nil {
		if ext := strings.ToLower(path.Ext(u.Path)); slices.Contains(downloads.AudioExtensions, ext) {
			return ext
		}
	}
	for _, t := range mimeTypes {
		t, _, _ = strings.Cut(strings.ToLower(t), ";")
		if ext, ok := extensionByType[strings.TrimSpace(t)]; ok {
			return ext
		}
	}
	return ".mp3"
}
