package directory

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The charts of Apple Podcasts need no account and no key either. They change
// slowly, so they are asked for a few times a day at most, whoever looks at them.
const (
	marketingURL = "https://rss.marketingtools.apple.com"
	chartSize    = 100 // podcasts in the general chart
	genreSize    = 50  // podcasts in the chart of a category
	episodeSize  = 50  // episodes in the chart of episodes
	chartsKeep   = 6 * time.Hour
	feedsKeep    = 24 * time.Hour // how long the feed found for a show is trusted
)

// Genre is a category of the Apple Podcasts directory.
type Genre struct {
	ID   string
	Name string
}

// Genres are the main categories, with the identifiers Apple gives them.
var Genres = []Genre{
	{"1489", "Actualités"}, {"1303", "Humour"}, {"1324", "Société et culture"}, {"1321", "Business"},
	{"1318", "Technologies"}, {"1545", "Sport"}, {"1512", "Forme et santé"}, {"1487", "Histoire"},
	{"1533", "Sciences"}, {"1488", "True crime"}, {"1309", "Télévision et cinéma"}, {"1310", "Musique"},
	{"1301", "Arts"}, {"1483", "Fiction"}, {"1304", "Éducation"}, {"1305", "Enfants et famille"},
	{"1502", "Loisirs"}, {"1314", "Religion et spiritualité"}, {"1511", "Gouvernement"},
}

var countryCode = regexp.MustCompile(`^[a-z]{2}$`)

// Ranked is a podcast of a chart.
type Ranked struct {
	Podcast
	Rank    int      // its place in the chart of Apple, from 1
	AppleID string   // its identifier in the directory
	Genres  []string // its categories, when the chart says them
}

// TopEpisode is an episode of the chart of episodes, with the podcast it comes from.
type TopEpisode struct {
	Rank     int
	Title    string
	Show     string
	Author   string
	FeedURL  string // the feed of its podcast, to subscribe to it
	Page     string
	ImageURL string
}

type kept struct {
	podcasts []Ranked
	episodes []TopEpisode
	at       time.Time
}

type knownFeed struct {
	title string
	feed  string // "" when the show has no public feed
	at    time.Time
}

// WithCountries sets the countries whose charts can be looked at, the first one being the default.
func (c *Client) WithCountries(codes ...string) *Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.countries = nil
	for _, code := range codes {
		if code = strings.ToLower(strings.TrimSpace(code)); countryCode.MatchString(code) && !slices.Contains(c.countries, code) {
			c.countries = append(c.countries, code)
		}
	}
	return c
}

// Countries returns the countries whose charts can be looked at.
func (c *Client) Countries() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.countries) == 0 {
		return []string{"fr"}
	}
	return slices.Clone(c.countries)
}

func (c *Client) allowed(country, genre string) error {
	if !slices.Contains(c.Countries(), country) {
		return fmt.Errorf("country %q is not one of the charts", country)
	}
	if genre != "" && !slices.ContainsFunc(Genres, func(g Genre) bool { return g.ID == genre }) {
		return fmt.Errorf("category %q is not one of the charts", genre)
	}
	return nil
}

// Top returns the chart of podcasts of a country, or of one of its categories
// when genre is not empty. Podcasts without a public feed are left out, since
// the point is to subscribe to them. An old chart is returned when Apple does not answer.
func (c *Client) Top(ctx context.Context, country, genre string) ([]Ranked, error) {
	if err := c.allowed(country, genre); err != nil {
		return nil, err
	}
	key := "top " + country + " " + genre
	if k, ok := c.fresh(key); ok {
		return k.podcasts, nil
	}
	var entries []Ranked
	var err error
	if genre == "" {
		entries, err = c.marketingPodcasts(ctx, country)
	} else {
		entries, err = c.genreChart(ctx, country, genre)
	}
	if err == nil {
		err = c.addFeeds(ctx, country, entries)
	}
	if err != nil {
		if old, ok := c.old(key); ok {
			return old.podcasts, nil
		}
		return nil, err
	}
	entries = slices.DeleteFunc(entries, func(r Ranked) bool { return r.FeedURL == "" })
	c.keep(key, kept{podcasts: entries})
	return entries, nil
}

// TopEpisodes returns the chart of episodes of a country. Each comes with the
// feed of its podcast; those whose podcast has no public feed are left out.
func (c *Client) TopEpisodes(ctx context.Context, country string) ([]TopEpisode, error) {
	if err := c.allowed(country, ""); err != nil {
		return nil, err
	}
	key := "episodes " + country
	if k, ok := c.fresh(key); ok {
		return k.episodes, nil
	}
	var answer struct {
		Feed struct {
			Results []struct {
				Name   string `json:"name"`
				Artist string `json:"artistName"`
				Image  string `json:"artworkUrl100"`
				URL    string `json:"url"`
			} `json:"results"`
		} `json:"feed"`
	}
	err := c.getJSON(ctx, fmt.Sprintf("%s/api/v2/%s/podcasts/top/%d/podcast-episodes.json", c.marketing, country, episodeSize), &answer)
	var episodes []TopEpisode
	var shows []string
	byShow := map[int]string{}
	if err == nil {
		for i, r := range answer.Feed.Results {
			show := showID(r.URL)
			if show == "" || strings.TrimSpace(r.Name) == "" || !webURL(r.URL) {
				continue
			}
			episodes = append(episodes, TopEpisode{Rank: i + 1, Title: strings.TrimSpace(r.Name), Author: strings.TrimSpace(r.Artist), Page: r.URL, ImageURL: r.Image})
			byShow[len(episodes)-1] = show
			shows = append(shows, show)
		}
		var feeds map[string]knownFeed
		if feeds, err = c.feedsOf(ctx, country, shows); err == nil {
			kept := episodes[:0]
			for i, e := range episodes {
				if f := feeds[byShow[i]]; f.feed != "" {
					e.FeedURL, e.Show = f.feed, f.title
					kept = append(kept, e)
				}
			}
			episodes = kept
		}
	}
	if err != nil {
		if old, ok := c.old(key); ok {
			return old.episodes, nil
		}
		return nil, err
	}
	c.keep(key, kept{episodes: episodes})
	return episodes, nil
}

func (c *Client) fresh(key string) (kept, bool) {
	k, ok := c.old(key)
	return k, ok && c.now().Sub(k.at) < chartsKeep
}

func (c *Client) old(key string) (kept, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.charts[key]
	return k, ok
}

func (c *Client) keep(key string, k kept) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k.at = c.now()
	c.charts[key] = k
}

// marketingPodcasts reads the general chart.
func (c *Client) marketingPodcasts(ctx context.Context, country string) ([]Ranked, error) {
	var answer struct {
		Feed struct {
			Results []struct {
				ID     string `json:"id"`
				Name   string `json:"name"`
				Artist string `json:"artistName"`
				Image  string `json:"artworkUrl100"`
				URL    string `json:"url"`
				Genres []struct {
					Name string `json:"name"`
				} `json:"genres"`
			} `json:"results"`
		} `json:"feed"`
	}
	if err := c.getJSON(ctx, fmt.Sprintf("%s/api/v2/%s/podcasts/top/%d/podcasts.json", c.marketing, country, chartSize), &answer); err != nil {
		return nil, err
	}
	var out []Ranked
	for i, r := range answer.Feed.Results {
		if r.ID == "" || strings.TrimSpace(r.Name) == "" {
			continue
		}
		e := Ranked{Rank: i + 1, AppleID: r.ID, Podcast: Podcast{Title: strings.TrimSpace(r.Name), Author: strings.TrimSpace(r.Artist), ImageURL: r.Image}}
		if webURL(r.URL) {
			e.Page = r.URL
		}
		for _, g := range r.Genres {
			e.Genres = append(e.Genres, g.Name)
		}
		out = append(out, e)
	}
	return out, nil
}

// genreChart reads the chart of a category, which Apple only gives in its older format.
func (c *Client) genreChart(ctx context.Context, country, genre string) ([]Ranked, error) {
	var answer struct {
		Feed struct {
			Entry json.RawMessage `json:"entry"`
		} `json:"feed"`
	}
	if err := c.getJSON(ctx, fmt.Sprintf("%s/%s/rss/toppodcasts/limit=%d/genre=%s/json", c.itunes, country, genreSize, genre), &answer); err != nil {
		return nil, err
	}
	type label struct {
		Label      string            `json:"label"`
		Attributes map[string]string `json:"attributes"`
	}
	type entry struct {
		Name   label   `json:"im:name"`
		Images []label `json:"im:image"`
		ID     label   `json:"id"`
		Artist label   `json:"im:artist"`
		Genre  label   `json:"category"`
		Link   label   `json:"link"`
	}
	var entries []entry
	raw := answer.Feed.Entry
	if len(raw) > 0 && raw[0] == '[' {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("%w: unreadable answer", ErrUnavailable)
		}
	} else if len(raw) > 0 { // a chart of one entry is not a list
		var one entry
		if err := json.Unmarshal(raw, &one); err != nil {
			return nil, fmt.Errorf("%w: unreadable answer", ErrUnavailable)
		}
		entries = []entry{one}
	}
	var out []Ranked
	for i, e := range entries {
		id := e.ID.Attributes["im:id"]
		if id == "" || strings.TrimSpace(e.Name.Label) == "" {
			continue
		}
		r := Ranked{Rank: i + 1, AppleID: id, Podcast: Podcast{Title: strings.TrimSpace(e.Name.Label), Author: strings.TrimSpace(e.Artist.Label)}}
		if n := len(e.Images); n > 0 { // the biggest comes last
			r.ImageURL = e.Images[n-1].Label
		}
		if href := e.Link.Attributes["href"]; webURL(href) {
			r.Page = href
		}
		if e.Genre.Attributes["label"] != "" {
			r.Genres = []string{e.Genre.Attributes["label"]}
		}
		out = append(out, r)
	}
	return out, nil
}

// addFeeds gives each podcast of a chart the address of its feed.
func (c *Client) addFeeds(ctx context.Context, country string, entries []Ranked) error {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.AppleID
	}
	feeds, err := c.feedsOf(ctx, country, ids)
	if err != nil {
		return err
	}
	for i := range entries {
		if f, ok := feeds[entries[i].AppleID]; ok {
			entries[i].FeedURL = f.feed
			if entries[i].Title == "" {
				entries[i].Title = f.title
			}
		}
	}
	return nil
}

// feedsOf finds the feed of podcasts by their identifier in the directory. The
// ones found lately are not asked for again.
func (c *Client) feedsOf(ctx context.Context, country string, ids []string) (map[string]knownFeed, error) {
	out := map[string]knownFeed{}
	var missing []string
	c.mu.Lock()
	for _, id := range ids {
		if k, ok := c.feeds[id]; ok && c.now().Sub(k.at) < feedsKeep {
			out[id] = k
		} else if !slices.Contains(missing, id) {
			missing = append(missing, id)
		}
	}
	c.mu.Unlock()
	for chunk := range slices.Chunk(missing, 100) {
		var answer struct {
			Results []struct {
				ID   int64  `json:"collectionId"`
				Name string `json:"collectionName"`
				Feed string `json:"feedUrl"`
			} `json:"results"`
		}
		q := url.Values{"id": {strings.Join(chunk, ",")}, "country": {country}, "entity": {"podcast"}}
		if err := c.getJSON(ctx, c.itunes+"/lookup?"+q.Encode(), &answer); err != nil {
			return nil, err
		}
		found := map[string]knownFeed{}
		for _, r := range answer.Results {
			k := knownFeed{title: strings.TrimSpace(r.Name), at: c.now()}
			if feed := strings.TrimSpace(r.Feed); webURL(feed) {
				k.feed = feed
			}
			found[fmt.Sprint(r.ID)] = k
		}
		c.mu.Lock()
		for _, id := range chunk {
			k, ok := found[id]
			if !ok {
				k = knownFeed{at: c.now()} // Apple does not know it any more: not asked again today
			}
			c.feeds[id] = k
			out[id] = k
		}
		c.mu.Unlock()
	}
	return out, nil
}

// FeedOf returns the address of the feed of the podcast that a page of Apple Podcasts is about: the
// page of the podcast, or of one of its episodes. It is what people share, and it has no feed in it.
// ok is false for any other address, which is not looked up.
func (c *Client) FeedOf(ctx context.Context, page string) (feed string, ok bool, err error) {
	u, err := url.Parse(page)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false, nil
	}
	if host := strings.ToLower(u.Hostname()); host != "podcasts.apple.com" && host != "itunes.apple.com" {
		return "", false, nil
	}
	id := showID(u.Path)
	if id == "" {
		return "", false, nil
	}
	store := strings.ToLower(country)
	if m := storeInPath.FindStringSubmatch(u.Path); m != nil {
		store = strings.ToLower(m[1]) // a podcast may be in one store only
	}
	feeds, err := c.feedsOf(ctx, store, []string{id})
	if err != nil {
		return "", true, err
	}
	if feeds[id].feed == "" {
		return "", true, ErrNoFeed
	}
	return feeds[id].feed, true, nil
}

var (
	storeInPath = regexp.MustCompile(`^/([A-Za-z]{2})/`)
	showInURL   = regexp.MustCompile(`/id(\d+)`)
)

// showID finds the identifier of the podcast in the address of one of its episodes.
func showID(page string) string {
	if m := showInURL.FindStringSubmatch(page); m != nil {
		return m[1]
	}
	return ""
}

func webURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// getJSON reads a JSON answer of Apple. The errors never hold the address.
func (c *Client) getJSON(ctx context.Context, address string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrUnavailable, shorten(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(into); err != nil {
		return fmt.Errorf("%w: unreadable answer", ErrUnavailable)
	}
	return nil
}
