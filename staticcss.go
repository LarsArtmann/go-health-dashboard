package dashboard

import (
	_ "embed"
	"net/http"
)

//go:embed assets/css/dashboard.css
var dashboardCSS []byte

// StylesheetHandler returns an http.HandlerFunc that serves the precompiled
// Tailwind v4 stylesheet the zero-config page links in place of the Tailwind
// Play CDN. RegisterRoutes wires it at Routes.CSS; the asset is embedded in
// the binary, so the page needs no third-party origin and no inline styles.
// Rebuild the stylesheet with scripts/build-css.sh after class-name changes.
func (d *Dashboard) StylesheetHandler() http.HandlerFunc {
	asset := newStaticAsset("text/css; charset=utf-8", dashboardCSS)

	return asset.serve
}
