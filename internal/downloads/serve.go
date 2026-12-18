package downloads

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// contentTypes covers the formats of the downloads folder. Package mime would depend on
// the files installed on the machine, and a minimal Docker image has none.
var contentTypes = map[string]string{
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".m4b": "audio/mp4", ".aac": "audio/aac",
	".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg", ".flac": "audio/flac", ".wav": "audio/wav",
	".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif",
}

// ContentType returns the MIME type of a file of the downloads folder, from its extension.
func ContentType(name string) string { return contentTypes[strings.ToLower(filepath.Ext(name))] }

// Serve sends a file of the downloads folder, or the part asked for. It writes nothing
// when it returns an error. sha256 may be empty.
func (a *Folder) Serve(w http.ResponseWriter, r *http.Request, rel, sha256 string) error {
	f, err := os.Open(a.Path(rel))
	if err != nil {
		return err // known but not readable: probably a disk problem
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", ContentType(rel))
	if sha256 != "" {
		w.Header().Set("ETag", `"`+sha256+`"`)
	}
	http.ServeContent(w, r, "", info.ModTime(), f) // handles Range, If-Range and the rest
	return nil
}
