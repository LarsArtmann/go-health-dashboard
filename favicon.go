package dashboard

import (
	"embed"
	"net/http"
)

//go:embed favicon.svg
var faviconFS embed.FS

// FaviconHandler returns an http.HandlerFunc that serves the dashboard's
// brand mark (the embedded favicon variant) as an SVG image. Register it at
// your favicon route. The same file is the canonical brand asset the flake
// exposes as brandAssets, and the page header renders that route beside the
// title, so tab identity, header identity, and downstream tile logos stay
// one mark.
func (d *Dashboard) FaviconHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		data, err := faviconFS.ReadFile("favicon.svg")
		if err != nil {
			http.Error(w, "dashboard: favicon not found", http.StatusInternalServerError)

			return
		}

		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		writeBody(w, data)
	}
}
