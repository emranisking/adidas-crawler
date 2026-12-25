package storage

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"adidas-crawler/internal/models"

	"github.com/xuri/excelize/v2"
)

// WriteExcel exports one relational snapshot. The old file stays intact if
// assembly or serialization fails, including when an Excel limit is exceeded.
func WriteExcel(path string, products []models.Product) error {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetDefaultFont("Helvetica Neue"); err != nil {
		return err
	}
	mode, iterate, count := "autoNoTable", true, uint(100)
	if err := f.SetCalcProps(&excelize.CalcPropsOptions{
		CalcMode: &mode, Iterate: &iterate, IterateCount: &count,
	}); err != nil {
		return err
	}
	styles, err := newStyles(f)
	if err != nil {
		return err
	}
	for i, table := range makeTables(products) {
		if i == 0 {
			err = f.SetSheetName("Sheet1", table.name)
		} else {
			_, err = f.NewSheet(table.name)
		}
		if err != nil {
			return err
		}
		if err := table.write(f, styles); err != nil {
			return fmt.Errorf("sheet %s: %w", table.name, err)
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".workbook-*.xlsx")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := errors.Join(f.Write(tmp), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

type column struct {
	label string
	width float64
	kind  int
}

type excelTable struct {
	name string
	cols []column
	rows [][]any
}

func makeTables(products []models.Product) []excelTable {
	// Keep a fixed core schema even on empty sheets, then add the union
	// of all observed fields so a later garment cannot lose a measurement.
	metrics, criteria := map[string]bool{}, map[string]bool{}
	imageCount := 1
	for _, p := range products {
		imageCount = max(imageCount, len(p.Images))
		for _, s := range p.Sizes {
			for k := range s.Measurements {
				metrics[k] = true
			}
		}
		for k := range p.Ratings.Criteria {
			criteria[k] = true
		}
	}
	sizes := fieldOrder(metrics, "chest_cm", "back_length_cm")
	ratings := fieldOrder(criteria, "fit", "length", "quality", "comfort")
	id := column{"product_id", 17, key}
	main := excelTable{name: "Products", cols: []column{
		id, {"product_name", 44, plain}, {"category", 32, plain},
		{"price_jpy", 16, yen}, {"list_price_jpy", 19, yen}, {"color", 28, plain},
		{"available_sizes", 30, plain}, {"availability_source", 65, link}, {"sense_of_size", 32, plain},
		{"breadcrumb", 50, plain}, {"product_url", 72, link}, {"image_url", 72, link},
		{"description_title", 48, plain}, {"description", 78, plain}, {"details", 66, plain},
		{"special_functions", 56, plain}, {"keywords", 52, plain},
		{"source", 34, plain}, {"observed_at", 30, plain}, {"notes", 56, plain}, {"supplement_url", 65, link},
		{"listing_url", 72, link},
	}}
	for i := 2; i <= imageCount; i++ {
		main.cols = append(main.cols, column{"image_url_" + strconv.Itoa(i), 72, link})
	}
	measure := excelTable{name: "Product_Sizes", cols: []column{
		id, {"size", 18, plain}, {"size_order", 17, number}, {"available", 16, centered},
	}}
	measure.appendFields(sizes, "measurement_", "size_source", "stock_source")
	reviews := excelTable{name: "Reviews", cols: []column{
		id, {"review_id", 23, plain}, {"reviewer_id", 24, plain}, {"date", 18, date},
		{"rating", 14, number}, {"review_title", 42, plain}, {"review_description", 76, plain},
		{"review_source", 72, link}, {"truncated", 17, centered},
	}}
	summary := excelTable{name: "Review_Ratings", cols: []column{
		id, {"overall_rating", 20, number}, {"review_count", 19, number},
		{"reviews_collected", 24, number}, {"recommended_rate", 25, percent},
	}}
	summary.appendFields(ratings, "criterion_", "rating_source")
	related := excelTable{name: "Coordinated_Products", cols: []column{
		id, {"coordinated_product_id", 30, key}, {"product_name", 44, plain},
		{"price_jpy", 16, yen}, {"image_url", 72, link}, {"product_url", 72, link},
	}}

	for _, p := range products {
		var available, stockSources, features []string
		for i, s := range p.Sizes {
			var stock string
			if s.Available != nil {
				stock = cmp.Or(s.StockSource, p.URL)
				if !slices.Contains(stockSources, stock) {
					stockSources = append(stockSources, stock)
				}
				if *s.Available {
					available = append(available, s.Label)
				}
			}
			row := []any{p.ID, s.Label, i + 1, optional(s.Available)}
			for _, k := range sizes {
				row = append(row, measurement(s.Measurements[k]))
			}
			measure.rows = append(measure.rows, append(row, cmp.Or(s.Source, p.URL), stock))
		}
		for _, feat := range p.Features {
			features = append(features, strings.TrimSpace(feat.Name+"  "+feat.Description))
		}
		images := make([]string, imageCount)
		copy(images, p.Images)
		row := []any{p.ID, p.Name, p.Category, positive(p.Price), positive(p.ListPrice), p.Color,
			strings.Join(available, ", "), strings.Join(stockSources, "\n"), p.Fit,
			strings.Join(p.Breadcrumb, " / "), p.URL, images[0],
			p.Title, p.Description, strings.Join(p.Bullets, "\n"), strings.Join(features, "\n"),
			strings.Join(p.Keywords, ", "), p.Source, p.Observed, strings.Join(p.Notes, "\n"), p.Supplement, p.Listing}
		for _, image := range images[1:] {
			row = append(row, image)
		}
		main.rows = append(main.rows, row)
		// The shop's aggregate describes its own reviews only.
		collected := 0
		for _, rv := range p.Reviews {
			source := cmp.Or(rv.Source, p.URL)
			if source == p.URL {
				collected++
			}
			reviews.rows = append(reviews.rows, []any{p.ID, rv.ID, rv.Author, reviewDate(rv.Date),
				positive(rv.Rating), rv.Title, rv.Body, source, rv.Truncated})
		}
		r := p.Ratings
		var rate any
		if r.Recommended != nil {
			rate = *r.Recommended / 100
		}
		row = []any{p.ID, positive(r.Overall), optional(r.Count), collected, rate}
		for _, k := range ratings {
			value, ok := r.Criteria[k]
			if ok {
				row = append(row, value)
			} else {
				row = append(row, nil)
			}
		}
		summary.rows = append(summary.rows, append(row, p.URL))
		for _, item := range p.Coordinated {
			related.rows = append(related.rows, []any{p.ID, item.ID, item.Name, positive(item.Price), item.Image, item.URL})
		}
	}
	return []excelTable{main, measure, reviews, summary, related}
}

func fieldOrder(keys map[string]bool, first ...string) []string {
	for _, k := range first {
		delete(keys, k)
	}
	var extra []string
	for k := range keys {
		extra = append(extra, k)
	}
	sort.Strings(extra)
	return append(first, extra...)
}

func (t *excelTable) appendFields(fields []string, prefix string, sources ...string) {
	used := map[string]bool{}
	for _, source := range sources {
		used[source] = true
	}
	for _, col := range t.cols {
		used[strings.ToLower(col.label)] = true
	}
	for _, k := range fields {
		for strings.TrimSpace(k) == "" || used[strings.ToLower(k)] {
			k = prefix + k
		}
		used[strings.ToLower(k)] = true
		t.cols = append(t.cols, column{k, min(50, max(17, float64(displayWidth(k)+6))), number})
	}
	for _, source := range sources {
		t.cols = append(t.cols, column{source, 72, link})
	}
}

func optional[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func positive[T int | float64](v T) any {
	if v > 0 {
		return v
	}
	return nil
}

// A range or a measurement annotated by the shop must remain verbatim.
func measurement(s string) any {
	if n, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
		return n
	}
	return s
}

func reviewDate(s string) any {
	for _, layout := range []string{time.DateOnly, "2006年1月2日", time.RFC3339} {
		if d, err := time.Parse(layout, s); err == nil {
			return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
		}
	}
	return s
}

const (
	plain = iota
	key
	number
	centered
	yen
	percent
	date
	link
	header
)

// Keep the style count independent of the number of products and reviews.
type styleIDs [header + 1][2]int

func newStyles(f *excelize.File) (styleIDs, error) {
	var ids styleIDs
	formats := map[int]string{yen: `"¥"#,##0`, percent: "0.0%", date: "yyyy-mm-dd"}
	for kind := range ids {
		for band, bg := range []string{"FFFFFF", "F0F5F8"} {
			font := &excelize.Font{Family: "Helvetica Neue", Size: 10, Color: "1F3040"}
			align := &excelize.Alignment{Vertical: "center", Horizontal: "left", WrapText: true}
			st := &excelize.Style{Font: font, Alignment: align}
			switch kind {
			case header:
				font.Color, font.Bold, bg = "FFFFFF", true, "233B50"
				align.Horizontal = "center"
				st.Border = []excelize.Border{{Type: "right", Color: "FFFFFF", Style: 1}}
			case key:
				font.Color, font.Bold = "233B50", true
			case centered:
				align.Horizontal = "center"
			case number, yen, percent, date:
				align.Horizontal = "right"
				if format, ok := formats[kind]; ok {
					st.CustomNumFmt = &format
				}
			case link:
				font.Color, font.Underline = "145B80", "single"
			}
			if align.Horizontal != "center" {
				align.Indent = 1
			}
			st.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{bg}}
			id, err := f.NewStyle(st)
			if err != nil {
				return ids, err
			}
			ids[kind][band] = id
		}
	}
	return ids, nil
}

func (t excelTable) write(f *excelize.File, styles styleIDs) error {
	if len(t.rows)+1 > excelize.TotalRows || len(t.cols) > excelize.MaxColumns {
		return fmt.Errorf("table exceeds Excel limits (%d rows, %d columns)", len(t.rows)+1, len(t.cols))
	}
	if err := sheetLayout(f, t.name); err != nil {
		return err
	}
	letters := make([]string, len(t.cols))
	labels := make([]any, len(t.cols))
	for i, col := range t.cols {
		letters[i], _ = excelize.ColumnNumberToName(i + 1)
		labels[i] = col.label
		if err := f.SetColWidth(t.name, letters[i], letters[i], col.width); err != nil {
			return err
		}
	}
	for row := 1; row <= len(t.rows)+1; row++ {
		values := labels
		if row > 1 {
			values = t.rows[row-2]
		}
		if err := t.writeRow(f, styles, row, letters, values); err != nil {
			return err
		}
	}
	extent := "A1:" + letters[len(letters)-1] + strconv.Itoa(len(t.rows)+1)
	// Read-only spreadsheet clients can skip data beyond a stale A1 dimension.
	if err := f.SetSheetDimension(t.name, extent); err != nil {
		return err
	}
	return f.AutoFilter(t.name, extent, nil)
}

func sheetLayout(f *excelize.File, name string) error {
	noGrid, landscape, margin := false, "landscape", 0.25
	if err := f.SetSheetView(name, 0, &excelize.ViewOptions{ShowGridLines: &noGrid}); err != nil {
		return err
	}
	if err := f.SetPageLayout(name, &excelize.PageLayoutOptions{Orientation: &landscape}); err != nil {
		return err
	}
	if err := f.SetPageMargins(name, &excelize.PageLayoutMarginsOptions{
		Right: &margin, Left: &margin, Top: &margin, Bottom: &margin,
	}); err != nil {
		return err
	}
	if err := f.SetDefinedName(&excelize.DefinedName{
		Name: "_xlnm.Print_Titles", Scope: name, RefersTo: name + "!$1:$1," + name + "!$A:$A",
	}); err != nil {
		return err
	}
	return f.SetPanes(name, &excelize.Panes{Freeze: true, XSplit: 1, YSplit: 1,
		TopLeftCell: "B2", ActivePane: "bottomRight",
		Selection: []excelize.Selection{{Pane: "bottomRight", ActiveCell: "B2", SQRef: "B2"}},
	})
}

func (t excelTable) writeRow(f *excelize.File, styles styleIDs, row int, letters []string, values []any) error {
	lines := 1
	for i, value := range values {
		cell := letters[i] + strconv.Itoa(row)
		kind := t.cols[i].kind
		if row == 1 {
			kind = header
		}
		if s, ok := value.(string); ok && s != "" {
			// Excelize silently truncates long strings. Fail before publishing
			// a lossy workbook and keep the full JSON observation available.
			if len(s) > excelize.TotalCellChars && len(utf16.Encode([]rune(s))) > excelize.TotalCellChars {
				return fmt.Errorf("%s exceeds Excel's cell text limit", cell)
			}
			lines = max(lines, lineCount(s, int(t.cols[i].width)-5))
			if kind == link {
				u, err := url.Parse(s)
				if err == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http") {
					if err := f.SetCellHyperLink(t.name, cell, s, "External"); err != nil {
						return err
					}
				} else {
					kind = plain
				}
			}
		}
		// SetCellValue dispatches strings to SetCellStr, keeping untrusted
		// review text literal even if it begins with an equals sign.
		if value != nil && value != "" {
			if err := f.SetCellValue(t.name, cell, value); err != nil {
				return err
			}
		}
		if err := f.SetCellStyle(t.name, cell, cell, styles[kind][row%2]); err != nil {
			return err
		}
	}
	height := min(excelize.MaxRowHeight, max(23, 15*lines+6))
	if row == 1 {
		height = max(32, height)
	}
	return f.SetRowHeight(t.name, row, float64(height))
}

func lineCount(s string, width int) int {
	n := 0
	for _, part := range strings.Split(s, "\n") {
		n += max(1, (displayWidth(part)+width-1)/width)
	}
	return n
}

// Japanese full-width characters generally occupy two Latin digit widths.
func displayWidth(s string) int {
	width := 0
	for _, r := range s {
		width++
		if r >= 0x2e80 {
			width++
		}
	}
	return width
}
