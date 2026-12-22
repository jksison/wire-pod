// Package news fetches spoken-friendly headlines for the voice assistant.
// Primary source: RSS feeds from major outlets (keyless, stable). Topic
// search: the GDELT DOC 2.0 API (keyless, but rate-limited to one request
// per 5 seconds, which this package enforces itself).
package news

import (
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
)

// Headline is one spoken candidate.
type Headline struct {
	Title  string
	Source string
}

// Feeds are the default outlets for "what's the news". Both verified
// keyless and reachable (CBC + BBC).
var Feeds = []struct{ Name, URL string }{
	{"CBC", "https://www.cbc.ca/webfeed/rss/rss-topstories"},
	{"BBC", "https://feeds.bbci.co.uk/news/rss.xml"},
}

// userAgent: CBC's edge rejects Go's default UA (HTTP/2 stream error);
// any honest non-default UA passes. Verified live 2026-02.
const userAgent = "wire-pod/1.0 (+voice assistant; https://github.com/jksison/wire-pod)"

// get fetches a URL with our UA and a size cap.
func get(client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %d", url, resp.StatusCode)
	}
	return body, nil
}

type rssFeed struct {
	Channel struct {
		Items []struct {
			Title string `xml:"title"`
		} `xml:"item"`
	} `xml:"channel"`
}

// ParseRSS extracts headlines from RSS 2.0 bytes (handles CDATA and
// entities via encoding/xml). Empty titles are skipped. Pure — tested.
func ParseRSS(data []byte, source string) ([]Headline, error) {
	var feed rssFeed
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("parse rss (%s): %w", source, err)
	}
	var out []Headline
	for _, item := range feed.Channel.Items {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		out = append(out, Headline{Title: title, Source: source})
	}
	return out, nil
}

// SelectHeadlines interleaves per-feed headline lists round-robin so no
// single outlet dominates, capped at max. Pure — tested.
func SelectHeadlines(feeds [][]Headline, max int) []Headline {
	var out []Headline
	for i := 0; len(out) < max; i++ {
		added := false
		for _, feed := range feeds {
			if i < len(feed) {
				out = append(out, feed[i])
				added = true
				if len(out) == max {
					return out
				}
			}
		}
		if !added {
			break // every feed exhausted
		}
	}
	return out
}

type gdeltResponse struct {
	Articles []struct {
		Title  string `json:"title"`
		Domain string `json:"domain"`
	} `json:"articles"`
}

// ParseGDELT extracts headlines from a GDELT DOC API JSON response.
// Pure — tested.
func ParseGDELT(data []byte) ([]Headline, error) {
	var resp gdeltResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parse gdelt: %w", err)
	}
	var out []Headline
	for _, a := range resp.Articles {
		title := strings.TrimSpace(a.Title)
		if title == "" {
			continue
		}
		out = append(out, Headline{Title: title, Source: a.Domain})
	}
	return out, nil
}

// GDELT asks for at most one request every 5 seconds.
var (
	gdeltMu       sync.Mutex
	gdeltLastCall time.Time
)

const gdeltURL = "https://api.gdeltproject.org/api/v2/doc/doc"

// SearchGDELT returns recent headlines about a topic, newest first.
func SearchGDELT(topic string) ([]Headline, error) {
	gdeltMu.Lock()
	if wait := 6*time.Second - time.Since(gdeltLastCall); wait > 0 {
		time.Sleep(wait)
	}
	gdeltLastCall = time.Now()
	gdeltMu.Unlock()

	// GDELT's HTTP/2 endpoint breaks Go's TLS handshake (verified live:
	// curl/h2 fine, Go/h2 times out, Go/h1 works) — force HTTP/1.1.
	client := &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			ForceAttemptHTTP2: false,
			TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
		},
	}
	// the API treats a quoted phrase as an exact-phrase search
	query := url.QueryEscape("\"" + topic + "\"")
	// sourcelang=eng: our TTS is English-only; foreign-language headlines
	// would be read aloud as garble.
	body, err := get(client, gdeltURL+"?query="+query+"&format=json&maxrecords=5&sort=datedesc&sourcelang=eng")
	if err != nil {
		return nil, err
	}
	headlines, err := ParseGDELT(body)
	if err != nil {
		return nil, err
	}
	if len(headlines) == 0 {
		logger.Println("news: gdelt found nothing for " + topic)
	}
	return headlines, nil
}

// ParseNewsQuery extracts a topic from phrases like "any news about
// ukraine" or "what's the news about AI". Returns ("", false) for plain
// "what's the news" style requests. Pure — tested.
func ParseNewsQuery(t string) (string, bool) {
	t = strings.ToLower(strings.TrimSpace(t))
	t = strings.TrimRight(t, ".!?")
	for _, marker := range []string{"news about ", "headlines about "} {
		if i := strings.Index(t, marker); i >= 0 {
			if topic := strings.TrimSpace(t[i+len(marker):]); topic != "" {
				return topic, true
			}
		}
	}
	return "", false
}

// FetchTop fetches interleaved headlines from all configured feeds,
// returning whatever succeeded (partial results are fine for voice).
func FetchTop(max int) []Headline {
	client := &http.Client{Timeout: 10 * time.Second}
	var perFeed [][]Headline
	for _, f := range Feeds {
		body, err := get(client, f.URL)
		if err != nil {
			logger.Println("news: feed " + f.Name + " failed: " + err.Error())
			continue
		}
		headlines, err := ParseRSS(body, f.Name)
		if err != nil {
			logger.Println("news: " + err.Error())
			continue
		}
		perFeed = append(perFeed, headlines)
	}
	return SelectHeadlines(perFeed, max)
}
