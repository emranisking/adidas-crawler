package collectors

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"

	"adidas-crawler/internal/models"
)

// Import uses a fixed, explicit article selection. No fuzzy matching.
func Import(index, dom, charts string) ([]models.Product, error) {
	f, e := os.Open(index)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	var out []models.Product
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		p, err := FromIndex(s.Bytes())
		if err != nil {
			return nil, err
		}
		if dom != "" {
			b, e := os.ReadFile(filepath.Join(dom, p.ID+".html"))
			if e != nil {
				return nil, e
			}
			q, e := Parse(b, p.URL)
			if e != nil {
				return nil, fmt.Errorf("%s: %w", p.ID, e)
			}
			q.Listing = p.Listing
			q.Source = "adidas.jp (saved DOM)"
			q.Observed = ""
			p = q
		}
		if charts != "" {
			b, e := os.ReadFile(filepath.Join(charts, p.ID+".html"))
			if e != nil {
				return nil, e
			}
			if e = Supplement(&p, b); e != nil {
				return nil, fmt.Errorf("%s: %w", p.ID, e)
			}
		}
		out = append(out, p)
	}
	return out, s.Err()
}
