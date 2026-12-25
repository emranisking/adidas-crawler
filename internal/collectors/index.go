package collectors

import (
	"encoding/json"
	"fmt"
	"strings"

	"adidas-crawler/internal/discovery"
	"adidas-crawler/internal/models"
)

// IndexedPage holds only public catalog facts and visible price/rating labels
// from an indexed rendering. Index age is relative to the snapshot date.
type IndexedPage struct {
	URL, Listing, Indexed, Observed, Heading, Category, Color, Activity string
	Price, Rating, Crumb, Gallery                                       []string
}

func FromIndex(line []byte) (models.Product, error) {
	var v IndexedPage
	if err := json.Unmarshal(line, &v); err != nil {
		return models.Product{}, err
	}
	p := models.Product{URL: v.URL, Listing: v.Listing, ID: discovery.ID(v.URL), Category: v.Category, Color: v.Color, Name: v.Heading, Images: v.Gallery, Breadcrumb: appendUnique(nil, v.Crumb...), Observed: v.Observed, Source: "adidas.jp (indexed)"}
	if p.ID == "" || !strings.HasPrefix(v.Listing, discovery.Listing) || len(v.Price) == 0 {
		return p, fmt.Errorf("invalid catalog record: %s", v.URL)
	}
	p.Price = integer(v.Price[0])
	if len(v.Price) > 1 {
		p.ListPrice = integer(v.Price[1])
	}
	if len(v.Rating) == 2 {
		p.Ratings.Overall = decimal(v.Rating[0])
		p.Ratings.Count = ptr(integer(v.Rating[1]))
	}
	if p.Category == "" {
		p.Category = "メンズ • Tシャツ"
	}
	if len(p.Breadcrumb) == 0 {
		p.Breadcrumb = []string{"メンズ", "ウェア・服", "Tシャツ"}
		p.Notes = append(p.Notes, "Breadcrumb from listing.")
	}
	if v.Indexed != "" && v.Indexed != "today" {
		p.Notes = append(p.Notes, "Index age at retrieval: "+v.Indexed+".")
	}
	p.Keywords = appendUnique(p.Keywords, p.Breadcrumb...)
	p.Keywords = appendUnique(p.Keywords, strings.Split(v.Category, " • ")...)
	p.Keywords = appendUnique(p.Keywords, v.Activity)
	return p, nil
}
