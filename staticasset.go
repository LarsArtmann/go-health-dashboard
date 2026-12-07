package dashboard

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

// staticAsset is an immutable embedded file served to browsers: its bytes
// are fixed at build time, so a content hash is a valid validator for the
// lifetime of the binary.
type staticAsset struct {
	contentType string
	body        []byte

	etagOnce sync.Once
	etag     string
}

func newStaticAsset(contentType string, body []byte) *staticAsset {
	return &staticAsset{contentType: contentType, body: body}
}

// serve answers with the asset body, or 304 when the request carries a
// matching If-None-Match (RFC 9110 §13.1.2: the list form, the wildcard and
// weak comparison all count). The ETag is the quoted hex SHA-256 of the
// body, so it changes whenever the asset's bytes change.
//
// The cache policy is revalidate on every use (public, max-age=0,
// must-revalidate). An asset's URL is stable across binary upgrades while
// its bytes are not. The ETag turns an unchanged asset into a cheap 304 and
// a changed one into an immediate fetch, so a page rendered by a new binary
// never loads the previous release's stylesheet or SDK. The former
// max-age=86400 let a browser keep serving the previous release's
// stylesheet or SDK from cache for up to a day after an upgrade, because
// the validator was only consulted once that lifetime had expired.
func (a *staticAsset) serve(w http.ResponseWriter, r *http.Request) {
	a.etagOnce.Do(func() {
		a.etag = fmt.Sprintf(`"%x"`, sha256.Sum256(a.body))
	})

	w.Header().Set("ETag", a.etag)
	w.Header().Set("Cache-Control", "public, max-age=0, must-revalidate")

	if notModified(r.Header.Get("If-None-Match"), a.etag) {
		w.WriteHeader(http.StatusNotModified)

		return
	}

	w.Header().Set("Content-Type", a.contentType)
	writeBody(w, a.body)
}

// notModified reports whether an If-None-Match header value matches the
// asset's ETag. An empty header never matches.
func notModified(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" {
		return false
	}

	if strings.TrimSpace(ifNoneMatch) == "*" {
		return true
	}

	for candidate := range strings.SplitSeq(ifNoneMatch, ",") {
		candidate = strings.TrimSpace(candidate)
		candidate = strings.TrimPrefix(candidate, "W/")

		if candidate == etag {
			return true
		}
	}

	return false
}
