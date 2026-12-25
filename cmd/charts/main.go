// Command charts caches exact-article public pages from adidas' Japanese
// Rakuten storefront. Only use for the optional, separately attributed join.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"adidas-crawler/internal/collectors"
	"adidas-crawler/internal/crawler"
)

func main() {
	file := flag.String("ids", "data/ids.txt", "one adidas article number per line")
	dir := flag.String("dir", ".cache/charts", "local HTML cache")
	compactFrom := flag.String("compact-from", "", "offline only: read raw pages here and save compact snapshots to -dir")
	flag.Parse()
	if *compactFrom != "" && filepath.Clean(*compactFrom) == filepath.Clean(*dir) {
		log.Fatal("choose a separate compact output directory")
	}
	f, e := os.Open(*file)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	if e = os.MkdirAll(*dir, 0755); e != nil {
		log.Fatal(e)
	}
	seen := map[string]bool{}
	jobs := make(chan string, 300)
	valid := regexp.MustCompile("^[A-Z0-9]{5,10}$")
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		id := strings.TrimSpace(scan.Text())
		if id == "" || seen[id] {
			continue
		}
		if !valid.MatchString(id) || len(seen) >= 300 {
			log.Fatal("invalid article number or more than 300 articles")
		}
		seen[id] = true
		if _, err := os.Stat(filepath.Join(*dir, id+".html")); os.IsNotExist(err) {
			jobs <- id
		}
	}
	if e = scan.Err(); e != nil {
		log.Fatal(e)
	}
	close(jobs)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	c := crawler.NewClient(time.Second)
	var done, miss atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				if ctx.Err() != nil {
					return
				}
				addr := "https://item.rakuten.co.jp/adidas/" + strings.ToLower(id) + "/"
				var b []byte
				var err error
				final := addr
				if *compactFrom != "" {
					b, err = os.ReadFile(filepath.Join(*compactFrom, id+".html"))
					if err == nil {
						b, err = collectors.Compact(b)
					}
				} else {
					b, final, err = c.Get(ctx, addr)
				}
				if err == nil && strings.TrimSuffix(final, "/") != strings.TrimSuffix(addr, "/") {
					err = fmt.Errorf("redirect to %s", final)
				}
				if err == nil {
					path := filepath.Join(*dir, id+".html")
					err = os.WriteFile(path+".tmp", b, 0600)
					if err == nil {
						err = os.Rename(path+".tmp", path)
					}
				}
				if err != nil {
					miss.Add(1)
					log.Printf("%s: %v", id, err)
					if errors.Is(err, crawler.ErrDenied) {
						stop()
						return
					}
				} else {
					if n := done.Add(1); n%10 == 0 {
						log.Printf("saved %d", n)
					}
				}
			}
		}()
	}
	wg.Wait()
	log.Printf("articles %d, newly cached %d, failed %d", len(seen), done.Load(), miss.Load())
	if ctx.Err() != nil || miss.Load() > 0 {
		os.Exit(1)
	}
}
