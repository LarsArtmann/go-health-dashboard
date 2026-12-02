package dashboard

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// brandAssetDir is the canonical brand-asset tree. The flake exposes it as
// the package's brandAssets passthru so SystemNix's PapDashboard tile pack
// serves the SAME mark the dashboard renders; favicon.svg at the package
// root is the embedded copy favicon.go serves (a Go binary cannot embed
// across the package-dir boundary, so the copy is committed).
const brandAssetDir = "assets/logo"

// TestBrandAssetsSync pins the embedded favicon to the canonical
// assets/logo/favicon.svg. Moving one tree without the other would split
// the dashboard's identity in two: the tab and header would show one mark
// while downstream PapDashboard tiles show another.
func TestBrandAssetsSync(t *testing.T) {
	t.Parallel()

	embedded, err := os.ReadFile("favicon.svg")
	if err != nil {
		t.Fatalf("read embedded favicon.svg: %v", err)
	}

	canonical, err := os.ReadFile(filepath.Join(brandAssetDir, "favicon.svg"))
	if err != nil {
		t.Fatalf("read canonical %s/favicon.svg: %v", brandAssetDir, err)
	}

	if !bytes.Equal(embedded, canonical) {
		t.Errorf(
			"favicon.svg drifted from the canonical %s/favicon.svg — sync the embedded copy with the brand asset",
			brandAssetDir,
		)
	}
}

// TestBrandAssetsSelfContained locks the invariant that a brand asset is
// served STANDALONE — as a browser-tab icon and as a PapDashboard tile
// <img>, both outside the dashboard's DOM. Anything that resolves against
// the host document (currentColor, CSS custom properties) would fall back
// to the user agent default there, so the mark must carry its own colors.
// The favicon this replaced used currentColor for its stroke.
func TestBrandAssetsSelfContained(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"favicon.svg", "go-health-dashboard.svg"} {
		data, err := os.ReadFile(filepath.Join(brandAssetDir, name))
		if err != nil {
			t.Fatalf("read %s/%s: %v", brandAssetDir, name, err)
		}

		for _, contextDependent := range []string{"currentColor", "var(--"} {
			if bytes.Contains(data, []byte(contextDependent)) {
				t.Errorf(
					"%s/%s uses %q — a standalone image resolves it to the UA default",
					brandAssetDir,
					name,
					contextDependent,
				)
			}
		}
	}
}

// TestView_HeaderBrandMark proves the page header carries the mark and
// that the mark's source is the configured favicon route (so WithBasePath
// and WithRoutes moves the image with the route), sitting inside the <h1>
// beside the title text.
func TestView_HeaderBrandMark(t *testing.T) {
	t.Parallel()

	vm := goldenViewModel(t)
	vm.FaviconURL = "/admin/favicon.svg"

	html := renderViewString(t, vm)

	img := `<img src="/admin/favicon.svg" alt="" aria-hidden="true"`
	idx := strings.Index(html, img)
	if idx < 0 {
		t.Fatalf("header brand mark missing: want %q in rendered page", img)
	}

	headingStart := strings.LastIndex(html[:idx], "<h1")
	headingEnd := strings.Index(html[idx:], "</h1>")
	if headingStart < 0 || headingEnd < 0 {
		t.Fatalf(
			"brand mark must render inside the page <h1> (headingStart=%d, headingEnd=%d)",
			headingStart,
			headingEnd,
		)
	}

	if !strings.Contains(html, "Golden Service") {
		t.Error("title text must still render beside the mark")
	}
}

// TestView_HeaderOmitsMarkWithoutFavicon keeps the mark optional: a
// consumer that disables the favicon route (Routes.Favicon = "") gets the
// plain text heading back — no empty-src image.
func TestView_HeaderOmitsMarkWithoutFavicon(t *testing.T) {
	t.Parallel()

	vm := goldenViewModel(t)
	vm.FaviconURL = ""

	html := renderViewString(t, vm)

	if strings.Contains(html, `<img src=""`) {
		t.Error("empty favicon route must not render an empty-src brand mark")
	}

	if !strings.Contains(html, `<h1`) || !strings.Contains(html, "Golden Service") {
		t.Error("plain heading must still render without a brand mark")
	}
}

func renderViewString(t *testing.T, vm viewModel) string {
	t.Helper()

	var buf bytes.Buffer

	if err := View(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render view: %v", err)
	}

	return buf.String()
}
