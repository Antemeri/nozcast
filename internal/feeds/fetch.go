package feeds

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

const (
	fetchTimeout = time.Minute // for the whole exchange, body included
	maxFeedBytes = 50 << 20    // 50 MiB; a feed of 1400 episodes takes about 7
	maxRedirects = 10
)

// Client downloads feeds.
type Client struct {
	http      *http.Client
	userAgent string
	maxBytes  int64
}

// NewClient returns a Client that introduces itself as userAgent.
func NewClient(userAgent string) *Client {
	return &Client{
		http:      &http.Client{Timeout: fetchTimeout},
		userAgent: userAgent,
		maxBytes:  maxFeedBytes,
	}
}

// PublicOnly returns a Client that never connects to this machine nor to a
// local network, whatever the address says and wherever a redirect leads: for
// files whose address comes from a feed, which the person who added it did not
// choose. It does not use a proxy.
func (c *Client) PublicOnly() *Client {
	strict := *c
	strict.http = &http.Client{Timeout: fetchTimeout, Transport: PublicTransport()}
	return &strict
}

// PublicTransport returns an HTTP transport that never uses a proxy and refuses
// to connect to this machine or any private, link-local, CGNAT or reserved network.
func PublicTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: RefuseLocal}).DialContext
	return transport
}

var nonPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),   // CGNAT / Tailscale (RFC 6598)
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
	netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // reserved
	netip.MustParsePrefix("64:ff9b::/96"),    // NAT64 (RFC 6052)
	netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local (RFC 8215)
	netip.MustParsePrefix("100::/64"),        // discard-only
	netip.MustParsePrefix("2001:db8::/32"),   // documentation
}

// RefuseLocal is the Control of a dialer, called with the address about to be connected to.
func RefuseLocal(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if ip = ip.Unmap(); !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return errors.New("address of a local network")
	}
	for _, prefix := range nonPublicPrefixes {
		if prefix.Contains(ip) {
			return errors.New("address of a local network")
		}
	}
	return nil
}

// WithLimit returns a Client that refuses documents larger than maxBytes.
func (c *Client) WithLimit(maxBytes int64) *Client {
	limited := *c
	limited.maxBytes = maxBytes
	return &limited
}

// Fetch downloads the document at feedURL, following redirects.
// Its errors never contain the URL, which may hold the token of a private feed.
func (c *Client) Fetch(ctx context.Context, feedURL string) ([]byte, error) {
	resp, err := c.FetchIfChanged(ctx, feedURL, Validators{})
	return resp.Body, err
}

// Validators let a host answer "not modified" instead of sending a feed again.
type Validators struct {
	ETag         string
	LastModified string
}

// Response is the answer to FetchIfChanged.
type Response struct {
	Body        []byte // nil when NotModified
	NotModified bool
	Validators  Validators
	Address     string // the one that answered, after the redirects
	MovedTo     string // new address given by permanent redirects, or ""
}

// FetchIfChanged is Fetch, except that the host may answer that the document
// still matches known, the validators of a previous response.
func (c *Client) FetchIfChanged(ctx context.Context, feedURL string, known Validators) (Response, error) {
	u, err := url.Parse(feedURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Response{}, errors.New("not an absolute http(s) URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Response{}, errors.New("not a valid URL")
	}
	req.Header.Set("User-Agent", c.userAgent)
	if known.ETag != "" {
		req.Header.Set("If-None-Match", known.ETag)
	}
	if known.LastModified != "" {
		req.Header.Set("If-Modified-Since", known.LastModified)
	}

	// The new address is the last one reached before any temporary redirect.
	var movedTo string
	permanent := true
	client := *c.http // a copy, because CheckRedirect belongs to this request only
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		if next.URL.Scheme != "http" && next.URL.Scheme != "https" {
			return errors.New("redirect to non-http(s) URL")
		}
		code := next.Response.StatusCode // the response that caused this redirect
		permanent = permanent && (code == http.StatusMovedPermanently || code == http.StatusPermanentRedirect)
		if permanent {
			movedTo = next.URL.String()
		}
		return nil
	}

	resp, err := client.Do(req)
	if err != nil {
		return Response{}, HideURL(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && known != (Validators{}) {
		return Response{NotModified: true, Validators: known, Address: resp.Request.URL.String(), MovedTo: movedTo}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("unexpected HTTP status %s", resp.Status)
	}

	// Reading one byte more than allowed tells a full body from a truncated one.
	body, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return Response{}, err
	}
	if int64(len(body)) > c.maxBytes {
		return Response{}, fmt.Errorf("feed larger than %d bytes", c.maxBytes)
	}
	return Response{
		Body:       body,
		Validators: Validators{ETag: resp.Header.Get("ETag"), LastModified: resp.Header.Get("Last-Modified")},
		Address:    resp.Request.URL.String(),
		MovedTo:    movedTo,
	}, nil
}

// HideURL keeps the cause of an HTTP client error and drops the URL, which may hold a token.
func HideURL(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		return ue.Err
	}
	return err
}
