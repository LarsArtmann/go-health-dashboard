package dashboard_test

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
	dashboard "github.com/larsartmann/go-health-dashboard"
)

func TestZZDebugMobile(t *testing.T) {
	const nonce = "browser-mobile-nonce"
	s := setupDashboardWithHealthyServices(t, 9,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithEmbeddedDatastarSDK(),
	)
	defer s.cleanup()
	session := startBrowserSession(t, s, nonce)
	if err := chromedp.Do(session.ctx,
		chromedp.EmulateViewport(375, 667),
		chromedp.Navigate(session.server.URL+"/health"),
	); err != nil {
		t.Fatal(err)
	}
	waitForSubscriber(t, s.dash)
	var out string
	js := `(function(){
		var w = window.innerWidth, lines = ['iw='+w+' sw='+document.documentElement.scrollWidth];
		document.querySelectorAll('body *').forEach(function(e){
			var r = e.getBoundingClientRect();
			if (r.right > w + 1 && r.width > 0) lines.push(e.tagName+'.'+String(e.className).slice(0,90)+' r='+Math.round(r.right)+' w='+Math.round(r.width));
		});
		return lines.slice(0,40).join('\n');
	})()`
	if err := chromedp.Do(session.ctx, evalInto(js, &out)); err != nil {
		t.Fatal(err)
	}
	fmt.Println(out)
}
