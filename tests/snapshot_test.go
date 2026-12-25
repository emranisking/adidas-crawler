package tests

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"adidas-crawler/internal/collectors"
	"adidas-crawler/internal/processors"
	"adidas-crawler/internal/storage"
)

func TestDeliveredSnapshot(t *testing.T) {
	p, e := collectors.Import("../data/index.jsonl", "", "../data/charts")
	if e != nil {
		t.Fatal(e)
	}
	saved, e := storage.Load("../observations/products.json")
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(p, saved) {
		t.Fatal("source replay differs from observations")
	}
	c, e := processors.Summary(p)
	if e != nil {
		t.Fatal(e)
	}
	if c.Products != 200 || c.ChestBack != 200 || c.Paired != 1470 || c.Stock != 1493 || c.InStock != 1015 || c.OutOfStock != 478 || c.SecondaryReviews != 40 || c.PrimaryReviews != 0 || c.Ratings != 135 {
		t.Fatalf("unexpected coverage: %+v", c)
	}
	b, e := os.ReadFile("../output/coverage.json")
	if e != nil {
		t.Fatal(e)
	}
	var report processors.Coverage
	if json.Unmarshal(b, &report) != nil || report != c {
		t.Fatal("coverage report out of date")
	}
	ids, e := os.ReadFile("../data/ids.txt")
	if e != nil {
		t.Fatal(e)
	}
	order := strings.Fields(string(ids))
	f, e := excelize.OpenFile("../output/adidas_products.xlsx")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	names := []string{"Products", "Product_Sizes", "Reviews", "Review_Ratings", "Coordinated_Products"}
	if !reflect.DeepEqual(f.GetSheetList(), names) {
		t.Fatal(f.GetSheetList())
	}
	counts := []int{c.Products, c.Sizes, c.PrimaryReviews + c.SecondaryReviews, c.Products, c.Coordinated}
	known := map[string]bool{}
	for i, prod := range p {
		if prod.ID != order[i] {
			t.Fatal("index order mismatch")
		}
		known[prod.ID] = true
	}
	for i, s := range names {
		rows, e := f.GetRows(s, excelize.Options{RawCellValue: true})
		if e != nil {
			t.Fatal(e)
		}
		if len(rows) != counts[i]+1 || rows[0][0] != "product_id" {
			t.Fatalf("%s has %d rows", s, len(rows))
		}
		for j, row := range rows[1:] {
			if !known[row[0]] {
				t.Fatalf("orphan %s row %d", s, j+2)
			}
			if i == 0 && (row[0] != p[j].ID || row[3] != strconv.Itoa(p[j].Price) || row[16] != strings.Join(p[j].Keywords, ", ")) {
				t.Fatalf("product mismatch at row %d", j+2)
			}
		}
		if s != "Product_Sizes" {
			continue
		}
		idx := 1
		for _, prod := range p {
			for n, size := range prod.Sizes {
				row := rows[idx]
				idx++
				if row[0] != prod.ID || row[1] != size.Label || row[2] != strconv.Itoa(n+1) {
					t.Fatalf("size order mismatch %s", prod.ID)
				}
				for k, header := range rows[0] {
					if !strings.HasSuffix(header, "_cm") {
						continue
					}
					if row[k] != size.Measurements[header] {
						t.Fatalf("incorrect %s at row %d", header, idx)
					}
				}
			}
		}
	}
}
