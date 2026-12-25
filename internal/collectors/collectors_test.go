package collectors

import (
	"os"
	"slices"
	"testing"

	"adidas-crawler/internal/models"
	"adidas-crawler/internal/processors"
)

const url = "https://www.adidas.jp/test/TE1234.html"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../tests/testdata/" + name + ".html")
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestArticle(t *testing.T) {
	p, err := Parse(fixture(t, "article"), url)
	if err != nil {
		t.Fatal(err)
	}
	if e := processors.Validate(p); e != nil {
		t.Fatal(e)
	}
	if p.ID != "TE1234" || p.Name != "テスト長袖" || p.Category != "メンズ ジム" || p.Price != 3080 || p.ListPrice != 5500 || len(p.Images) != 2 || len(p.Breadcrumb) != 2 || p.Fit != "やや小さめ" {
		t.Fatalf("identity: %+v", p)
	}
	if p.Title != "テスト説明" || p.Description != "概要" || len(p.Bullets) != 2 || len(p.Features) != 1 || p.Features[0].Description != "機能の説明" || !slices.Equal(p.Keywords, []string{"長袖", "ジム"}) {
		t.Fatalf("details: %+v", p)
	}
	if len(p.Sizes) != 3 || *p.Sizes[0].Available || !*p.Sizes[1].Available || p.Sizes[1].Label != "J/M" || p.Sizes[1].Measurements["back_length_cm"] != "61.7" || p.Sizes[2].Measurements["任意の寸法"] != "28 mm" || p.Sizes[0].Measurements["chest_cm"] != "70.5" {
		t.Fatalf("sizes: %+v", p.Sizes)
	}
	if len(p.Coordinated) != 1 || p.Coordinated[0].ID != "TE4567" || p.Coordinated[0].Price != 2000 || p.Coordinated[0].Name != "タイツ" {
		t.Fatalf("coordination: %+v", p.Coordinated)
	}
	if len(p.Reviews) != 2 || p.Reviews[1].Date != "2021-11-08" || p.Reviews[1].Author != "test2" || p.Reviews[1].Rating != 4 {
		t.Fatalf("reviews: %+v", p.Reviews)
	}
	r := p.Ratings
	if r.Overall != 4.4 || *r.Count != 13 || *r.Recommended != 100 || len(r.Criteria) != 4 || r.Criteria["fit"] != 2.6 || r.Criteria["length"] != 3.5 || r.Criteria["quality"] != 4.1 || r.Criteria["comfort"] != 4 {
		t.Fatalf("summary: %+v", r)
	}
}
func TestTransposeAndSkipRaggedRows(t *testing.T) {
	rows := parseGrid([][]string{{"Size", "Chest (cm)", "Back length"}, {"S", "88", "64"}, {"L", "99", "70"}}, url)
	if len(rows) != 2 || rows[1].Measurements["back_length_cm"] != "70" {
		t.Fatal(rows)
	}
	rows = parseGrid([][]string{{"Size", "S", "M", "L"}, {"胸囲", "1", "3"}, {"袖丈", "10", "15", "20"}}, url)
	if len(rows) != 3 || rows[1].Measurements["chest_cm"] != "" || rows[2].Measurements["sleeve_cm"] != "20" {
		t.Fatal(rows)
	}
}
func TestSupplement(t *testing.T) {
	p := models.Product{ID: "TE1234", URL: url, Ratings: models.Ratings{Overall: 4.8}}
	setStock(&p, "S", true, url)
	b := fixture(t, "store")
	if e := Supplement(&p, b); e != nil {
		t.Fatal(e)
	}
	if len(p.Sizes) != 3 || p.Sizes[1].Measurements["chest_cm"] != "90" || *p.Sizes[2].Available || !*p.Sizes[1].Available || len(p.Sizes[2].Measurements) != 0 || !*p.Sizes[0].Available || p.Sizes[0].StockSource != url || p.Sizes[0].Source == url || p.Ratings.Overall != 4.8 || len(p.Reviews) != 1 || !p.Reviews[0].Truncated || p.Reviews[0].Source != p.Supplement {
		t.Fatalf("%+v", p)
	}
	if Supplement(&models.Product{ID: "AB0000"}, b) == nil {
		t.Fatal("accepted a different article")
	}
}
func TestRejectNonProduct(t *testing.T) {
	for _, doc := range []string{"<h1>Access denied</h1>", "<link rel='canonical' href='/x/XX9876.html'><h1>Wrong</h1><div class='price-current'>¥123</div>"} {
		if _, e := Parse([]byte(doc), url); e == nil {
			t.Fatal("accepted wrong page")
		}
	}
}
