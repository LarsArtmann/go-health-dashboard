package dashboard

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	health "github.com/larsartmann/go-health"
)

// TestEmbeddedCSS_CoversEveryRenderedClassToken_ExceptRuntimeStateMarkers
// proves the embedded stylesheet is complete for everything the page and
// its SSE patches can render: every class token in every class attribute,
// every data-class toggle, and every class the inline scripts switch is
// looked up in the compiled CSS. The only exemptions are marker classes
// that style nothing themselves (dark, group, group/<name> named groups):
// they exist to be referenced by variants, not to produce a rule.
func TestEmbeddedCSS_CoversEveryRenderedClassToken_ExceptRuntimeStateMarkers(t *testing.T) {
	t.Parallel()

	nonUtility := map[string]bool{
		"dark":         true,
		"group":        true,
		"peer":         true,
		"group/badge":  true,
		"peer/badge":   true,
		"group/panel":  true,
		"peer/panel":   true,
		"peer/card":    true,
		"group/header": true,
	}

	css := string(dashboardCSS)
	missing := map[string][]string{}

	for _, doc := range embeddedCSSCorpus(t) {
		for token := range renderedClassTokens(doc.html) {
			if nonUtility[token] || cssHasUtility(css, token) {
				continue
			}

			missing[token] = append(missing[token], doc.name)
		}
	}

	if len(missing) == 0 {
		return
	}

	tokens := make([]string, 0, len(missing))
	for token := range missing {
		tokens = append(tokens, token)
	}

	slices.Sort(tokens)

	for _, token := range tokens {
		renders := slices.Compact(missing[token])
		t.Errorf(
			"class %q is rendered by %s but has no rule in the embedded stylesheet (rebuild with scripts/build-css.sh)",
			token,
			strings.Join(renders, ", "),
		)
	}
}

type cssModel struct {
	name string
	vm   viewModel
}

type cssCorpusDoc struct {
	name string
	html string
}

// embeddedCSSCorpus renders the page and its patch body for every view-model
// shape the renderer distinguishes: severity and source grouping, public
// mode, the evidence states, trend + timeline cards, each latency tone, the
// collapsed healthy group, hidden stat cards, collapse persistence, and the
// shutting-down banner. All models carry no CSSPath, so the page links the
// embedded stylesheet exactly as the zero-config dashboard does.
func embeddedCSSCorpus(t *testing.T) []cssCorpusDoc {
	t.Helper()

	models := make([]cssModel, 0, 17)
	models = append(
		models,
		cssModel{"severity", goldenViewModel(t)},
		cssModel{"source", goldenViewModelForMode(t, GroupBySource)},
		cssModel{"zeroproven", withEvidence(goldenViewModel(t), evidenceSummary{
			Since: goldenEvidenceStart,
			Total: len(goldenChecks()),
		})},
		cssModel{"publicmode", withEvidence(publicMode(goldenViewModel(t)), evidenceSummary{
			Since:  goldenEvidenceStart,
			Total:  len(goldenChecks()),
			Proven: 1,
			lastNonPassBy: map[string]time.Time{
				"api/mail": goldenSince,
			},
		})},
		cssModel{
			"sourceproven",
			withEvidence(goldenViewModelForMode(t, GroupBySource), evidenceSummary{
				Since:  goldenEvidenceStart,
				Total:  len(goldenChecks()),
				Proven: 1,
				lastNonPassBy: map[string]time.Time{
					"api/postgres": goldenSince.Add(-time.Hour),
				},
			}),
		},
		cssModel{"proven", withEvidence(goldenViewModel(t), evidenceSummary{
			Since:  goldenEvidenceStart,
			Total:  len(goldenChecks()),
			Proven: 3,
			lastNonPassBy: map[string]time.Time{
				"api/postgres": goldenSince,
				"database":     goldenSince,
				"api/mail":     goldenSince,
			},
		})},
	)

	trend := goldenViewModel(t)
	trend.History = []float64{
		statusValue(health.StatusPass),
		statusValue(health.StatusWarn),
		statusValue(health.StatusFail),
	}
	trend.Timeline = []TimelineEntry{
		{At: "11:58:41", Status: string(health.StatusWarn), Degraded: true},
		{At: "12:01:07", Status: string(health.StatusPass), Degraded: false},
	}
	models = append(models, cssModel{"trendtimeline", trend})

	trendOnly := goldenViewModel(t)
	trendOnly.History = []float64{statusValue(health.StatusPass)}
	models = append(models, cssModel{"trendonly", trendOnly})

	for _, tone := range []cssModel{
		{"latencyneutral", goldenViewModel(t)},
		{"latencywarn", goldenViewModel(t)},
		{"latencycritical", goldenViewModel(t)},
	} {
		tone.vm.LatencyMs = 42
		switch tone.name {
		case "latencywarn":
			tone.vm.LatencyMs = 1500
			applyLatencyTone(&tone.vm, 2*time.Second)
		case "latencycritical":
			tone.vm.LatencyMs = 2500
			applyLatencyTone(&tone.vm, 2*time.Second)
		}

		models = append(models, struct {
			name string
			vm   viewModel
		}{tone.name, tone.vm})
	}

	healthy := buildViewModelAt(
		allPassResponse(12),
		"Healthy Service",
		"/health/sse",
		GroupBySeverity,
		goldenNow,
	)
	applyCollapsePolicy(&healthy, defaultHealthyGroupCollapseThreshold)
	models = append(models, cssModel{"healthy-collapsed", healthy})

	healthySource := buildViewModelAt(
		allPassResponse(3),
		"Healthy Service",
		"/health/sse",
		GroupBySource,
		goldenNow,
	)
	models = append(models, cssModel{"healthy-source", healthySource})

	sparse := buildViewModelAt(
		allPassResponse(0),
		"Empty Service",
		"/health/sse",
		GroupBySeverity,
		goldenNow,
	)
	sparse.Description = "An empty registry"
	models = append(models, cssModel{"no-checks-with-description", sparse})

	persist := goldenViewModel(t)
	persist.PersistCollapse = true
	persist.HealthyCollapsed = true
	models = append(models, cssModel{"persist-collapse", persist})

	bare := goldenViewModel(t)
	bare.ShowStatCards = false
	bare.HasDatastarRuntime = false
	models = append(models, cssModel{"no-stat-cards-no-runtime", bare})

	shutdown := buildViewModelAt(
		shutdownResponse(),
		"Draining Service",
		"/health/sse",
		GroupBySeverity,
		goldenNow,
	)
	models = append(models, cssModel{"shutting-down", shutdown})

	docs := make([]cssCorpusDoc, 0, 2*len(models))

	for _, model := range models {
		model.vm.CSSPath = ""
		model.vm.EmbeddedCSSURL = "/health/app.css"
		model.vm.InitialRender = true
		docs = append(docs, cssCorpusDoc{"page/" + model.name, renderToString(t, View(model.vm))})

		model.vm.InitialRender = false
		docs = append(
			docs,
			cssCorpusDoc{"patch/" + model.name, renderToString(t, dashboardContent(model.vm))},
		)
	}

	return docs
}

func withEvidence(vm viewModel, summary evidenceSummary) viewModel {
	vm.Evidence = summary

	return vm
}

func publicMode(vm viewModel) viewModel {
	anonymizeViewModel(&vm)

	return vm
}

func allPassResponse(n int) health.Response {
	checks := make(map[string]health.Check, n)

	for i := range n {
		checks["service-"+string(rune('a'+i%26))+"-"+string(rune('a'+i/26))] = health.Check{
			Status:        health.StatusPass,
			DurationNanos: int64(time.Millisecond),
			StatusSince:   goldenSince,
		}
	}

	return health.Response{
		Status:  health.StatusPass,
		Version: "1.2.3",
		Uptime:  "1h0m0s",
		Checks:  checks,
	}
}

func shutdownResponse() health.Response {
	resp := goldenRenderResponse()
	resp.ShuttingDown = true

	return resp
}

var (
	classAttrRE   = regexp.MustCompile(`\sclass="([^"]*)"`)
	dataClassRE   = regexp.MustCompile(`\s(data-class(?:[-:][A-Za-z0-9_/]+)?)="([^"]*)"`)
	scriptClassRE = regexp.MustCompile(
		`classList\.(?:toggle|add|remove|replace|contains)\(\s*["']([^"']+)["']`,
	)
	objectKeyRE = regexp.MustCompile(`['"]([A-Za-z][^'"]*)['"]\s*:`)
)

// renderedClassTokens collects every class token the browser may apply to
// the rendered markup: static class attributes, the utility a data-class*
// attribute toggles (the attribute-name suffix, or the keys of a data-class
// object expression), and the classes the inline scripts pass to
// classList.
func renderedClassTokens(doc string) map[string]struct{} {
	tokens := map[string]struct{}{}

	add := func(value string) {
		for token := range strings.FieldsSeq(html.UnescapeString(value)) {
			tokens[token] = struct{}{}
		}
	}

	for _, m := range classAttrRE.FindAllStringSubmatch(doc, -1) {
		add(m[1])
	}

	for _, m := range dataClassRE.FindAllStringSubmatch(doc, -1) {
		if name, utility, found := strings.Cut(m[1], ":"); found && name == "data-class" {
			add(utility)

			continue
		}

		value := html.UnescapeString(m[2])
		for _, key := range objectKeyRE.FindAllStringSubmatch(value, -1) {
			add(key[1])
		}
	}

	for _, m := range scriptClassRE.FindAllStringSubmatch(doc, -1) {
		add(m[1])
	}

	return tokens
}

// cssHasUtility reports whether the stylesheet carries a rule for token:
// the full escaped selector for a plain utility or an arbitrary-variant
// token, or at least the utility part in variant form for a variant token
// (md:flex needs a `\:flex` selector somewhere).
func cssHasUtility(css, token string) bool {
	if cssHasClassSelector(css, cssEscape(token), '.') {
		return true
	}

	if _, utility, found := strings.CutLast(token, ":"); found {
		return cssHasClassSelector(css, cssEscape(utility), ':')
	}

	return false
}

// cssHasClassSelector reports whether the escaped class name appears in the
// CSS directly after prefix and followed by a rule or combinator, so
// `.hidden` never matches a longer class such as `.hidden-x`, and a class
// named only inside a functional selector (`:not(.hidden)`) does not count
// as a rule of its own.
func cssHasClassSelector(css, escaped string, prefix byte) bool {
	for start := 0; start < len(css); {
		found := strings.Index(css[start:], escaped)
		if found < 0 {
			return false
		}

		found += start
		end := found + len(escaped)

		if found > 0 && css[found-1] == prefix &&
			(end == len(css) || strings.ContainsAny(css[end:end+1], "{}:, >~[*")) {
			return true
		}

		start = found + 1
	}

	return false
}

// cssEscape escapes a class token the way Tailwind writes it in a selector:
// every character outside [A-Za-z0-9_-] gets a backslash.
func cssEscape(token string) string {
	var b strings.Builder

	for _, r := range token {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('\\')
			b.WriteRune(r)
		}
	}

	return b.String()
}
