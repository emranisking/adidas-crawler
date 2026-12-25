package collectors

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }
func first(s *goquery.Selection, selector string) string {
	return clean(s.Find(selector).First().Text())
}
func appendUnique(a []string, values ...string) []string {
outer:
	for _, v := range values {
		v = clean(v)
		if v == "" {
			continue
		}
		for _, s := range a {
			if s == v {
				continue outer
			}
		}
		a = append(a, v)
	}
	return a
}
func texts(s *goquery.Selection, query string) (out []string) {
	s.Find(query).Each(func(_ int, n *goquery.Selection) { out = appendUnique(out, n.Text()) })
	return
}

var number = regexp.MustCompile("[0-9]+(?:[.][0-9]+)?")

func decimal(s string) float64 {
	v, _ := strconv.ParseFloat(number.FindString(strings.ReplaceAll(s, ",", "")), 64)
	return v
}
func integer(s string) int { return int(decimal(s)) }
func ptr[T any](v T) *T    { return &v }
