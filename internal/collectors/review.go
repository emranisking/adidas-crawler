package collectors

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"adidas-crawler/internal/models"
)

var jpDate = regexp.MustCompile("([0-9]{4})年([0-9]{1,2})月([0-9]{1,2})日")

func addReview(p *models.Product, v models.Review) {
	if v.Title == "" && v.Author == "" && v.Body == "" && v.ID == "" {
		return
	}
	if v.Source == "" {
		v.Source = p.URL
	}
	if m := jpDate.FindStringSubmatch(v.Date); m != nil {
		v.Date = fmt.Sprintf("%s-%02d-%02d", m[1], integer(m[2]), integer(m[3]))
	}
	if len(v.Date) > 10 && v.Date[10] == 'T' {
		v.Date = v.Date[:10]
	}
	for _, r := range p.Reviews {
		if r.Source != v.Source {
			continue
		}
		if r.ID != "" && r.ID == v.ID {
			return
		}
		if r.Author == v.Author && r.Body == v.Body && r.Date == v.Date && r.Title == v.Title && r.Rating == v.Rating {
			return
		}
	}
	p.Reviews = append(p.Reviews, v)
}
func val(s *goquery.Selection, sel string) string {
	n := s.Find(sel).First()
	for _, k := range []string{"content", "datetime", "data-value", "aria-valuenow", "title", "alt", "aria-label"} {
		if v := n.AttrOr(k, ""); v != "" {
			return v
		}
	}
	return clean(n.Text())
}
func criterion(label string) string {
	label = clean(label)
	switch strings.ToLower(label) {
	case "fit", "fitting", "sense of fitting", "フィット感", "サイズ感":
		return "fit"
	case "length", "appropriation of length", "丈感", "丈の長さ":
		return "length"
	case "quality", "quality of material", "品質", "素材の質":
		return "quality"
	case "comfort", "着心地", "快適さ":
		return "comfort"
	}
	return label
}
func readReviews(doc *goquery.Document, p *models.Product) {
	root := doc.Selection
	r := &p.Ratings
	overall := val(root, "[itemprop=aggregateRating] [itemprop=ratingValue], .BVRRRatingOverall .BVRRRatingNumber, [data-auto-id=rating-value], .bv_avgRating_component_container, [data-overall-rating]")
	if n := decimal(overall); n > 0 && n <= 5 {
		r.Overall = n
	}
	count := val(root, "[itemprop=aggregateRating] [itemprop=reviewCount], .BVRRNumber, [data-auto-id=review-count], .bv_numReviews_component_container, [data-review-count]")
	if number.MatchString(count) {
		r.Count = ptr(integer(count))
	}
	rate := val(root, "[data-auto-id=recommendation-percentage], [data-recommendation], .BVRRBuyAgainPercentage, .BVRRRecommendedPercentage, .bv-percent-recommend")
	if number.MatchString(rate) && decimal(rate) <= 100 {
		r.Recommended = ptr(decimal(rate))
	}
	doc.Find("[data-criterion],.BVRRRatingEntry,.BVRRRatingSecondary,.bv-secondary-rating-summary,[data-auto-id=rating-criterion]").Each(func(_ int, s *goquery.Selection) {
		k := criterion(s.AttrOr("data-criterion", first(s, ".BVRRRatingLabel,.bv-secondary-rating-summary-name,.label,dt")))
		v := s.AttrOr("data-value", val(s, ".BVRRRatingRadioImage img,[aria-valuenow],[data-value],img[title],dd"))
		if k == "" || !number.MatchString(v) || decimal(v) > 5 {
			return
		}
		if r.Criteria == nil {
			r.Criteria = map[string]float64{}
		}
		r.Criteria[k] = decimal(v)
	})
	doc.Find("[itemprop=review],.BVRRReview,.bv-content-review,[data-auto-id=review],[data-review-id]").Each(func(_ int, n *goquery.Selection) {
		v := models.Review{
			ID:     n.AttrOr("data-review-id", n.AttrOr("id", "")),
			Author: val(n, "[itemprop=author] [itemprop=name],.BVRRNickname,.bv-author,.reviewer,[data-auto-id=review-author]"),
			Date:   val(n, "time,[itemprop=datePublished],.BVRRReviewDate,.bv-content-datetime,[data-auto-id=review-date]"),
			Rating: decimal(val(n, "[itemprop=ratingValue],.BVRRRatingNumber,.BVRRRatingNormalImage img,.bv-rating-stars,[data-auto-id=review-rating]")),
			Title:  first(n, "[itemprop=headline],.BVRRReviewTitle,.bv-content-title,[data-auto-id=review-title],h3"),
			Body:   first(n, "[itemprop=reviewBody],.BVRRReviewText,.bv-content-summary-body-text,[data-auto-id=review-text],.review-body"),
		}
		if v.Author == "" {
			v.Author = first(n, "[itemprop=author]")
		}
		addReview(p, v)
	})
}
