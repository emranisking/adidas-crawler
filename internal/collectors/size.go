package collectors

import (
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"adidas-crawler/internal/models"
)

var keys = map[string]string{
	"胸囲": "chest_cm", "胸周り": "chest_cm", "胸まわり": "chest_cm", "バスト": "chest_cm", "chest": "chest_cm", "chest size": "chest_cm",
	"うしろ着丈": "back_length_cm", "後ろ着丈": "back_length_cm", "後着丈": "back_length_cm", "背丈": "back_length_cm", "back length": "back_length_cm",
	"身幅": "body_width_cm", "着丈": "length_cm", "肩幅": "shoulder_width_cm", "袖丈": "sleeve_cm", "ラグラン袖丈": "raglan_sleeve_cm", "袖口幅": "cuff_width_cm", "袖口周り": "cuff_circumference_cm", "裾幅": "hem_width_cm", "ウエスト": "waist_cm", "股下": "inseam_cm", "ヒップ": "hip_cm", "裄丈": "neck_to_cuff_cm",
}
var cm = regexp.MustCompile("(?i) *[（(]?cm[)）]? *$")

func metric(s string) string {
	name := strings.ToLower(clean(cm.ReplaceAllString(s, "")))
	if k, ok := keys[name]; ok {
		return k
	}
	return clean(s)
}
func sizeKey(s string) string { return strings.TrimPrefix(strings.ToUpper(clean(s)), "J/") }
func validLabel(label string) bool {
	switch sizeKey(label) {
	case "", "AAA", "-", "…", "サイズ", "SIZE", "サイズガイド", "サイズを選択":
		return false
	}
	return len([]rune(label)) <= 35
}
func matrix(table *goquery.Selection) (rows [][]string) {
	table.Find("tr,[role=row]").Each(func(_ int, tr *goquery.Selection) {
		var cells []string
		tr.ChildrenFiltered("td,th,[role=cell],[role=columnheader],[role=rowheader]").Each(func(_ int, td *goquery.Selection) {
			cells = append(cells, clean(td.Text()))
		})
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	})
	return
}
func parseGrid(grid [][]string, src string) []models.Size {
	if len(grid) < 2 || len(grid[0]) < 2 {
		return nil
	}
	// Detect sizes down the left vs sizes across the top.
	for _, v := range grid[0][1:] {
		if _, ok := keys[strings.ToLower(cm.ReplaceAllString(v, ""))]; ok {
			rotated := make([][]string, len(grid[0]))
			for _, row := range grid {
				if len(row) != len(rotated) {
					return nil
				}
				for i, cell := range row {
					rotated[i] = append(rotated[i], cell)
				}
			}
			grid = rotated
			break
		}
	}
	var sizes []models.Size
	for i, label := range grid[0][1:] {
		if !validLabel(label) {
			continue
		}
		values := map[string]string{}
		for _, row := range grid[1:] {
			if len(row) != len(grid[0]) || row[0] == "" {
				continue
			} // never shift a ragged row into the wrong sizes
			val := row[i+1]
			if val == "" || val == "-" || val == "—" {
				continue
			}
			k := metric(row[0])
			if strings.HasSuffix(k, "_cm") {
				val = clean(cm.ReplaceAllString(val, ""))
			}
			values[k] = val
		}
		if len(values) > 0 {
			sizes = append(sizes, models.Size{Source: src, Label: label, Measurements: values})
		}
	}
	return sizes
}
func tables(doc *goquery.Document, src string) []models.Size {
	var best []models.Size
	consider := func(rows [][]string) {
		sizes := parseGrid(rows, src)
		if len(sizes) > len(best) {
			best = sizes
		}
	}
	doc.Find(".combined_table").Each(func(_ int, group *goquery.Selection) {
		left := matrix(group.Find(".combined_table_left table").First())
		right := matrix(group.Find(".combined_table_right table").First())
		if len(left) == 0 || len(left) != len(right) {
			return
		}
		for i, row := range right {
			right[i] = append([]string{left[i][0]}, row...)
		}
		consider(right)
	})
	doc.Find("table,[role=table]").Each(func(_ int, t *goquery.Selection) {
		if t.ParentsFiltered(".combined_table").Length() > 0 || t.Find("table").Length() > 0 {
			return
		}
		rows := matrix(t)
		if len(rows) < 2 {
			return
		}
		if t.Is("[data-size-chart],.size-chart") || t.ParentsFiltered("[class*=size],[class*=Size],[data-auto-id*=size]").Length() > 0 {
			consider(rows)
			return
		}
		for _, r := range rows {
			for _, cell := range r {
				if _, found := keys[strings.ToLower(cm.ReplaceAllString(cell, ""))]; found {
					consider(rows)
					return
				}
			}
		}
	})
	return best
}
func setStock(p *models.Product, label string, stock bool, src string) {
	label = clean(label)
	if !validLabel(label) {
		return
	}
	for i, s := range p.Sizes {
		if sizeKey(s.Label) == sizeKey(label) {
			if s.Available == nil {
				p.Sizes[i].Available = ptr(stock)
				p.Sizes[i].StockSource = src
			}
			return
		}
	}
	p.Sizes = append(p.Sizes, models.Size{Source: src, Label: label, Available: ptr(stock), StockSource: src})
}
func readSizes(doc *goquery.Document, p *models.Product) {
	p.Sizes = tables(doc, p.URL)
	doc.Find("[data-auto-id='size-selector'] button,button[data-auto-id*='size-selector'],[data-size],.size-selector button,.sizeSelector button").Each(func(_ int, b *goquery.Selection) {
		label := b.AttrOr("data-size", first(b, "[data-auto-id='size-selector-size']"))
		if label == "" {
			label = b.Text()
		}
		disabled := b.Is("[disabled],[aria-disabled=true],[data-available=false],[data-stock='0'],[class*=sold-out],[class*=unavailable],[class*=disabled]") || strings.Contains(b.Text(), "在庫なし")
		if b.Is("button,option,[role=button],[data-available],[data-stock]") {
			setStock(p, strings.ReplaceAll(label, "在庫なし", ""), !disabled, p.URL)
		}
	})
}
