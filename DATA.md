# Snapshot and field guide

## Selection and traceability

The Japanese site returned an access denial to the direct HTTP client. Public indexed page views supplied a fixed set of primary fields. The article links came from the men's T-shirt results at offsets 0, 48, 96, 144, 192, 240 and 288. We used 294 distinct product detail records as candidates. The official adidas Rakuten store returned matching pages for 211 of them. Three lacked a chart and two had irregular extra measurement rows. From the 206 remaining candidates we selected the 200 most recently indexed, keeping listing order for ties and export.

The included JSON Lines input is the boundary between public search retrieval and the Go import. It contains the selected visible facts, not full indexed HTML or a dependency on a search account. The live command is a separate acquisition path. Search indexing can lag the retailer. For 185 records the index reported same-day retrieval, one was a day old and 14 were four to nine months old. Prices are observations from these page versions. Stock is a separate snapshot from Rakuten. Neither should be treated as current.

| File | Contents |
| --- | --- |
| data/index.jsonl | One selected article per line. URL, listing, retrieval date, relative index age, heading, category, price labels, color, activity, rating labels, breadcrumb and image links. |
| data/ids.txt | The same 200 article numbers in listing order. |
| data/charts/ | Compact UTF-8 excerpts with the source's two-part size tables, item description, and selected stock and review fields. Original store pages were decoded from EUC-JP as needed. |
| observations/products.json | Joined, normalized records used for the workbook. |
| output/coverage.json | Measured completeness counters, including explicit zeros. |

Each record is joined using the article number in the product URL, the visible 商品番号 and the matching store identifier. A name or color alone cannot establish a match. For example, compare [KE3538 on adidas.jp](https://www.adidas.jp/スリーストライプス-tシャツ/KE3538.html) and [the store chart](https://item.rakuten.co.jp/adidas/ke3538/). The J/M row records a 98 cm chest, 71 cm back and 38 cm raglan sleeve. J/4XL is an inventory option with no published measurements.

## How to interpret the columns

* **Products** uses `product_id` as the unique key. The other sheets reference that key. Prices are numeric JPY amounts. `price_jpy` is the displayed selling price. `list_price_jpy` is populated only when a separate reference price appears. Up to four distinct article-matched image URLs are retained. Product descriptions, bullet lists and technology text come from the store's product copy. The source may give a technology name without an explanation.
* **Product_Sizes** keeps the chart's sequence even for sold-out options. Other size options follow the published chart. `J/M` and `M` are treated as equivalent when joining. The original chart label remains visible. Numeric garment measurements are in centimeters. Chest circumference is distinct from flat body width. Additional metrics use separate columns. Empty or ragged measurement rows never shift later cells into a different size.
* **Availability** comes from each specific variant. The code joins SKU selector values and inventory by variant ID, checks the article number and honors a sold-out flag or zero quantity. There are 1,015 in-stock and 478 out-of-stock options. The source reported no stock for KD5453, KQ6271, JW4344 and KF6125. The product-level available size list excludes unavailable options.
* **Reviews** holds the public display name, date, rating, title, body and review link where available. Store previews point to their source product page. The truncated flag preserves the store's indication of shortened text. No attempt was made to expand a public nickname into a person's identity.
* **Review_Ratings** uses the aggregate shown on adidas.jp. `review_count` is the published number. `reviews_collected` counts individual reviews captured from the same primary page, so it is zero here. Store previews do not enter this count or the rating. Recommendation rates in JSON use a 0–100 scale and Excel displays percentages. Missing metrics are left blank.
* **Coordinated_Products** reserves a row per verified outfit pairing. Different colors, generic recommendations and frequently bought items were excluded.

## Quality checks

All 4,537 published measurement cells were compared with the source tables. The workbook contains 1,470 chest, 1,470 back length, 1,200 sleeve, 201 raglan sleeve and 196 cuff width measurements. Another 23 size rows have inventory only. All 1,493 availability values were checked against variant inventory.

Three articles show a decrease in published chest size at a later size. These figures are preserved with notes on the product rows.

| Product | Adjacent chart entries | Chest in cm |
| --- | --- | --- |
| KS2287 | J/XS to J/S | 123 to 93 |
| KW5992 | J/4XL to J/5XL | 144 to 142 |
| KW5994 | J/4XL to J/5XL | 144 to 142 |

The workbook and JSON can be checked against the bundled source excerpts with `go test ./tests -count=1`. The rendered-page test uses a local fixture with a dismissible size chart and paginated reviews. It verifies the browser code independently of retailer access. Complete live extraction from the current adidas.jp site remains unverified.
