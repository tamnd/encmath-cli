// Package encmath is the library behind the encmath command line:
// the HTTP client, request shaping, and the typed data models for
// Encyclopedia of Mathematics articles fetched via the MediaWiki API.
package encmath

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const DefaultUserAgent = "Mozilla/5.0 (compatible; encmath-cli/0.1; +https://github.com/tamnd/encmath-cli)"

// Config holds constructor parameters.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://encyclopediaofmath.org",
		UserAgent: DefaultUserAgent,
		Rate:      300 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client talks to the Encyclopedia of Mathematics MediaWiki API.
type Client struct {
	cfg        Config
	httpClient *http.Client
	mu         sync.Mutex
	last       time.Time
}

// NewClient returns a Client with the given config.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: cfg.Timeout},
	}
}

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		b, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return b, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get: %w", lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// wire types for allpages response

type allPagesResp struct {
	Query struct {
		AllPages []struct {
			PageID int    `json:"pageid"`
			Title  string `json:"title"`
		} `json:"allpages"`
	} `json:"query"`
	Continue struct {
		ApContinue string `json:"apcontinue"`
	} `json:"continue"`
}

// wire types for search response

type searchResp struct {
	Query struct {
		Search []struct {
			PageID  int    `json:"pageid"`
			Title   string `json:"title"`
			Snippet string `json:"snippet"`
		} `json:"search"`
		SearchInfo struct {
			TotalHits int `json:"totalhits"`
		} `json:"searchinfo"`
	} `json:"query"`
}

var htmlTag = regexp.MustCompile(`<[^>]+>`)

func stripHTML(s string) string {
	return htmlTag.ReplaceAllString(s, "")
}

func articleURL(title string) string {
	return "https://encyclopediaofmath.org/wiki/" + strings.ReplaceAll(title, " ", "_")
}

// List fetches articles from the Encyclopedia of Mathematics via the allpages API.
func (c *Client) List(ctx context.Context, limit int) ([]Article, error) {
	if limit <= 0 {
		limit = 50
	}
	reqURL := fmt.Sprintf("%s/api.php?action=query&list=allpages&aplimit=%d&format=json",
		c.cfg.BaseURL, limit)
	raw, err := c.get(ctx, reqURL)
	if err != nil {
		return nil, err
	}
	var resp allPagesResp
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	out := make([]Article, 0, len(resp.Query.AllPages))
	for i, p := range resp.Query.AllPages {
		out = append(out, Article{
			Rank:  i + 1,
			ID:    p.PageID,
			Title: p.Title,
			URL:   articleURL(p.Title),
		})
	}
	return out, nil
}

// Search searches Encyclopedia of Mathematics articles by keyword.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Article, error) {
	if limit <= 0 {
		limit = 20
	}
	reqURL := fmt.Sprintf("%s/api.php?action=query&list=search&srsearch=%s&srlimit=%d&srprop=snippet&format=json",
		c.cfg.BaseURL, url.QueryEscape(query), limit)
	raw, err := c.get(ctx, reqURL)
	if err != nil {
		return nil, err
	}
	var resp searchResp
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	out := make([]Article, 0, len(resp.Query.Search))
	for i, r := range resp.Query.Search {
		out = append(out, Article{
			Rank:    i + 1,
			ID:      r.PageID,
			Title:   r.Title,
			Snippet: stripHTML(r.Snippet),
			URL:     articleURL(r.Title),
		})
	}
	return out, nil
}
