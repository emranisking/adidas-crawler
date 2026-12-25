package discovery

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestListing(t *testing.T) {
	const base = "https://www.adidas.jp/men"
	doc, e := goquery.NewDocumentFromReader(strings.NewReader(`<main><a href="/tops/KE3538.html?color=black">One</a>
 <a href="/copy/KE3538.html">Duplicate</a><a href="https://bad.test/p/XY3210.html">Other</a>
 <a href="https://shop.adidas.jp/products/HB9386/">Old</a><a href="/men?start=48">次へ</a>
 <footer><a href="/tops/XX7890.html">Other</a></footer></main>`))
	if e != nil {
		t.Fatal(e)
	}
	links, next := Links(doc, base)
	if len(links) != 2 || ID(links[0]) != "KE3538" || strings.Contains(links[0], "?") || ID(links[1]) != "HB9386" || next != base+"?start=48" {
		t.Fatal(links, next)
	}
}
