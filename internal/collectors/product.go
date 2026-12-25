// Package collectors extracts one article, keeping absent observations blank.
package collectors

import (
	"bytes"
	"errors"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"adidas-crawler/internal/discovery"
	"adidas-crawler/internal/models"
)

func Parse(raw []byte, addr string) (models.Product, error) {
	p := models.Product{URL: addr, ID: discovery.ID(addr), Source: "adidas.jp", Observed: time.Now().UTC().Format(time.RFC3339)}
	if p.ID == "" {
		return p, errors.New("not an adidas Japan article URL")
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(raw))
	if err != nil {
		return p, err
	}
	root := doc.Selection
	if doc.Find("#ctl00_mainContentPlaceHolder_lblInvalidRequest").Length() > 0 {
		return p, errors.New("access denied page")
	}
	if link := doc.Find("link[rel=canonical]").AttrOr("href", ""); link != "" {
		if id := discovery.ID(discovery.Resolve(addr, link)); id != "" && id != p.ID {
			return p, errors.New("different canonical article")
		}
	}
	p.Name = first(root, "[data-auto-id=product-title],h1")
	p.Category = first(root, "[data-auto-id=product-category],[data-auto-id=product-category-name],.productCategory,.product-category,[class*=category-label]")
	p.Color = first(root, "[data-auto-id=product-color],[data-auto-id=color-label],.color-label,[class*=color-label]")
	p.Price = integer(val(root, "[data-auto-id=product-price] [class*=sale],.gl-price-item--sale,[itemprop=offers] [itemprop=price],meta[property='product:price:amount']"))
	if p.Price == 0 {
		p.Price = integer(first(root, "[data-auto-id=product-price],.gl-price-item,.productPrice,.price-current"))
	}
	p.ListPrice = integer(first(root, ".gl-price-item--crossed,[data-auto-id=original-price],.original-price"))
	p.Title = first(root, "[data-auto-id=product-description-title],.itemFeature,.description-title,[class*=description] h3")
	p.Description = first(root, "[data-auto-id=product-description] p,.general-description,.itemComment .details,[class*=description] p")
	p.Bullets = texts(root, "[data-auto-id=product-details] li,.feature_list li,.itemization li,[class*=bullets] li")
	p.Fit = val(root, "[data-auto-id=size-advice],[data-auto-id=fit-advice],.sizeFit,.sense-of-size,[class*=size-advice]")
	readSizes(doc, &p)
	readSchema(doc, &p)
	if len(p.Breadcrumb) == 0 {
		p.Breadcrumb = texts(root, "[data-auto-id=breadcrumb] a,[aria-label=breadcrumb] a,.breadcrumb li,[class*=breadcrumbs] a")
	}
	if p.Name == "" {
		p.Name = doc.Find("meta[property='og:title']").AttrOr("content", "")
	}
	if p.Description == "" {
		p.Description = doc.Find("meta[property='og:description']").AttrOr("content", "")
	}
	p.Images = appendUnique(p.Images, discovery.Resolve(addr, doc.Find("meta[property='og:image']").AttrOr("content", "")))
	doc.Find("[data-auto-id*=image] img,[class*=gallery] img,.product-images img,img[data-auto-id*=image],.item-img img").Each(func(_ int, img *goquery.Selection) {
		if img.ParentsFiltered("[class*=recommendation],[class*=coordination],[data-auto-id*=look]").Length() > 0 {
			return
		}
		link := img.AttrOr("data-src", img.AttrOr("src", ""))
		p.Images = appendUnique(p.Images, discovery.Resolve(addr, link))
	})
	doc.Find(".special-function,.technology,[data-auto-id=technology],[data-technology]").Each(func(_ int, n *goquery.Selection) {
		name := n.AttrOr("data-technology", first(n, "h3,h4,dt,.title"))
		if name != "" {
			p.Features = append(p.Features, models.Feature{Name: name, Description: first(n, "p,dd,.description")})
		}
	})
	addTechnologies(&p)
	tags := texts(root, ".itemTagsPosition a,[data-ga-event-category=pdp-tag_cloud],[data-auto-id=product-tags] a,.category_link a")
	if len(tags) > 0 {
		p.Keywords = tags
	}
	if len(p.Keywords) == 0 {
		p.Keywords = appendUnique(nil, strings.Split(doc.Find("meta[name=keywords]").AttrOr("content", ""), ",")...)
	}
	readReviews(doc, &p)
	readCoordinated(doc, &p)
	if p.Name == "" || p.Price <= 0 {
		return p, errors.New("missing article name or JPY price")
	}
	return p, nil
}

func readCoordinated(doc *goquery.Document, p *models.Product) {
	// Other colours and generic recommendations are not complete-the-look items.
	seen := map[string]bool{p.ID: true}
	doc.Find("[data-auto-id*=complete-the-look],[data-auto-id*=shop-the-look],.coordination,.complete-the-look,[class*=completeTheLook]").Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		u := discovery.Resolve(p.URL, a.AttrOr("href", ""))
		id := discovery.ID(u)
		if id == "" || seen[id] {
			return
		}
		card := a.Closest("[data-product-id],.product-card,li,article")
		if card.Length() == 0 {
			card = a
		}
		img := card.Find("img").First()
		name := first(card, ".product-name,.name,h3,[data-auto-id=product-card-title]")
		if name == "" {
			name = img.AttrOr("alt", "")
		}
		seen[id] = true
		p.Coordinated = append(p.Coordinated, models.Related{ID: id, Name: name, Price: integer(first(card, ".price,.gl-price-item,[data-auto-id=product-price]")), Image: discovery.Resolve(p.URL, img.AttrOr("data-src", img.AttrOr("src", ""))), URL: u})
	})
}
