// Package notify tells the owner that something needs a look, with one POST of plain text
// to an address they chose: ntfy, or anything that takes the text of the body.
package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Webhook sends messages to one address.
type Webhook struct {
	address   string
	userAgent string
	client    *http.Client
}

// New returns a Webhook for the address, which is a secret: it is never written to an error or a log.
func New(address, userAgent string) *Webhook {
	return &Webhook{address: address, userAgent: userAgent, client: &http.Client{Timeout: 15 * time.Second}}
}

// Notify sends text as the body of a POST. The title is the same for every message, and plain ASCII.
func (w *Webhook) Notify(ctx context.Context, text string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.address, strings.NewReader(text))
	if err != nil {
		return errors.New("notification address is not valid")
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("Title", "Nozcast")
	req.Header.Set("User-Agent", w.userAgent)
	resp, err := w.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("notification not sent: the address does not answer") // the cause holds the address
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("notification refused: HTTP status %s", resp.Status)
	}
	return nil
}
