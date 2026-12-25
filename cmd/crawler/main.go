// Command crawler collects, imports or replays an adidas Japan catalog.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"adidas-crawler/internal/collectors"
	"adidas-crawler/internal/crawler"
	"adidas-crawler/internal/models"
	"adidas-crawler/internal/processors"
	"adidas-crawler/internal/storage"
)

func run() error {
	var cfg crawler.Config
	mode := flag.String("mode", "export", "export | crawl | import")
	input := flag.String("input", "observations/products.json", "normalized observation file for export")
	dir := flag.String("out", "", "destination directory (output, live or imported)")
	index := flag.String("index", "data/index.jsonl", "selected article metadata for import")
	dom := flag.String("dom", "", "directory of saved <ID>.html adidas.jp product DOMs")
	charts := flag.String("charts", "", "optional directory of matching adidas Rakuten HTML (import only)")
	flag.IntVar(&cfg.Limit, "limit", 200, "number of products to crawl (200 to 300)")
	flag.IntVar(&cfg.Workers, "workers", 3, "concurrent workers (1 to 8)")
	flag.DurationVar(&cfg.Delay, "delay", 2*time.Second, "minimum delay between HTTP requests per host")
	flag.BoolVar(&cfg.Browser, "browser", false, "render product details with Chrome after an allowed HTTP request")
	flag.StringVar(&cfg.Chrome, "chrome", "", "optional Chrome/Chromium executable path")
	flag.IntVar(&cfg.ReviewPages, "review-pages", 10, "maximum number of review pages in a rendered product (1–100)")
	flag.BoolVar(&cfg.RequireCharts, "require-charts", false, "reject products without paired chest and back dimensions")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flag.Args())
	}
	if *mode != "import" && (*dom != "" || *charts != "") {
		return fmt.Errorf("-dom and -charts apply to -mode import")
	}
	var rows []models.Product
	var err error
	switch *mode {
	case "crawl":
		if *dir == "" {
			*dir = "live"
		}
		cfg.Checkpoint = filepath.Join(*dir, "checkpoints")
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		rows, err = crawler.Crawl(ctx, cfg)
	case "import":
		if *dir == "" {
			*dir = "imported"
		}
		rows, err = collectors.Import(*index, *dom, *charts)
	case "export":
		if *dir == "" {
			*dir = "output"
		}
		rows, err = storage.Load(*input)
	default:
		return fmt.Errorf("unknown mode %q", *mode)
	}
	if err != nil {
		return err
	}
	summary, err := processors.Summary(rows)
	if err != nil {
		return err
	}
	if cfg.RequireCharts && summary.ChestBack < len(rows) {
		return fmt.Errorf("paired garment measurements found for only %d of %d products", summary.ChestBack, len(rows))
	}
	if *mode != "export" {
		if err = storage.WriteJSON(filepath.Join(*dir, "products.json"), rows); err != nil {
			return err
		}
	}
	book := filepath.Join(*dir, "adidas_products.xlsx")
	if err = storage.WriteExcel(book, rows); err != nil {
		return err
	}
	if err = storage.WriteJSON(filepath.Join(*dir, "coverage.json"), summary); err != nil {
		return err
	}
	fmt.Printf("%s | %d articles | %d measured sizes | %d adidas.jp and %d supplemental reviews\n", book, summary.Products, summary.Paired, summary.PrimaryReviews, summary.SecondaryReviews)
	return nil
}
func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
