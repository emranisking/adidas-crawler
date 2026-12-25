package collectors

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"adidas-crawler/internal/discovery"
	"adidas-crawler/internal/models"
)

type object = map[string]any

func str(a any) string {
	switch x := a.(type) {
	case string:
		return clean(x)
	case float64:
		return fmt.Sprint(x)
	case object:
		return str(x["name"])
	}
	return ""
}
func list(a any) []any {
	if a == nil {
		return nil
	}
	if arr, ok := a.([]any); ok {
		return arr
	}
	return []any{a}
}
func obj(a any) object { m, _ := a.(object); return m }
func readSchema(doc *goquery.Document, p *models.Product) {
	var visit func(any)
	visit = func(x any) {
		for _, node := range list(x) {
			m := obj(node)
			if m == nil {
				continue
			}
			visit(m["@graph"])
			visit(m["mainEntity"])
			for _, kind := range list(m["@type"]) {
				switch str(kind) {
				case "BreadcrumbList":
					for _, e := range list(m["itemListElement"]) {
						title := str(e)
						if title == "" {
							title = str(obj(e)["item"])
						}
						p.Breadcrumb = appendUnique(p.Breadcrumb, title)
					}
				case "ProductGroup":
					visit(m["hasVariant"])
				case "Product":
					sku := str(m["sku"])
					if sku != "" && !strings.EqualFold(sku, p.ID) && !strings.HasPrefix(strings.ToUpper(sku), p.ID+"_") {
						continue
					}
					if p.Name == "" {
						p.Name = str(m["name"])
					}
					if p.Description == "" {
						p.Description = str(m["description"])
					}
					if p.Category == "" {
						p.Category = str(m["category"])
					}
					if p.Color == "" {
						p.Color = str(m["color"])
					}
					for _, a := range list(m["image"]) {
						src := str(a)
						if url := str(obj(a)["url"]); url != "" {
							src = url
						}
						p.Images = appendUnique(p.Images, discovery.Resolve(p.URL, src))
					}
					for _, o := range list(m["offers"]) {
						offer := obj(o)
						if currency := str(offer["priceCurrency"]); currency != "" && currency != "JPY" {
							continue
						}
						if p.Price == 0 {
							p.Price = integer(str(offer["price"]))
							if p.Price == 0 {
								p.Price = integer(str(offer["lowPrice"]))
							}
						}
						size := str(offer["size"])
						if size == "" {
							size = str(m["size"])
						}
						if a := str(offer["availability"]); strings.HasSuffix(a, "InStock") || strings.HasSuffix(a, "OutOfStock") {
							setStock(p, size, strings.HasSuffix(a, "InStock"), p.URL)
						}
					}
					agg := obj(m["aggregateRating"])
					if v := str(agg["ratingValue"]); v != "" {
						p.Ratings.Overall = decimal(v)
					}
					if v := str(agg["reviewCount"]); v != "" {
						p.Ratings.Count = ptr(integer(v))
					}
					for _, entry := range list(m["review"]) {
						rv := obj(entry)
						title := str(rv["headline"])
						if title == "" {
							title = str(rv["name"])
						}
						addReview(p, models.Review{ID: str(rv["@id"]), Author: str(rv["author"]), Date: str(rv["datePublished"]), Title: title, Body: str(rv["reviewBody"]), Rating: decimal(str(obj(rv["reviewRating"])["ratingValue"]))})
					}
					for _, kw := range list(m["keywords"]) {
						p.Keywords = appendUnique(p.Keywords, strings.Split(str(kw), ",")...)
					}
				}
			}
		}
	}
	doc.Find("script[type='application/ld+json']").Each(func(_ int, s *goquery.Selection) {
		var data any
		if json.Unmarshal([]byte(s.Text()), &data) == nil {
			visit(data)
		}
	})
}
