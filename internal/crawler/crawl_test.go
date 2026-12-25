package crawler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"adidas-crawler/internal/discovery"
	"adidas-crawler/internal/processors"
)

type transport func(*http.Request) *http.Response

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r), nil }
func fake(code int, s string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(s))}
}
func TestHTTPRules(t *testing.T) {
	c := NewClient(0)
	var hits int
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		hits++
		switch r.URL.Path {
		case "/robots.txt":
			return fake(200, "User-agent: *\nDisallow: /blocked/\n")
		case "/forward":
			res := fake(302, "")
			res.Header.Set("Location", "https://example.org/offsite")
			return res
		default:
			return fake(403, "forbidden")
		}
	})
	for i, path := range []string{"/blocked/item", "/forward", "/denied", "/second"} {
		_, _, e := c.Get(context.Background(), "https://www.adidas.jp"+path)
		if e == nil || i > 1 && !errors.Is(e, ErrDenied) {
			t.Fatalf("%s: %v", path, e)
		}
	}
	if hits != 3 {
		t.Fatalf("unexpected request count %d", hits)
	}
}

func TestWorkerPoolResume(t *testing.T) {
	c := NewClient(0)
	var requests atomic.Int32
	c.http.Transport = transport(func(r *http.Request) *http.Response {
		if r.URL.Path == "/robots.txt" {
			return fake(200, "User-agent: *\nAllow: /\n")
		}
		if strings.HasPrefix(r.URL.Path, "/メンズ") {
			start := 0
			var s strings.Builder
			if r.URL.Query().Get("start") == "101" {
				start = 101
			} else {
				s.WriteString(`<a rel="next" href="?start=101">次へ</a>`)
			}
			for i := start; i < start+101; i++ {
				fmt.Fprintf(&s, `<a href="/shirt/TE%04d.html">Test</a>`, i)
			}
			return fake(200, s.String())
		}
		requests.Add(1)
		if discovery.ID(r.URL.String()) == "TE0001" {
			return fake(404, "gone")
		}
		return fake(200, `<h1>Test T-shirt</h1><div class="price-current">¥1,000</div>`)
	})
	cfg := Config{Limit: 200, Workers: 4, Checkpoint: t.TempDir()}
	for attempt := 0; attempt < 2; attempt++ {
		products, e := crawl(context.Background(), cfg, c)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = processors.Summary(products); e != nil {
			t.Fatal(e)
		}
		if products[0].ID != "TE0000" || products[1].ID != "TE0002" || products[199].ID != "TE0200" {
			t.Fatal("bad order or missing replacement")
		}
		if requests.Load() != 201+int32(attempt) {
			t.Fatalf("expected only failed article to repeat, got %d requests", requests.Load())
		}
	}
}
func TestGuardLimits(t *testing.T) {
	for _, n := range []int{0, 199, 301} {
		if _, e := Crawl(context.Background(), Config{Limit: n, Workers: 1, Delay: time.Second, ReviewPages: 1}); e == nil {
			t.Fatal("invalid limit accepted")
		}
	}
}
