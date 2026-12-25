// Package discovery limits traversal to article links and pagination on a men's listing.
package discovery

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const Listing = "https://www.adidas.jp/メンズ-ウェア・服-tシャツ"

var article = regexp.MustCompile("(?i)/(?:products/)?([a-z0-9]{5,10})(?:[.]html|/?)$")

func ID(addr string) string {
	u, e := url.Parse(addr)
	if e != nil {
		return ""
	}
	host := u.Hostname()
	if u.Scheme != "https" || u.User != nil || u.Port() != "" || (host != "www.adidas.jp" && host != "shop.adidas.jp" && host != "adidas.jp") {
		return ""
	}
	if !strings.HasSuffix(u.Path, ".html") && !strings.HasPrefix(u.Path, "/products/") {
		return ""
	}
	m := article.FindStringSubmatch(u.Path)
	if m == nil || !strings.ContainsAny(m[1], "0123456789") {
		return ""
	}
	return strings.ToUpper(m[1])
}
func Resolve(base, ref string) string {
	u, e := url.Parse(base)
	if e != nil || strings.TrimSpace(ref) == "" {
		return ""
	}
	v, e := u.Parse(strings.TrimSpace(ref))
	if e != nil || v.User != nil || (v.Scheme != "https" && v.Scheme != "http") {
		return ""
	}
	v.Fragment = ""
	return v.String()
}
func Links(doc *goquery.Document, base string) (links []string, next string) {
	seen := map[string]bool{}
	scope := doc.Find("main")
	if scope.Length() == 0 {
		scope = doc.Selection
	}
	scope.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		if a.ParentsFiltered("nav,footer,header,[data-auto-id*=recommendation]").Length() > 0 {
			return
		}
		href := Resolve(base, a.AttrOr("href", ""))
		id := ID(href)
		if id == "" || seen[id] {
			return
		}
		u, _ := url.Parse(href)
		u.RawQuery = ""
		seen[id] = true
		links = append(links, u.String())
	})
	b, err := url.Parse(base)
	if err != nil {
		return
	}
	doc.Find("a[href],link[rel=next]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		label := strings.TrimSpace(a.Text())
		if a.AttrOr("rel", "") != "next" && !strings.Contains(a.AttrOr("data-auto-id", ""), "next") && label != "次へ" && label != "Next" && a.AttrOr("aria-label", "") != "次のページ" {
			return true
		}
		addr := Resolve(base, a.AttrOr("href", ""))
		u, e := url.Parse(addr)
		if e != nil || u.Host != b.Host || u.Path != b.Path || addr == base {
			return true
		}
		next = addr
		return false
	})
	return
}
