package storage

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"adidas-crawler/internal/models"

	"github.com/xuri/excelize/v2"
)

func TestExcelRoundTrip(t *testing.T) {
	yes, no, count, zero, rate := true, false, 6, 0, 87.5
	const shop = "https://example.org/AB1234.html"
	const extra = "https://example.net/ab1234/"
	const listing = "https://example.org/men"
	const literal = "=1+2"
	products := []models.Product{{
		ID: "AB1234", Name: "長袖シャツ", URL: shop, Listing: listing, Supplement: extra, Price: 4900,
		Images:   []string{"https://example.org/front.jpg", "https://example.org/back.jpg"},
		Keywords: []string{"長袖", "ジム"}, Bullets: []string{"赤", "ポリエステル"},
		Features: []models.Feature{{Name: "UV", Description: "紫外線対策"}},
		Sizes: []models.Size{
			{Label: "S", Available: &no, Measurements: map[string]string{"chest_cm": "70.5", "back_length_cm": "60"}},
			{Label: "L", Available: &yes, Measurements: map[string]string{"waist_cm": "50-56"}, Source: extra, StockSource: extra},
			{Label: "XL"},
		},
		Ratings: models.Ratings{Overall: 4.3, Count: &count, Recommended: &rate, Criteria: map[string]float64{"fit": 2.6}},
		Reviews: []models.Review{
			{ID: "001", Author: "0003", Date: "2026年1月2日", Title: literal, Rating: 4, Body: "とても良い"},
			{ID: "002", Source: extra, Truncated: true},
			{ID: "003", Source: shop},
		},
		Coordinated: []models.Related{{ID: "AB9876", URL: "file:///invalid"}},
	}, {
		ID: "000123", Ratings: models.Ratings{Count: &zero, Criteria: map[string]float64{"durability": 3.5}},
		Sizes: []models.Size{{Label: "M", Measurements: map[string]string{"arm_cm": "34", "size": "別表"}}},
	}}
	f := openExport(t, products)
	want := []string{"Products", "Product_Sizes", "Reviews", "Review_Ratings", "Coordinated_Products"}
	if got := f.GetSheetList(); !slices.Equal(got, want) {
		t.Fatalf("sheets: %v", got)
	}
	for _, sheet := range want {
		panes, err := f.GetPanes(sheet)
		if err != nil || !panes.Freeze || panes.TopLeftCell != "B2" {
			t.Fatalf("%s freeze panes: %+v, %v", sheet, panes, err)
		}
		checkCells(t, f, sheet, map[string]string{"A1": "product_id", "A2": "AB1234"})
	}
	checkCells(t, f, "Products", map[string]string{
		"B2": "長袖シャツ", "D2": "4900", "E2": "", "G2": "L", "H2": shop + "\n" + extra, "K2": shop,
		"L2": products[0].Images[0], "O2": "赤\nポリエステル", "P2": "UV  紫外線対策",
		"Q2": "長袖, ジム", "U2": extra, "V2": listing, "W2": products[0].Images[1], "A3": "000123",
	})
	checkCells(t, f, "Product_Sizes", map[string]string{
		"B2": "S", "B3": "L", "B4": "XL", "C2": "1", "C4": "3", "C5": "1",
		"D2": "0", "D3": "1", "D4": "", "E2": "70.5", "F2": "60", "G1": "arm_cm",
		"G5": "34", "H1": "measurement_size", "H5": "別表", "I3": "50-56", "J2": shop, "J3": extra,
		"K2": shop, "K3": extra, "K4": "",
	})
	checkCells(t, f, "Review_Ratings", map[string]string{
		"B2": "4.3", "C2": "6", "D2": "2", "E2": "0.875", "F2": "2.6", "G2": "", "J3": "3.5",
		"K2": shop, "B3": "", "C3": "0", "E3": "",
	})
	checkCells(t, f, "Reviews", map[string]string{
		"B2": "001", "C2": "0003", "E2": "4", "F2": literal, "H2": shop, "H3": extra, "I2": "0", "I3": "1",
	})
	checkCells(t, f, "Coordinated_Products", map[string]string{"B2": "AB9876", "D2": ""})
	if got, err := f.GetCellValue("Reviews", "D2"); err != nil || got != "2026-01-02" {
		t.Errorf("date: got %q, %v", got, err)
	}
	if formula, err := f.GetCellFormula("Reviews", "F2"); err != nil || formula != "" {
		t.Errorf("untrusted review became a formula: %q, %v", formula, err)
	}
	if ok, got, err := f.GetCellHyperLink("Products", "K2"); err != nil || !ok || got != shop {
		t.Errorf("product link: %v, %s, %v", ok, got, err)
	}
	if ok, _, err := f.GetCellHyperLink("Coordinated_Products", "F2"); err != nil || ok {
		t.Errorf("unsafe link: %v, %v", ok, err)
	}
}

func TestExcelEmptyChildren(t *testing.T) {
	f := openExport(t, []models.Product{{ID: "AB1234"}})
	for _, name := range []string{"Product_Sizes", "Reviews", "Coordinated_Products"} {
		rows, err := f.GetRows(name)
		if err != nil || len(rows) != 1 || rows[0][0] != "product_id" {
			t.Errorf("%s should contain just its header, got %v, %v", name, rows, err)
		}
	}
}

func TestExcelFailureKeepsPreviousFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "previous.xlsx")
	if err := os.WriteFile(path, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	err := WriteExcel(path, []models.Product{{ID: "AB1234", Name: strings.Repeat("字", 32768)}})
	if err == nil || !strings.Contains(err.Error(), "B2") {
		t.Fatalf("expected cell limit error, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "previous" {
		t.Fatalf("previous file changed: %v", err)
	}
}

func openExport(t *testing.T, products []models.Product) *excelize.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "output", "adidas_products.xlsx")
	if err := WriteExcel(path, products); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func checkCells(t *testing.T, f *excelize.File, sheet string, expected map[string]string) {
	t.Helper()
	for cell, want := range expected {
		got, err := f.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		if err != nil || got != want {
			t.Errorf("%s!%s: got %q (%v), want %q", sheet, cell, got, err, want)
		}
	}
}
