// Package crawler handles bounded, rate-limited public page retrieval.
package crawler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/temoto/robotstxt"
	"golang.org/x/text/encoding/japanese"
)

const agent = "ApparelCatalog/1.0"
const maxPage = 12 << 20

var ErrDenied = errors.New("site denied access")

type Client struct {
	http  *http.Client
	delay time.Duration
	mu    sync.Mutex
	hosts map[string]*host
}
type host struct {
	once   sync.Once
	robots *robotstxt.RobotsData
	err    error
	mu     sync.Mutex
	next   time.Time
	denied bool
}

func NewClient(delay time.Duration) *Client {
	return &Client{http: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, delay: delay, hosts: make(map[string]*host)}
}
func (c *Client) state(name string) *host {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hosts[name] == nil {
		c.hosts[name] = &host{}
	}
	return c.hosts[name]
}
func Allowed(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Host {
	case "shop.adidas.jp", "www.adidas.jp", "adidas.jp":
		return true
	case "item.rakuten.co.jp":
		return strings.HasPrefix(u.Path, "/adidas/") || u.Path == "/robots.txt"
	}
	return false
}
func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
func (h *host) gate(ctx context.Context, delay time.Duration) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.denied {
		return ErrDenied
	}
	if err := pause(ctx, time.Until(h.next)); err != nil {
		return err
	}
	h.next = time.Now().Add(delay)
	return nil
}
func (c *Client) request(ctx context.Context, h *host, addr string, delay time.Duration) ([]byte, int, string, error) {
	for attempt := 0; attempt < 3; attempt++ {
		if err := h.gate(ctx, delay); err != nil {
			return nil, 0, "", err
		}
		req, err := http.NewRequestWithContext(ctx, "GET", addr, nil)
		if err != nil {
			return nil, 0, "", err
		}
		req.Header.Set("User-Agent", agent)
		req.Header.Set("Accept-Language", "ja-JP,ja;q=0.9")
		resp, err := c.http.Do(req)
		backoff := time.Second << attempt
		if err == nil {
			code := resp.StatusCode
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxPage+1))
			resp.Body.Close()
			if code == 401 || code == 403 {
				h.mu.Lock()
				h.denied = true
				h.mu.Unlock()
				return nil, code, "", fmt.Errorf("%w (HTTP %d) %s", ErrDenied, code, addr)
			}
			if len(body) > maxPage {
				return nil, code, "", fmt.Errorf("response exceeds %d bytes", maxPage)
			}
			if code != 429 && code < 500 {
				return body, code, resp.Header.Get("Location"), readErr
			}
			err = fmt.Errorf("HTTP %d for %s", code, addr)
			if raw := resp.Header.Get("Retry-After"); raw != "" {
				if n, e := strconv.Atoi(raw); e == nil && n > 0 {
					backoff = max(backoff, time.Duration(n)*time.Second)
				} else if t, e := http.ParseTime(raw); e == nil {
					backoff = max(backoff, time.Until(t))
				}
			}
			h.mu.Lock()
			if until := time.Now().Add(backoff); until.After(h.next) {
				h.next = until
			}
			h.mu.Unlock()
		}
		if attempt == 2 || backoff > time.Minute {
			return nil, 0, "", err
		}
		if e := pause(ctx, backoff); e != nil {
			return nil, 0, "", e
		}
	}
	return nil, 0, "", errors.New("retry budget exhausted")
}

// Get rechecks hosts and robots rules after redirects. Denials stop that host.
func (c *Client) Get(ctx context.Context, addr string) ([]byte, string, error) {
	u, err := url.Parse(addr)
	if err != nil {
		return nil, addr, err
	}
	for hop := 0; hop < 6; hop++ {
		if !Allowed(u) {
			return nil, addr, fmt.Errorf("out of scope: %s", u)
		}
		h := c.state(u.Host)
		h.once.Do(func() {
			b, status, _, e := c.request(ctx, h, "https://"+u.Host+"/robots.txt", c.delay)
			if e != nil {
				h.err = e
				return
			}
			if status != 200 && status != 404 && status != 410 {
				h.err = fmt.Errorf("robots.txt HTTP %d on %s", status, u.Host)
				return
			}
			h.robots, h.err = robotstxt.FromStatusAndBytes(status, b)
		})
		if h.err != nil {
			return nil, addr, h.err
		}
		if !h.robots.TestAgent(u.RequestURI(), agent) {
			return nil, addr, fmt.Errorf("robots.txt excludes %s", u)
		}
		delay := max(c.delay, h.robots.FindGroup(agent).CrawlDelay)
		b, status, loc, e := c.request(ctx, h, u.String(), delay)
		if e != nil {
			return nil, addr, e
		}
		if status >= 300 && status < 400 && loc != "" {
			u, e = u.Parse(loc)
			if e != nil {
				return nil, addr, e
			}
			continue
		}
		if status != 200 {
			return nil, u.String(), fmt.Errorf("HTTP %d for %s", status, u)
		}
		if !utf8.Valid(b) && u.Host == "item.rakuten.co.jp" {
			b, e = japanese.EUCJP.NewDecoder().Bytes(b)
		}
		return b, u.String(), e
	}
	return nil, addr, errors.New("too many redirects")
}
