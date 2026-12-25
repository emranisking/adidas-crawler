# adidas Japan men's product crawler

Open [the workbook](output/adidas_products.xlsx) for the 200-article snapshot. Filter `Product_Sizes` by `product_id`, then sort by `size_order` to read the published measurements in sequence. The code and the two source inputs are included so you can regenerate the workbook.

## What the snapshot covers

Retrieved on 26 December 2026, Asia/Dhaka. The original [men's storefront](https://shop.adidas.jp/men/) and the example article in the brief redirected to www.adidas.jp. Direct requests from the collection environment received HTTP 403. The delivered snapshot combines two clearly identified sources. A full live adidas.jp crawl could not be verified in this environment.

* Publicly indexed [men's T-shirt listings](https://www.adidas.jp/メンズ-ウェア・服-tシャツ) and their product detail pages supplied the article URLs, names, Japanese categories, colors, JPY prices, image links and available aggregate ratings. This selection includes unisex articles listed in the men's section. Each color-specific article number is a distinct product.
* The [official adidas Online Shop on Rakuten](https://www.rakuten.co.jp/adidas/) supplied exact-article garment charts, variant availability, item descriptions, details, technology labels and individual review previews. The workbook links each record to its source. **Inventory and individual reviews describe this store.** Availability can differ on adidas.jp.

| Sheet | Data rows | Scope |
| --- | ---: | --- |
| Products | 200 | 200 product pages and descriptions, 708 image links, 99 separate list prices, 54 products with technology labels |
| Product_Sizes | 1,493 | 1,470 sizes with both chest and back length, plus 23 store variants without measurements |
| Reviews | 40 | Public Rakuten review previews. One is marked truncated. A missing title or review ID stays blank. |
| Review_Ratings | 200 | 135 adidas.jp rating and review count pairs. The remaining 65 lack a visible aggregate. |
| Coordinated_Products | 0 | Header only. No verified complete-the-look items were exposed. |

The indexed pages did not expose individual adidas.jp reviews, size sentiment, recommendation percentages or fit, length, quality and comfort review scores. Those cells remain empty. A blank means unknown. No stock was inferred from measurement headers or placeholder size buttons. The original keyword cloud was absent, so the comma-separated keywords in this snapshot combine the observed taxonomy, activity, garment fit and technology attributes. Rows using the listing path in place of a product breadcrumb are labeled. The source and field rules are in [DATA.md](DATA.md).

## Run

Use Go 1.24 or newer. Run commands from the project root. The first Go build needs module downloads unless the modules are already cached. Reading the finished spreadsheet requires no Go installation.

```sh
go mod download
go test ./...
go run ./cmd/crawler -require-charts
```

The default command validates [the observations](observations/products.json), then rewrites the workbook and [coverage report](output/coverage.json). It makes no storefront requests.

To rerun the parsing and join from the included indexed fields and compact store HTML, write to a separate directory.

```sh
go run ./cmd/crawler -mode import -charts data/charts -require-charts -out replay
```

This reproduces the saved observations in `replay/products.json`. To examine the indexed fields alone, omit `-charts` and `-require-charts`. To process authorized, locally saved adidas.jp pages with the supplied article selection, use `-mode import -dom /path/to/html`. Files must be UTF-8 and named by article number, such as `KE3538.html`. Pass `-charts data/charts` to opt into the separate store join.

## Live runs

Where access is permitted, the following commands start an independent adidas.jp run. The second uses a locally installed Chrome or Chromium for size dialogs, collapsible sections and review pagination.

```sh
go run ./cmd/crawler -mode crawl -limit 200 -workers 3 -delay 2s -out live
go run ./cmd/crawler -mode crawl -browser -review-pages 10 -require-charts -out rendered
```

* Use `-chrome /path/to/chrome` if the executable is outside the standard search path. Browser mode uses a fresh session. A denial from the HTTP client stops the run before browser rendering.
* The crawler reads the men's T-shirt listing, follows same-path pagination, deduplicates by article number and considers at most 300 unique product links. Request 200–300 records with `-limit`. A short run returns an error. Valid checkpoints are retained under the chosen output directory. Repeat the same command to resume or use a new directory for a fresh run.
* `-require-charts` enforces at least one complete chest and back pair per product. Live markup and JavaScript can change. Inspect the generated coverage report before relying on a fresh export. The separate charts command never runs implicitly.
* The HTTP client restricts hosts, checks robots rules and redirects, limits body sizes, uses timeouts and retries transient failures. The HTTP delay has a one-second minimum. Chrome may also load page resources. The crawler does not use credentials or attempt to bypass access controls.

### Refresh the optional store data

```sh
go run ./cmd/charts -ids data/ids.txt -dir .cache/raw
go run ./cmd/charts -compact-from .cache/raw -dir .cache/compact
go run ./cmd/crawler -mode import -charts .cache/compact -out refreshed -require-charts
```

Use fresh cache directories for a new snapshot. Existing cached articles are skipped. Discontinued items or changed markup can make a refresh incomplete. The import fails on missing files or mismatched articles. This process refreshes the secondary source only. The observation date in the indexed file still refers to the original adidas.jp retrieval.

## Engineering notes

The project uses Go's HTTP client for discovery and downloads, goquery for HTML, chromedp for rendering and Excelize for XLSX. One HTTP implementation keeps rate limits, redirects and retries consistent. A bounded goroutine pool uses channels and wait groups, and exports follow listing order.

| Path | Responsibility |
| --- | --- |
| cmd/crawler | Live crawl, saved DOM import, snapshot replay and export |
| cmd/charts | Optional exact-article store retrieval and snapshot reduction |
| internal/discovery | URL scope, pagination and legacy/current article IDs |
| internal/crawler | HTTP policy, rendering, concurrency, resume and replacement |
| internal/collectors | JSON-LD, DOM, ratings, reviews, charts and source joins |
| internal/models and internal/processors | Observation schema, validation and coverage |
| internal/storage | Atomic JSON and formatted XLSX writes |
| tests | Snapshot regression test and isolated HTML test fixtures |

Run `go vet ./...` and `go test -race ./...` for additional checks on supported platforms. Set `CHROME_BIN` to a Chrome or Chromium executable to enable the local JavaScript integration test. The test servers and fixtures do not use the live store. The synthetic test fixtures never enter the supplied workbook.
