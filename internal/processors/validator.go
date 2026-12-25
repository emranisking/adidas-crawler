package processors

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"adidas-crawler/internal/discovery"
	"adidas-crawler/internal/models"
)

func Validate(p models.Product) error {
	if p.ID == "" || discovery.ID(p.URL) != p.ID {
		return fmt.Errorf("article / URL mismatch")
	}
	if strings.TrimSpace(p.Name) == "" || p.Price < 1 || p.ListPrice < 0 {
		return fmt.Errorf("missing name or invalid price")
	}
	r := p.Ratings
	if r.Overall < 0 || r.Overall > 5 || r.Count != nil && *r.Count < 0 || r.Recommended != nil && (*r.Recommended < 0 || *r.Recommended > 100) {
		return fmt.Errorf("invalid rating summary")
	}
	for k, v := range r.Criteria {
		if k == "" || v < 0 || v > 5 {
			return fmt.Errorf("invalid rating %q", k)
		}
	}
	for _, v := range p.Images {
		u, e := url.Parse(v)
		if e != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http" {
			return fmt.Errorf("invalid image URL")
		}
	}
	seen := map[string]bool{}
	for _, s := range p.Sizes {
		k := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s.Label)), "J/")
		if k == "AAA" || k == "" || seen[k] {
			return fmt.Errorf("invalid or duplicate size %q", s.Label)
		}
		seen[k] = true
		for name, val := range s.Measurements {
			if strings.TrimSpace(name) == "" || strings.TrimSpace(val) == "" {
				return fmt.Errorf("empty measurement")
			}
			if n, e := strconv.ParseFloat(val, 64); e == nil && strings.HasSuffix(name, "_cm") && n <= 0 {
				return fmt.Errorf("nonpositive %s for %s", name, k)
			}
		}
	}
	for _, v := range p.Reviews {
		if v.Rating < 0 || v.Rating > 5 {
			return fmt.Errorf("invalid rating on review %s", v.ID)
		}
	}
	for _, v := range p.Coordinated {
		if v.ID == p.ID || v.ID == "" || v.ID != discovery.ID(v.URL) {
			return fmt.Errorf("invalid coordinated article")
		}
	}
	return nil
}

type Coverage struct {
	InStock          int `json:"sizes_in_stock"`
	OutOfStock       int `json:"sizes_out_of_stock"`
	Products         int `json:"products"`
	Charts           int `json:"products_with_measurements"`
	ChestBack        int `json:"products_with_chest_and_back"`
	Sizes            int `json:"size_rows"`
	Paired           int `json:"sizes_with_both_chest_and_back"`
	Stock            int `json:"sizes_with_explicit_stock"`
	PrimaryStock     int `json:"sizes_with_adidas_jp_stock"`
	Images           int `json:"products_with_images"`
	Descriptions     int `json:"products_with_description"`
	Features         int `json:"products_with_special_functions"`
	Fit              int `json:"products_with_sense_of_size"`
	Keywords         int `json:"products_with_keywords"`
	Ratings          int `json:"products_with_aggregate_rating"`
	Recommended      int `json:"products_with_recommendation_percent"`
	Criteria         int `json:"products_with_rating_criteria"`
	PrimaryReviews   int `json:"adidas_jp_review_rows"`
	SecondaryReviews int `json:"supplemental_review_rows"`
	Coordinated      int `json:"coordinated_product_rows"`
	Supplemental     int `json:"products_with_supplemental_source"`
}

func Summary(rows []models.Product) (Coverage, error) {
	c := Coverage{Products: len(rows)}
	if len(rows) < 200 || len(rows) > 300 {
		return c, fmt.Errorf("expected 200–300 articles, got %d", len(rows))
	}
	seen := map[string]bool{}
	for _, p := range rows {
		if err := Validate(p); err != nil {
			return c, fmt.Errorf("%s: %w", p.ID, err)
		}
		if seen[p.ID] {
			return c, fmt.Errorf("duplicate article %s", p.ID)
		}
		seen[p.ID] = true
		chart, paired := false, false
		for _, s := range p.Sizes {
			c.Sizes++
			if len(s.Measurements) > 0 {
				chart = true
			}
			if s.Measurements["chest_cm"] != "" && s.Measurements["back_length_cm"] != "" {
				paired = true
				c.Paired++
			}
			if s.Available != nil {
				c.Stock++
				if *s.Available {
					c.InStock++
				} else {
					c.OutOfStock++
				}
				if s.StockSource == "" || s.StockSource == p.URL {
					c.PrimaryStock++
				}
			}
		}
		if chart {
			c.Charts++
		}
		if paired {
			c.ChestBack++
		}
		if p.Supplement != "" {
			c.Supplemental++
		}
		if p.Description != "" {
			c.Descriptions++
		}
		if p.Fit != "" {
			c.Fit++
		}
		if len(p.Images) > 0 {
			c.Images++
		}
		if len(p.Features) > 0 {
			c.Features++
		}
		if len(p.Keywords) > 0 {
			c.Keywords++
		}
		if p.Ratings.Overall > 0 {
			c.Ratings++
		}
		if p.Ratings.Recommended != nil {
			c.Recommended++
		}
		if len(p.Ratings.Criteria) > 0 {
			c.Criteria++
		}
		for _, r := range p.Reviews {
			if r.Source != "" && r.Source != p.URL {
				c.SecondaryReviews++
			} else {
				c.PrimaryReviews++
			}
		}
		c.Coordinated += len(p.Coordinated)
	}
	return c, nil
}
