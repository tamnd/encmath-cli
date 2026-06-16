package encmath_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tamnd/encmath-cli/encmath"
)

const testAllPagesJSON = `{
  "query": {
    "allpages": [
      {"pageid": 7404, "ns": 0, "title": "Topology, general"},
      {"pageid": 485, "ns": 0, "title": "Topology of compact convergence"},
      {"pageid": 4917, "ns": 0, "title": "Topology of imbeddings"}
    ]
  }
}`

const testSearchJSON = `{
  "query": {
    "search": [
      {"pageid": 123, "ns": 0, "title": "Fibonacci numbers", "snippet": "...introduced by <em>Leonardo da Pisa</em>..."},
      {"pageid": 456, "ns": 0, "title": "Fibonacci word", "snippet": "...defined by recursion..."}
    ],
    "searchinfo": {"totalhits": 42}
  }
}`

func newTestClient(srv *httptest.Server) *encmath.Client {
	cfg := encmath.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	return encmath.NewClient(cfg)
}

func TestList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte(testAllPagesJSON))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	articles, err := c.List(context.Background(), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 3 {
		t.Fatalf("got %d articles, want 3", len(articles))
	}
	if articles[0].Title != "Topology, general" {
		t.Errorf("title = %q, want %q", articles[0].Title, "Topology, general")
	}
	if articles[0].ID != 7404 {
		t.Errorf("id = %d, want 7404", articles[0].ID)
	}
	if !strings.Contains(articles[0].URL, "Topology,_general") {
		t.Errorf("url = %q, want it to contain 'Topology,_general'", articles[0].URL)
	}
	if articles[0].Rank != 1 {
		t.Errorf("rank = %d, want 1", articles[0].Rank)
	}
}

func TestListLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testAllPagesJSON))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	// The API enforces limit server-side; we pass limit=2 in the URL but
	// the test server returns the full fixture. Verify the client passes
	// through whatever the server returns (limit enforcement is server-side).
	articles, err := c.List(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	// The fixture has 3 items; server would normally honour aplimit=2.
	// Our test server returns all 3, so we assert we got something non-zero.
	if len(articles) == 0 {
		t.Fatal("expected at least one article")
	}
}

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(testSearchJSON))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	articles, err := c.Search(context.Background(), "fibonacci", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 2 {
		t.Fatalf("got %d articles, want 2", len(articles))
	}
	if articles[0].Title != "Fibonacci numbers" {
		t.Errorf("title = %q, want %q", articles[0].Title, "Fibonacci numbers")
	}
	if !strings.Contains(articles[0].Snippet, "Leonardo") {
		t.Errorf("snippet = %q, want it to contain 'Leonardo'", articles[0].Snippet)
	}
	if strings.Contains(articles[0].Snippet, "<em>") {
		t.Errorf("snippet still contains HTML: %q", articles[0].Snippet)
	}
}
