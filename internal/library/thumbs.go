package library

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // lets image.Decode read PNG
	"net/http"
	"os"
	"path/filepath"

	"github.com/Antemeri/nozcast/internal/downloads"
)

const (
	thumbSize = 480        // pixels: sharp on a phone, 20 times lighter than most covers
	maxPixels = 50_000_000 // beyond that, reducing an image would take too much memory
)

// serveImage sends an image of a folder: the downloads, or the pictures kept for display.
// A reduced one is made at the first request and kept; when that is not possible, the
// original does the job.
func (l *Library) serveImage(w http.ResponseWriter, r *http.Request, files *downloads.Folder, path string, small bool) error {
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if small {
		if thumb, err := l.thumbnail(files, path); err == nil {
			w.Header().Set("Content-Type", "image/jpeg")
			http.ServeFile(w, r, thumb)
			return nil
		}
	}
	err := files.Serve(w, r, path, "")
	if err != nil {
		w.Header().Del("Cache-Control")
	}
	return err
}

// thumbnail returns the file of a reduced image.
func (l *Library) thumbnail(files *downloads.Folder, path string) (string, error) {
	source := files.Path(path)
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	// The date is part of the name, so that a new cover gets a new file.
	key := sha256.Sum256(fmt.Appendf(nil, "%s|%d|%d", path, info.ModTime().UnixNano(), info.Size()))
	thumb := filepath.Join(l.ThumbDir, fmt.Sprintf("%x.jpg", key[:16]))
	if _, err := os.Stat(thumb); err == nil {
		return thumb, nil
	}

	l.resizing <- struct{}{}
	defer func() { <-l.resizing }()
	img, err := readImage(source)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(l.ThumbDir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(l.ThumbDir, "*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name()) // fails harmlessly once renamed
	if err := errors.Join(jpeg.Encode(tmp, reduce(img, thumbSize), &jpeg.Options{Quality: 84}), tmp.Close()); err != nil {
		return "", err
	}
	return thumb, os.Rename(tmp.Name(), thumb)
}

func readImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > maxPixels {
		return nil, fmt.Errorf("unsupported size: %dx%d", cfg.Width, cfg.Height)
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	return img, err
}

// reduce returns the centre square of an image in at most size×size pixels,
// each one the average of those it covers.
func reduce(src image.Image, size int) image.Image {
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	left, top := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	size = min(size, side)
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		y0, y1 := top+y*side/size, top+(y+1)*side/size
		for x := range size {
			x0, x1 := left+x*side/size, left+(x+1)*side/size
			var r, g, bl, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					pr, pg, pb, pa := src.At(sx, sy).RGBA()
					// Transparent areas become the colour of the page (#1E1914).
					rest := 0xffff - pa
					r += (pr + rest*0x1e/0xff) >> 8
					g += (pg + rest*0x19/0xff) >> 8
					bl += (pb + rest*0x14/0xff) >> 8
					n++
				}
			}
			dst.SetRGBA(x, y, color.RGBA{uint8(min(r/n, 255)), uint8(min(g/n, 255)), uint8(min(bl/n, 255)), 255})
		}
	}
	return dst
}
