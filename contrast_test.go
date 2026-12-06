package dashboard_test

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	dashboard "github.com/larsartmann/go-health-dashboard"
)

// The WCAG verdicts for the status palette live in exactly ONE place: this
// file computes them from the Tailwind palette constants. Everything else
// points here. The four hand-maintained copies this replaces (test
// comments, status.go, ADR-0006, the dark-contrast research note) had
// already drifted — the research note claimed gray-500 on white ≈ 7.5:1
// while the render test said 4.83:1 (4.84 is correct; 2026-11-04).

// tailwindColor is an sRGB color: the 8-bit R/G/B channels the browser
// renders for a utility class.
type tailwindColor struct {
	r, g, b uint8
}

// tailwindPalette returns the palette entry the EMBEDDED stylesheet
// (staticcss.go) defines for a Tailwind color name, converted from the
// theme's OKLCH form to the sRGB bytes a browser renders. Derived from the
// served bytes, never hand-copied: until 2026-12-05 this was a v3 hex map
// that went stale the moment the page moved from the Play CDN to the
// embedded Tailwind v4 build.
func tailwindPalette(t *testing.T, name string) tailwindColor {
	t.Helper()

	rec := httptest.NewRecorder()
	(&dashboard.Dashboard{}).StylesheetHandler()(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	pattern := regexp.MustCompile(`--color-` + regexp.QuoteMeta(name) + `:([^;}]+)`)
	match := pattern.FindSubmatch(rec.Body.Bytes())
	if match == nil {
		t.Fatalf("embedded stylesheet defines no --color-%s theme variable", name)
	}

	value := strings.TrimSpace(string(match[1]))
	if hex, ok := strings.CutPrefix(value, "#"); ok {
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if len(hex) != 6 {
			t.Fatalf("--color-%s: unparseable hex %q", name, value)
		}
		full, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			t.Fatalf("--color-%s: unparseable hex %q", name, value)
		}

		return tailwindColor{uint8(full >> 16), uint8(full >> 8), uint8(full)}
	}

	var lightness, chroma, hue float64
	if _, err := fmt.Sscanf(value, "oklch(%f%% %f %f)", &lightness, &chroma, &hue); err != nil {
		t.Fatalf("--color-%s: unsupported color form %q", name, value)
	}

	return oklchToSRGB(lightness/100, chroma, hue*math.Pi/180)
}

// oklchToSRGB converts an OKLCH color to 8-bit sRGB (Björn Ottosson's
// reference matrices; channels clamped to the display gamut).
func oklchToSRGB(lightness, chroma, hue float64) tailwindColor {
	a, b := chroma*math.Cos(hue), chroma*math.Sin(hue)
	lRoot := lightness + 0.3963377774*a + 0.2158037573*b
	mRoot := lightness - 0.1055613458*a - 0.0638541728*b
	sRoot := lightness - 0.0894841775*a - 1.2914855480*b
	lCone, mCone, sCone := lRoot*lRoot*lRoot, mRoot*mRoot*mRoot, sRoot*sRoot*sRoot

	channel := func(linear float64) uint8 {
		encoded := math.Max(0, math.Min(linear, 1))
		if encoded > 0.0031308 {
			encoded = 1.055*math.Pow(encoded, 1/2.4) - 0.055
		} else {
			encoded *= 12.92
		}

		return uint8(math.Round(encoded * 255))
	}

	return tailwindColor{
		channel(4.0767416621*lCone - 3.3077115913*mCone + 0.2309699292*sCone),
		channel(-1.2684380046*lCone + 2.6097574011*mCone - 0.3413193965*sCone),
		channel(-0.0041960863*lCone - 0.7034186147*mCone + 1.7076147010*sCone),
	}
}

// TestWCAG_PaletteDerivedFromEmbeddedStylesheet pins the derivation
// against values confirmed with an independent OKLCH conversion: v4's
// documented gray-900 (#101828) plus two saturated entries whose chroma
// exercises the hue term.
func TestWCAG_PaletteDerivedFromEmbeddedStylesheet(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]tailwindColor{
		"white":     {0xff, 0xff, 0xff},
		"gray-900":  {0x10, 0x18, 0x28},
		"green-700": {0x00, 0x82, 0x36},
		"red-600":   {0xe7, 0x00, 0x0b},
	} {
		got := tailwindPalette(t, name)
		if got != want {
			t.Errorf("--color-%s derived as #%02x%02x%02x, want #%02x%02x%02x", name,
				got.r, got.g, got.b, want.r, want.g, want.b)
		}
	}
}

// relativeLuminance is WCAG 2.x relative luminance (WCAG 2.1 §1.4.3
// definition): gamma-expand each sRGB channel with the spec's piecewise
// curve (threshold 0.03928) and take the weighted sum.
func (c tailwindColor) relativeLuminance() float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}

		return math.Pow((s+0.055)/1.055, 2.4)
	}

	return 0.2126*channel(c.r) + 0.7152*channel(c.g) + 0.0722*channel(c.b)
}

// contrastRatio is the WCAG 2.x contrast ratio of two colors:
// (L_lighter + 0.05) / (L_darker + 0.05), range [1, 21].
func contrastRatio(a, b tailwindColor) float64 {
	la, lb := a.relativeLuminance(), b.relativeLuminance()
	lighter, darker := math.Max(la, lb), math.Min(la, lb)

	return (lighter + 0.05) / (darker + 0.05)
}

// TestWCAG_StatusPaletteContrast derives the AA verdicts for every status
// palette pair the page ships, from the constants above. It pins BOTH
// directions of the decision, so a Tailwind palette change that moves any
// ratio across the 4.5:1 floor fails the build instead of silently
// invalidating a hand-copied number:
//
//   - the chosen text tones must clear AA (>= 4.5:1) on their surface —
//     white in light mode, gray-800 (the card surface) in dark mode;
//   - the banned -600 tones must stay BELOW the floor, so the render
//     ban in TestRender_ContrastSafeStatusColors remains justified by
//     computation, not habit.
func TestWCAG_StatusPaletteContrast(t *testing.T) {
	t.Parallel()

	const aaNormalText = 4.5

	surfaceLight := tailwindPalette(t, "white")
	surfaceDark := tailwindPalette(t, "gray-800")

	// The pairs the page renders, in the same terms the render test
	// asserts them (class -> palette entry). The light half sits on
	// white; every dark:* variant sits on the gray-800 card surface.
	safePairs := []struct {
		class string
		fg    string
		dark  bool
	}{
		{"text-green-700 dark:text-green-400", "green-700", false},
		{"text-green-700 dark:text-green-400", "green-400", true},
		{"text-amber-700 dark:text-amber-400", "amber-700", false},
		{"text-amber-700 dark:text-amber-400", "amber-400", true},
		{"text-red-600 dark:text-red-400", "red-600", false},
		{"text-red-600 dark:text-red-400", "red-400", true},
		{"text-gray-500 dark:text-gray-400 (metadata line, raw keys)", "gray-500", false},
		{"text-gray-500 dark:text-gray-400 (metadata line, raw keys)", "gray-400", true},
	}

	for _, pair := range safePairs {
		surface := surfaceLight
		if pair.dark {
			surface = surfaceDark
		}

		ratio := contrastRatio(tailwindPalette(t, pair.fg), surface)
		if ratio < aaNormalText {
			t.Errorf(
				"%s (%s on dark surface) computes to %.2f:1 — BELOW the AA floor %v: the class pair is no longer contrast-safe",
				pair.class,
				pair.fg,
				ratio,
				aaNormalText,
			)
		}

		t.Logf("safe  %-24s on %s: %.2f:1", pair.class, pair.fg, ratio)
	}

	// The banned tones: prove the AA floor is what bans them.
	bannedPairs := []struct {
		class string
		fg    string
	}{
		{"text-green-600", "green-600"},
		{"text-amber-600", "amber-600"},
		{"text-gray-400 (raw-key pre-fix form)", "gray-400"},
	}

	for _, pair := range bannedPairs {
		ratio := contrastRatio(tailwindPalette(t, pair.fg), surfaceLight)
		if ratio >= aaNormalText {
			t.Errorf(
				"banned tone %s computes to %.2f:1 on white — at or above the AA floor %v: relax the TestRender_ContrastSafeStatusColors ban deliberately if this movement is intended",
				pair.class,
				ratio,
				aaNormalText,
			)
		}

		t.Logf("banned %-24s on white: %.2f:1", pair.class, ratio)
	}

	// The research-note surfaces, computed for the record: the dim
	// metadata line (gray-400) sits on BOTH dark surfaces, and the
	// decorative chevron's gray-500 needs only the 3:1 non-text floor
	// (WCAG 1.4.11).
	recordOnly := []struct {
		pair   string
		fg, bg string
		floor  float64
	}{
		{"gray-400 on gray-900 (metadata on table)", "gray-400", "gray-900", aaNormalText},
		{"gray-500 on gray-900 (decorative chevron, 1.4.11)", "gray-500", "gray-900", 3.0},
	}

	for _, pair := range recordOnly {
		ratio := contrastRatio(tailwindPalette(t, pair.fg), tailwindPalette(t, pair.bg))
		if ratio < pair.floor {
			t.Errorf("%s computes to %.2f:1 — below its %.1f:1 floor", pair.pair, ratio, pair.floor)
		}

		t.Logf("record %-42s: %.2f:1", pair.pair, ratio)
	}

	if t.Failed() {
		return
	}

	t.Log(
		"all status-palette verdicts recomputed from the embedded stylesheet's theme; ADR-0006's Context figures are the 2026-09-10 audit snapshot",
	)
}
