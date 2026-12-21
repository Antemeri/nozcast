// Package relay plays an episode that was not downloaded: the server asks the
// host of the podcast for it and passes the audio on as it arrives, without
// keeping it.
//
// The browser never talks to the host itself. It would be refused by the
// content policy, and the host would learn who listens. Ranges are passed on,
// so that the listener can still move around in the episode.
package relay

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Antemeri/nozcast/internal/feeds"
)

// ErrUnavailable means the host did not give the audio.
var ErrUnavailable = errors.New("the host of the episode does not give its audio")

// Relay passes audio on.
type Relay struct {
	client    *http.Client
	userAgent string
}

// New returns a Relay that introduces itself to the hosts as userAgent.
// It refuses connections to loopback, private, link-local and reserved networks.
func New(userAgent string) *Relay {
	transport := feeds.PublicTransport()
	transport.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: feeds.RefuseLocal}).DialContext
	transport.ResponseHeaderTimeout = 20 * time.Second
	transport.DisableCompression = true // a range must be of the audio itself
	return &Relay{
		// No timeout for the whole exchange: an episode may play for hours.
		client:    &http.Client{Transport: transport, CheckRedirect: limitRedirects},
		userAgent: userAgent,
	}
}

// WithTransport returns a copy of re using rt as its HTTP transport (for tests).
func (re *Relay) WithTransport(rt http.RoundTripper) *Relay {
	cp := *re
	cp.client = &http.Client{Transport: rt, CheckRedirect: limitRedirects}
	return &cp
}

func limitRedirects(next *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if next.URL.Scheme != "http" && next.URL.Scheme != "https" {
		return errors.New("redirect to non-http(s) URL")
	}
	return nil
}

// Serve sends the audio at source to the listener who made r.
// It returns ErrUnavailable, before writing anything, when the host does not give it.
func (re *Relay) Serve(w http.ResponseWriter, r *http.Request, source string) error {
	u, err := url.Parse(source)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%w: not a web address", ErrUnavailable)
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("%w: not a web address", ErrUnavailable)
	}
	// Nothing of what the browser sent goes on, besides the range wanted: the
	// host must not get the session of the listener.
	req.Header.Set("User-Agent", re.userAgent)
	req.Header.Set("Accept", "audio/*, */*;q=0.5")
	for _, name := range []string{"Range", "If-Range"} {
		if v := r.Header.Get(name); v != "" && len(v) < 256 {
			req.Header.Set(name, v)
		}
	}
	resp, err := re.client.Do(req)
	if err != nil {
		var netErr *url.Error // its text holds the address, which may hold a token
		if errors.As(err, &netErr) {
			err = netErr.Err
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
	default:
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable { // there is no audio in that answer
		h.Set("Content-Range", resp.Header.Get("Content-Range"))
		w.WriteHeader(resp.StatusCode)
		return nil
	}
	kind := audioType(resp.Header.Get("Content-Type"), resp.Request.URL.Path, u.Path)
	if kind == "" {
		return fmt.Errorf("%w: not audio", ErrUnavailable)
	}
	h.Set("Content-Type", kind)
	for _, name := range []string{"Content-Length", "Content-Range", "ETag", "Last-Modified"} {
		if v := resp.Header.Get(name); v != "" {
			h.Set(name, v)
		}
	}
	if resp.StatusCode == http.StatusPartialContent || strings.EqualFold(resp.Header.Get("Accept-Ranges"), "bytes") {
		h.Set("Accept-Ranges", "bytes")
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body) // an error here is the listener leaving, or the host cutting the line
	return nil
}

// audioType returns the type to send, or "" when what the host sends is not audio.
// Hosts often call their files application/octet-stream: the address then tells.
func audioType(header string, addresses ...string) string {
	kind, _, _ := mime.ParseMediaType(header)
	switch {
	case strings.HasPrefix(kind, "audio/"), strings.HasPrefix(kind, "video/"), kind == "application/ogg":
		return kind
	case kind == "" || kind == "application/octet-stream" || kind == "binary/octet-stream":
		for _, a := range addresses {
			if k := byExtension[strings.ToLower(path.Ext(a))]; k != "" {
				return k
			}
		}
		return "audio/mpeg" // what nearly all podcasts are
	}
	return ""
}

var byExtension = map[string]string{
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".mp4": "audio/mp4", ".aac": "audio/aac",
	".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg", ".wav": "audio/wav", ".flac": "audio/flac",
}
