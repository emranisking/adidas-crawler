package crawler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"

	"adidas-crawler/internal/collectors"
	"adidas-crawler/internal/discovery"
	"adidas-crawler/internal/models"
	"adidas-crawler/internal/processors"
	"adidas-crawler/internal/storage"
)

type Config struct {
	Limit, Workers, ReviewPages int
	Delay                       time.Duration
	Browser                     bool
	Chrome, Checkpoint          string
	RequireCharts               bool
}
type candidate struct{ url, listing string }

func discover(ctx context.Context, c *Client) ([]candidate, error) {
	var out []candidate
	seen := map[string]bool{}
	pages := map[string]bool{}
	next := discovery.Listing
	for next != "" && len(out) < 300 && len(pages) < 15 && !pages[next] {
		pages[next] = true
		b, addr, e := c.Get(ctx, next)
		if e != nil {
			return nil, e
		}
		doc, e := goquery.NewDocumentFromReader(bytes.NewReader(b))
		if e != nil {
			return nil, e
		}
		links, more := discovery.Links(doc, addr)
		for _, l := range links {
			id := discovery.ID(l)
			if !seen[id] {
				out = append(out, candidate{l, addr})
				seen[id] = true
			}
			if len(out) == 300 {
				break
			}
		}
		next = more
	}
	return out, nil
}
func (conf Config) fetch(ctx context.Context, c *Client, browser context.Context, item candidate) (models.Product, error) {
	id := discovery.ID(item.url)
	var p models.Product
	file := filepath.Join(conf.Checkpoint, id+".json")
	if b, err := os.ReadFile(file); err == nil {
		if e := json.Unmarshal(b, &p); e != nil {
			return p, e
		}
		if p.ID != id {
			return p, errors.New("checkpoint article mismatch")
		}
		if (!conf.Browser || p.Source == "adidas.jp (browser)") && (!conf.RequireCharts || measured(p)) {
			return p, processors.Validate(p)
		}
	}
	raw, addr, err := c.Get(ctx, item.url)
	if err != nil {
		return p, err
	}
	if discovery.ID(addr) != id {
		return p, fmt.Errorf("redirect changed article %s", id)
	}
	if conf.Browser {
		u, e := url.Parse(addr)
		if e != nil {
			return p, e
		}
		h := c.state(u.Host)
		if err = h.gate(ctx, max(conf.Delay, h.robots.FindGroup(agent).CrawlDelay)); err != nil {
			return p, err
		}
		raw, err = render(browser, addr, conf.ReviewPages)
		if err != nil {
			return p, err
		}
	}
	p, err = collectors.Parse(raw, addr)
	if err != nil {
		return p, err
	}
	p.Listing = item.listing
	if conf.Browser {
		p.Source = "adidas.jp (browser)"
	}
	if conf.RequireCharts && !measured(p) {
		return p, errors.New("no paired chest and back measurements")
	}
	if err = processors.Validate(p); err != nil {
		return p, err
	}
	return p, storage.WriteJSON(file, p)
}
func measured(p models.Product) bool {
	for _, s := range p.Sizes {
		if s.Measurements["chest_cm"] != "" && s.Measurements["back_length_cm"] != "" {
			return true
		}
	}
	return false
}

// Crawl issues small batches, preserving listing order regardless of response
// order, and schedules replacements only for unsuccessful articles.
func Crawl(parent context.Context, conf Config) ([]models.Product, error) {
	if conf.Limit < 200 || conf.Limit > 300 || conf.Workers < 1 || conf.Workers > 8 || conf.Delay < time.Second || conf.ReviewPages < 1 || conf.ReviewPages > 100 {
		return nil, errors.New("limit 200–300, workers 1–8, delay >=1s, review pages 1–100 required")
	}
	return crawl(parent, conf, NewClient(conf.Delay))
}

func crawl(parent context.Context, conf Config, client *Client) ([]models.Product, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	urls, err := discover(ctx, client)
	if err != nil {
		return nil, err
	}
	if len(urls) < conf.Limit {
		return nil, fmt.Errorf("found %d of %d required men's products", len(urls), conf.Limit)
	}
	var browser context.Context
	if conf.Browser {
		var closeBrowser context.CancelFunc
		browser, closeBrowser, err = NewBrowser(ctx, conf.Chrome)
		if err != nil {
			return nil, err
		}
		defer closeBrowser()
	}
	type result struct {
		p   models.Product
		err error
	}
	type job struct {
		item candidate
		dest *result
		wg   *sync.WaitGroup
	}
	jobs := make(chan job)
	var pool sync.WaitGroup
	defer func() { close(jobs); pool.Wait() }()
	for w := 0; w < conf.Workers; w++ {
		pool.Add(1)
		go func() {
			defer pool.Done()
			for j := range jobs {
				j.dest.p, j.dest.err = conf.fetch(ctx, client, browser, j.item)
				if errors.Is(j.dest.err, ErrDenied) {
					cancel()
				}
				j.wg.Done()
			}
		}()
	}
	var out []models.Product
	for len(out) < conf.Limit && len(urls) > 0 {
		n := min(len(urls), conf.Limit-len(out), conf.Workers*3)
		batch := make([]result, n)
		var done sync.WaitGroup
		done.Add(n)
		for i := range batch {
			jobs <- job{urls[i], &batch[i], &done}
		}
		done.Wait()
		for i, r := range batch {
			if errors.Is(r.err, ErrDenied) {
				return nil, r.err
			}
			if r.err != nil {
				log.Printf("%s: %v", discovery.ID(urls[i].url), r.err)
				continue
			}
			out = append(out, r.p)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		urls = urls[n:]
		log.Printf("validated %d/%d", len(out), conf.Limit)
	}
	if len(out) < conf.Limit {
		return nil, fmt.Errorf("%d/%d valid records, kept checkpoints in %s", len(out), conf.Limit, conf.Checkpoint)
	}
	return out, nil
}
