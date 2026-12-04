package dashboard

import (
	"embed"
	"net/http"
)

//go:embed favicon.svg
var faviconFS embed.FS

// readFavicon returns the embedded brand mark.
func readFavicon() []byte {
	data, err := faviconFS.ReadFile("favicon.svg")
	if err != nil {
		panic("dashboard: embedded favicon.svg is missing: " + err.Error())
	}

	return data
}

// FaviconHandler returns an http.HandlerFunc that serves the dashboard's
// brand mark (the embedded favicon variant) as an SVG image. Register it at
// your favicon route. The same file is the canonical brand asset the flake
// exposes as brandAssets, and the page header renders that route beside the
// title, so tab identity, header identity, and downstream tile logos stay
// one mark.
func (d *Dashboard) FaviconHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		newStaticAsset("image/svg+xml", readFavicon()).serve(w, r)
	}
}
