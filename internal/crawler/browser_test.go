package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"adidas-crawler/internal/collectors"
)

// This test uses only a local page. Enable it with CHROME_BIN.
func TestRenderedChartAndReviews(t *testing.T) {
	binary := os.Getenv("CHROME_BIN")
	if binary == "" {
		t.Skip("set CHROME_BIN for the offline browser integration test")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><html><body>
   <h1>Test</h1><span class="price-current">¥5,500</span>
   <button onclick="document.querySelector('dialog').showModal()">サイズガイド</button>
   <dialog><table><tr><th></th><th>S</th><th>M</th></tr><tr><th>胸囲</th><td>93cm</td><td>98cm</td></tr><tr><th>うしろ着丈</th><td>70cm</td><td>71cm</td></tr></table>
   <button onclick="this.parentElement.remove()">閉じる</button></dialog>
   <section data-review-id="one"><h3>Review 1</h3></section>
   <button data-auto-id="reviews-next" onclick="let card=document.querySelector('section');card.dataset.reviewId='two';card.firstChild.textContent='Review 2';this.remove()">次へ</button>
   </body></html>`)
	}))
	defer s.Close()
	ctx, cancel, e := NewBrowser(context.Background(), binary)
	if e != nil {
		t.Fatal(e)
	}
	defer cancel()
	raw, e := render(ctx, s.URL, 3)
	if e != nil {
		t.Fatal(e)
	}
	p, e := collectors.Parse(raw, "https://www.adidas.jp/test/TE1234.html")
	if e != nil || len(p.Sizes) != 2 || p.Sizes[1].Measurements["chest_cm"] != "98" || len(p.Reviews) != 2 {
		t.Fatal(e, p)
	}
}
