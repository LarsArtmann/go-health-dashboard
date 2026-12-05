package dashboard

import (
	_ "embed"
	"net/http"
)

//go:embed favicon.svg
var faviconSVG []byte

// FaviconHandler returns an http.HandlerFunc that serves the dashboard's
// brand mark (the embedded favicon variant) as an SVG image. Register it at
// your favicon route. The same file is the canonical brand asset the flake
// exposes as brandAssets, and the page header renders that route beside the
// title, so tab identity, header identity, and downstream tile logos stay
// one mark.
func (d *Dashboard) FaviconHandler() http.HandlerFunc {
	asset := newStaticAsset("image/svg+xml", faviconSVG)

	return asset.serve
}
