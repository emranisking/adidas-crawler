package collectors

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"adidas-crawler/internal/models"
)

// Only decode the public fields needed. Shipping, customer demographics,
// advertising and session-related fields are never retained in observations.
type supplementData struct {
	API struct {
		Data struct {
			ItemInfoSKU struct {
				ManageNumber string
				SKU          []struct {
					VariantID      string
					SelectorValues []string
					Hidden         bool
				}
				PurchaseInfo struct {
					SKU []struct {
						VariantID      string
						NewPurchaseSKU struct {
							StockCondition string
							Quantity       *int
						}
					}
				}
				ItemReviewInfo struct {
					Reviews []struct {
						Evaluation                             float64
						NickName, RegTime, ReviewTheme, Review string
						IsReadMore                             bool
					}
				}
			}
		}
	}
}

func hasMeasurements(sizes []models.Size) bool {
	for _, s := range sizes {
		if len(s.Measurements) > 0 {
			return true
		}
	}
	return false
}

// Supplement fills missing garment data only after checking both the visible
// article number and the selected store SKU. Never replace adidas.jp ratings.
func Supplement(p *models.Product, html []byte) error {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(html))
	if err != nil {
		return err
	}
	root := doc.Find("#item-desc")
	bullets := texts(root, ".feature_list li")
	found := false
	for _, line := range bullets {
		if strings.HasPrefix(line, "商品番号：") {
			found = clean(strings.TrimPrefix(line, "商品番号：")) == p.ID
		}
	}
	if !found {
		return fmt.Errorf("%s: article mismatch or missing number", p.ID)
	}
	var app supplementData
	if err = json.Unmarshal([]byte(doc.Find("#item-page-app-data").Text()), &app); err != nil {
		return fmt.Errorf("shop JSON: %w", err)
	}
	item := app.API.Data.ItemInfoSKU
	if !strings.EqualFold(item.ManageNumber, p.ID) {
		return errors.New("store identifier mismatch")
	}
	src := "https://item.rakuten.co.jp/adidas/" + strings.ToLower(p.ID) + "/"
	chart := tables(doc, src)
	if !hasMeasurements(chart) {
		return errors.New("no garment chart")
	}
	if !hasMeasurements(p.Sizes) {
		old := p.Sizes
		p.Sizes = chart
		for _, s := range old {
			if s.Available != nil {
				setStock(p, s.Label, *s.Available, p.URL)
			}
		}
	}
	p.Supplement = src
	if p.Description == "" {
		p.Description = first(root, ".itemFeature")
		p.Title = first(root, ".details")
		if len([]rune(p.Title)) > len([]rune(p.Description)) {
			p.Title, p.Description = p.Description, p.Title
		}
	}
	if len(p.Bullets) == 0 {
		p.Bullets = bullets
	}
	if len(p.Images) == 0 {
		root.Find(".item-img img").Each(func(_ int, img *goquery.Selection) {
			v := img.AttrOr("src", "")
			if strings.Contains(strings.ToUpper(v), p.ID) {
				p.Images = appendUnique(p.Images, v)
			}
		})
	}
	for _, b := range bullets {
		field, value, ok := strings.Cut(b, "：")
		if ok {
			switch field {
			case "色":
				if p.Color == "" {
					p.Color = value
				}
			case "テクノロジー", "スポーツ", "アスリート", "コレクション":
				p.Keywords = appendUnique(p.Keywords, strings.Fields(value)...)
			}
		} else if strings.HasSuffix(b, "フィット") && len([]rune(b)) <= 20 {
			p.Keywords = appendUnique(p.Keywords, b)
		}
	}
	addTechnologies(p)
	// The selector can still be enabled for an out-of-stock variant.
	// Join actual inventory by variant ID. Never rely on the arrays' order.
	available := map[string]bool{}
	for _, v := range item.PurchaseInfo.SKU {
		info := v.NewPurchaseSKU
		if info.StockCondition == "sold-out" {
			available[v.VariantID] = false
		} else if info.Quantity != nil {
			available[v.VariantID] = *info.Quantity > 0
		}
	}
	for _, sku := range item.SKU {
		if len(sku.SelectorValues) != 2 || !strings.EqualFold(sku.SelectorValues[0], p.ID) || sku.Hidden {
			continue
		}
		if stock, ok := available[sku.VariantID]; ok {
			setStock(p, sku.SelectorValues[1], stock, src)
		}
	}
	for i, s := range chart {
		if i > 0 && decimal(s.Measurements["chest_cm"]) > 0 && decimal(s.Measurements["chest_cm"]) < decimal(chart[i-1].Measurements["chest_cm"]) {
			p.Notes = append(p.Notes, fmt.Sprintf("Source chart shows a smaller chest at %s than at %s. Values retained.", s.Label, chart[i-1].Label))
		}
	}
	for _, r := range item.ItemReviewInfo.Reviews {
		if r.Evaluation <= 0 || r.Evaluation > 5 {
			continue
		}
		date, _, _ := strings.Cut(r.RegTime, "T")
		addReview(p, models.Review{Source: src, Author: r.NickName, Title: r.ReviewTheme, Body: r.Review, Rating: r.Evaluation, Date: date, Truncated: r.IsReadMore})
	}
	p.Source += " + adidas on Rakuten"
	if strings.HasPrefix(p.Source, "adidas.jp (indexed)") {
		p.Notes = append(p.Notes, "Chart, stock, product copy and review previews from Rakuten. Tags from catalog attributes.")
	}
	return nil
}

func addTechnologies(p *models.Product) {
	if len(p.Features) > 0 {
		return
	}
	for _, b := range p.Bullets {
		if !strings.HasPrefix(b, "テクノロジー：") {
			continue
		}
		for _, name := range strings.Fields(strings.TrimPrefix(b, "テクノロジー：")) {
			alias := map[string]string{"クライマクール": "CLIMACOOL", "エアロレディ": "AEROREADY", "ヒートレディ": "HEAT.RDY", "テックフィット": "TECHFIT", "クライマウォーム": "CLIMAWARM", "クライマクールプラス": "CLIMACOOL+"}[name]
			var desc string
			for _, s := range strings.Split(p.Description, "。") {
				if (strings.Contains(s, name) || (alias != "" && strings.Contains(strings.ToUpper(s), alias))) && len([]rune(s)) > 12 {
					desc = clean(s) + "。"
					break
				}
			}
			p.Features = append(p.Features, models.Feature{Name: name, Description: desc})
		}
	}
}

// Compact keeps the source chart layout and public item text plus the
// allowlisted JSON keys needed to replay the join. No scripts are executed.
func Compact(raw []byte) ([]byte, error) {
	d, err := goquery.NewDocumentFromReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	var app supplementData
	if err = json.Unmarshal([]byte(d.Find("#item-page-app-data").Text()), &app); err != nil {
		return nil, err
	}
	item := app.API.Data.ItemInfoSKU
	if item.ManageNumber == "" {
		return nil, errors.New("missing article identifier")
	}
	var out bytes.Buffer
	out.WriteString(`<!doctype html><html lang="ja"><meta charset="utf-8"><body><div id="item-desc">`)
	for _, selector := range []string{"#item-desc .itemComment", "#item-desc .combined_table"} {
		n := d.Find(selector).First()
		if n.Length() == 0 {
			return nil, fmt.Errorf("missing %s", selector)
		}
		n.Find("script,style,iframe,img,link").Remove()
		raw, err := goquery.OuterHtml(n)
		if err != nil {
			return nil, err
		}
		out.WriteString(raw)
	}
	out.WriteString(`</div><script type="application/json" id="item-page-app-data">`)
	if err = json.NewEncoder(&out).Encode(app); err != nil {
		return nil, err
	}
	out.WriteString("</script></body></html>\n")
	return out.Bytes(), nil
}
