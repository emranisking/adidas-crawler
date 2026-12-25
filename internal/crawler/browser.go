package crawler

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/runtime"

	"adidas-crawler/internal/discovery"

	"github.com/chromedp/chromedp"
)

// NewBrowser shares a single Chrome instance. Each job gets a separate tab.
func NewBrowser(ctx context.Context, bin string) (context.Context, context.CancelFunc, error) {
	options := append([]chromedp.ExecAllocatorOption(nil), chromedp.DefaultExecAllocatorOptions[:]...)
	options = append(options, chromedp.Flag("lang", "ja-JP"), chromedp.WindowSize(1440, 1080), chromedp.UserAgent(agent))
	if bin != "" {
		options = append(options, chromedp.ExecPath(bin))
	}
	alloc, end := chromedp.NewExecAllocator(ctx, options...)
	browser, stop := chromedp.NewContext(alloc)
	closeAll := func() { stop(); end() }
	if err := chromedp.Run(browser); err != nil {
		closeAll()
		return nil, nil, err
	}
	return browser, closeAll, nil
}

const capture = `(async function() {
 const sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms));
 const visible=el=>el && el.getClientRects().length && !el.disabled && el.getAttribute("aria-disabled")!=="true";
 const buttons=()=>[...document.querySelectorAll("button,[role=button],summary")].filter(visible);
 const click=async el=>{el.scrollIntoView({block:"center"});el.click();await sleep(650)};
 const html=[];
 if(document.querySelector("#ctl00_mainContentPlaceHolder_lblInvalidRequest") || /access denied/i.test(document.title)) return "";
 for(const el of buttons()){
   if(/^(商品詳細|商品説明|詳細|商品の特徴|商品のレビュー|レビュー( *\([0-9,]+\))?|Description|Details|Reviews)$/i.test(el.textContent.trim())
      && el.getAttribute("aria-expanded")!=="true" && !el.parentElement.matches("details[open]")) await click(el);
 }
 const guides=[...buttons(),...[...document.querySelectorAll("a[href]")].filter(el=>visible(el) && (el.hash || el.getAttribute("href")==="#" || el.getAttribute("aria-haspopup")==="dialog") && el.origin===location.origin && el.pathname===location.pathname)];
 const guide=guides.find(el=>/^(サイズガイド|サイズ表を見る|サイズ表|Size guide|Size chart)$/i.test(el.textContent.trim()));
 if(guide){
   await click(guide);
   for(let i=0;i<12 && !document.querySelector("table tr td,[role=table] [role=cell]");i++)await sleep(200);
   for(const t of document.querySelectorAll("table,[role=table]"))html.push(t.outerHTML);
   const close=buttons().find(el=>/^(閉じる|Close)$/i.test((el.getAttribute("aria-label")||el.textContent).trim()));
   if(close)await click(close);
 }
 const cards=()=>[...document.querySelectorAll('[data-review-id],.BVRRReview,.bv-content-review,[data-auto-id=review],[itemprop=review]')];
 let prev=new Set();
 const captureReviews=()=>{for(const el of cards()){const key=el.innerText;if(!prev.has(key)){html.push(el.outerHTML);prev.add(key)}}};
 for(let i=0;i<MAX_PAGES;i++){
   captureReviews();
   const next=[...document.querySelectorAll('.bv-content-btn-pages-load-more,.BVRRNextPage a,[data-auto-id=reviews-load-more],[data-auto-id=reviews-next]')].find(visible);
   if(!next || i+1>=MAX_PAGES)break;
   const before=prev.size;
   await click(next);
   for(let j=0;j<8;j++){captureReviews();if(prev.size!==before)break;await sleep(200)}
   if(prev.size===before)break;
 }
 const copy=document.documentElement.cloneNode(true);
 copy.querySelectorAll("script:not([type='application/ld+json']),style,noscript").forEach(n=>n.remove());
 return copy.outerHTML+'<div class="captured-size-and-reviews">'+html.join("")+"</div>";
})()`

func render(browser context.Context, addr string, reviewPages int) ([]byte, error) {
	tab, closeTab := chromedp.NewContext(browser)
	defer closeTab()
	ctx, cancel := context.WithTimeout(tab, time.Duration(35+3*reviewPages)*time.Second)
	defer cancel()
	var raw, final string
	script := strings.ReplaceAll(capture, "MAX_PAGES", strconv.Itoa(reviewPages))
	err := chromedp.Run(ctx, chromedp.Navigate(addr), chromedp.WaitReady("body"), chromedp.Sleep(time.Second),
		chromedp.Evaluate(script, &raw, func(p *runtime.EvaluateParams) *runtime.EvaluateParams { return p.WithAwaitPromise(true) }),
		chromedp.Location(&final))
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, ErrDenied
	}
	if len(raw) > maxPage {
		return nil, errors.New("rendered page exceeds limit")
	}
	if discovery.ID(addr) != discovery.ID(final) {
		return nil, errors.New("unexpected browser destination")
	}
	return []byte(raw), nil
}
