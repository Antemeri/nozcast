package server

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// minCompressed is the length from which a text is compressed: a shorter one would gain nothing.
const minCompressed = 1 << 10

// gzips holds the gzip writers at rest: each takes most of a megabyte, too much to make one per page.
var gzips = sync.Pool{New: func() any { return gzip.NewWriter(nil) }}

// compress sends the texts compressed to the clients that accept it: on a phone network, a list of
// episodes is ten times lighter. The rest goes as it is: audio and pictures, which are compressed
// already, and the parts of a file that a player asks for.
//
// The size of a compressed page can betray a secret it holds to someone who has it loaded again and
// again with other words in its address (the BREACH attack). Here the session cookie is SameSite=Lax:
// another site cannot load a page behind the back of its user.
func compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Range") != "" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Accept-Encoding")
		if !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)
			return
		}
		c := &compressor{ResponseWriter: w}
		next.ServeHTTP(c, r)
		c.finish() // after a panic there is nothing to finish: net/http cuts the answer
	})
}

// acceptsGzip reads an Accept-Encoding header, such as "gzip, deflate, br", or "gzip;q=0", which refuses it.
func acceptsGzip(header string) bool {
	for item := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(item, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		_, weight, given := strings.Cut(params, "=")
		q, err := strconv.ParseFloat(strings.TrimSpace(weight), 64)
		return !given || err == nil && q > 0
	}
	return false
}

// isText tells whether a type is that of a text: a page, a style, a script, a drawing, a feed, a list of the API.
func isText(contentType string) bool {
	kind, _, _ := mime.ParseMediaType(contentType)
	return strings.HasPrefix(kind, "text/") || strings.HasSuffix(kind, "json") || strings.HasSuffix(kind, "xml") || strings.HasSuffix(kind, "yaml")
}

// compressor is an answer to a client that accepts gzip. It keeps the beginning of a text until
// there is enough of it to be worth compressing.
type compressor struct {
	http.ResponseWriter
	status int // 0 until the handler gives it
	start  []byte
	asIs   bool         // what the handler writes is sent unchanged
	gz     *gzip.Writer // what the handler writes is sent compressed
}

func (c *compressor) WriteHeader(status int) {
	if c.status != 0 {
		return // the first one counts, as for any answer
	}
	c.status = status
	h := c.Header()
	length, err := strconv.Atoi(h.Get("Content-Length"))
	short := err == nil && length < minCompressed
	hasText := (status == http.StatusOK || status >= 400) && isText(h.Get("Content-Type"))
	if !hasText || short || h.Get("Content-Encoding") != "" {
		c.asIs = true
		c.ResponseWriter.WriteHeader(status)
	}
}

func (c *compressor) Write(p []byte) (int, error) {
	if c.status == 0 {
		c.WriteHeader(http.StatusOK)
	}
	switch {
	case c.asIs:
		return c.ResponseWriter.Write(p)
	case c.gz != nil:
		return c.gz.Write(p)
	case len(c.start)+len(p) < minCompressed:
		c.start = append(c.start, p...)
		return len(p), nil
	}
	h := c.Header()
	h.Set("Content-Encoding", "gzip")
	h.Del("Content-Length")
	h.Del("Accept-Ranges")
	if etag := h.Get("ETag"); strings.HasPrefix(etag, `"`) {
		h.Set("ETag", "W/"+etag) // the text is the same for every client, the bytes are not
	}
	c.ResponseWriter.WriteHeader(c.status)
	c.gz = gzips.Get().(*gzip.Writer)
	c.gz.Reset(c.ResponseWriter)
	if _, err := c.gz.Write(c.start); err != nil {
		return 0, err
	}
	return c.gz.Write(p)
}

// ReadFrom lets the system send an audio file by itself, as it does without this layer.
func (c *compressor) ReadFrom(src io.Reader) (int64, error) {
	if c.asIs {
		return io.Copy(c.ResponseWriter, src)
	}
	return io.Copy(struct{ io.Writer }{c}, src)
}

// finish sends what is left once the handler is done. An error means that the client is gone.
func (c *compressor) finish() {
	switch {
	case c.gz != nil:
		_ = c.gz.Close()
		c.gz.Reset(nil)
		gzips.Put(c.gz)
	case !c.asIs && c.status != 0:
		c.ResponseWriter.WriteHeader(c.status)
		_, _ = c.ResponseWriter.Write(c.start)
	}
}
