package library

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/Antemeri/nozcast/internal/waveform"
)

// ErrNoWaveform is returned for an episode whose sound has no shape to show.
var ErrNoWaveform = errors.New("no waveform: the server has no MP3 file of this episode")

// ServeWaveform sends the shape of the sound of a downloaded episode. It is worked out at
// the first request and kept; nothing is prepared for the rest of the library.
func (l *Library) ServeWaveform(w http.ResponseWriter, r *http.Request, episodeID int64) error {
	e, err := l.DB.EpisodeView(r.Context(), episodeID)
	if err != nil {
		return err
	}
	if e.AudioPath == "" {
		return ErrNoWaveform
	}
	file, err := l.waveform(r.Context(), e.AudioPath)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Type", "application/json")
	http.ServeFile(w, r, file)
	return nil
}

// waveform returns the file that holds the shape of an audio file, as the API sends it.
func (l *Library) waveform(ctx context.Context, audio string) (string, error) {
	source := l.Files.Path(audio)
	info, err := os.Stat(source)
	if err != nil {
		return "", err // known but not readable: probably a disk problem
	}
	// The date is part of the name, so that a new audio file gets a new shape.
	key := sha256.Sum256(fmt.Appendf(nil, "%s|%d|%d|%d", audio, info.ModTime().UnixNano(), info.Size(), waveform.Version))
	name := fmt.Sprintf("%x.json", key[:16])
	kept := l.waveforms.Path(name)
	if _, err := os.Stat(kept); err == nil {
		return kept, nil
	}

	select {
	case l.drawing <- struct{}{}:
		defer func() { <-l.drawing }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if _, err := os.Stat(kept); err == nil {
		return kept, nil // whoever was reading was doing it for the same episode
	}
	f, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer f.Close()
	levels, err := waveform.Levels(ctx, f)
	if errors.Is(err, waveform.ErrNoShape) {
		return "", ErrNoWaveform
	} else if err != nil {
		return "", err
	}
	answer, err := json.Marshal(map[string][]int{"levels": levels})
	if err != nil {
		return "", err
	}
	return kept, l.waveforms.WriteFile(name, answer)
}
