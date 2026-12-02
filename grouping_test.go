package dashboard

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	health "github.com/larsartmann/go-health"
)

// sourceChecks builds a mixed aggregate-style check set: two sources with
// differing health plus one plain un-namespaced key.
func sourceChecks() map[string]health.Check {
	return map[string]health.Check{
		"api/postgres":      {Status: health.StatusPass},
		"api/mail":          {Status: health.StatusWarn, Error: "slow"},
		"worker/redis":      {Status: health.StatusPass},
		"worker/queue":      {Status: health.StatusFail, Error: "down"},
		"standalone-health": {Status: health.StatusPass},
	}
}

func TestGroupChecksBySource_PartitionsAndRollsUp(t *testing.T) {
	t.Parallel()

	groups := groupChecksBySource(sourceChecks())

	if len(groups) != 3 {
		t.Fatalf("groups: want 3 (api, worker, Services), got %d: %+v", len(groups), groups)
	}

	want := []struct {
		title  string
		status health.Status
		rows   int
	}{
		{title: "Services", status: health.StatusPass, rows: 1},
		{title: "api", status: health.StatusWarn, rows: 2},
		{title: "worker", status: health.StatusFail, rows: 2},
	}

	for i, expected := range want {
		if groups[i].Title != expected.title {
			t.Errorf("group %d title: want %q, got %q", i, expected.title, groups[i].Title)
		}

		if groups[i].Status != expected.status {
			t.Errorf(
				"group %q status: want %s, got %s",
				expected.title,
				expected.status,
				groups[i].Status,
			)
		}

		if len(groups[i].Rows) != expected.rows {
			t.Errorf(
				"group %q rows: want %d, got %d",
				expected.title,
				expected.rows,
				len(groups[i].Rows),
			)
		}
	}
}

func TestGroupChecksBySource_SortsRowsByName(t *testing.T) {
	t.Parallel()

	groups := groupChecksBySource(sourceChecks())

	for _, group := range groups {
		for i := 1; i < len(group.Rows); i++ {
			if group.Rows[i-1].Name > group.Rows[i].Name {
				t.Errorf("group %q rows not sorted: %q before %q",
					group.Title, group.Rows[i-1].Name, group.Rows[i].Name)
			}
		}
	}
}

func TestGroupChecksBy_DispatchesAndFallsBack(t *testing.T) {
	t.Parallel()

	checks := sourceChecks()

	if got := len(groupChecksBy(GroupBySource, checks)); got != 3 {
		t.Errorf("GroupBySource: want 3 groups, got %d", got)
	}

	if got := len(groupChecksBy(GroupBySeverity, checks)); got != 3 {
		t.Errorf("GroupBySeverity: want 3 severity groups, got %d", got)
	}

	if got := len(groupChecksBy(GroupMode("nonsense"), checks)); got != 3 {
		t.Errorf("unknown mode must fall back to severity grouping, got %d groups", got)
	}
}

func TestBuildViewModel_GroupBySourceSetsGrouping(t *testing.T) {
	t.Parallel()

	vm := buildViewModel(health.Response{Checks: sourceChecks()}, "T", "/sse", GroupBySource)

	if vm.Grouping != GroupBySource {
		t.Errorf("Grouping: want source, got %q", vm.Grouping)
	}

	if len(vm.Groups) != 3 {
		t.Errorf("groups: want 3, got %d", len(vm.Groups))
	}
}

// TestApplyCollapsePolicy_SourceModeCollapsesPerCard pins the per-card
// policy: in source mode only pass-status cards with at least threshold rows
// collapse, problem cards never do, and the page-level severity fields stay
// unset because no single healthy group exists.
func TestApplyCollapsePolicy_SourceModeCollapsesPerCard(t *testing.T) {
	t.Parallel()

	vm := buildViewModel(health.Response{Checks: sourceChecks()}, "T", "/sse", GroupBySource)
	applyCollapsePolicy(&vm, 2) // api's 2 rows would collapse in severity mode

	if vm.HealthyCount != 0 || vm.HealthyCollapsed {
		t.Errorf(
			"page-level healthy fields must stay unset in source mode, got count=%d collapsed=%v",
			vm.HealthyCount,
			vm.HealthyCollapsed,
		)
	}

	want := map[string]bool{"Services": false, "api": false, "worker": false}

	for _, group := range vm.Groups {
		if group.Collapsed {
			t.Errorf(
				"card %q (status %q, %d rows) must not collapse",
				group.Title,
				group.Status,
				len(group.Rows),
			)
		}

		delete(want, group.Title)
	}

	if len(want) != 0 {
		t.Errorf("cards missing from the view model: %v", want)
	}

	large := map[string]health.Check{
		"cv/api":    {Status: health.StatusPass},
		"cv/db":     {Status: health.StatusPass},
		"cv/cache":  {Status: health.StatusPass},
		"tq/dlq":    {Status: health.StatusWarn, Error: "538 dead letters"},
		"tq/api":    {Status: health.StatusWarn, Error: "slow"},
		"tq/worker": {Status: health.StatusWarn, Error: "stale"},
	}

	vm = buildViewModel(health.Response{Checks: large}, "T", "/sse", GroupBySource)
	applyCollapsePolicy(&vm, 3)

	for _, group := range vm.Groups {
		wantCollapsed := group.Status == health.StatusPass && len(group.Rows) >= 3

		if group.Collapsed != wantCollapsed {
			t.Errorf(
				"card %q (status %q, %d rows) collapsed=%v, want %v",
				group.Title,
				group.Status,
				len(group.Rows),
				group.Collapsed,
				wantCollapsed,
			)
		}
	}

	// A zero threshold is the documented opt-out in both modes.
	vm = buildViewModel(health.Response{Checks: large}, "T", "/sse", GroupBySource)
	applyCollapsePolicy(&vm, 0)

	for _, group := range vm.Groups {
		if group.Collapsed {
			t.Errorf("card %q collapsed with threshold 0", group.Title)
		}
	}
}

// TestStorageKey_SourceModeKeysPerCard pins the one-key-per-card rule that
// made source-mode persistence safe: each pass-status card persists under
// its own key, distinct keys stay distinct, and public mode keys stay
// generic because they derive from the masked title.
func TestStorageKey_SourceModeKeysPerCard(t *testing.T) {
	t.Parallel()

	vm := buildViewModel(health.Response{Checks: sourceChecks()}, "T", "/sse", GroupBySource)
	vm.PersistCollapse = true

	services := checkGroup{Title: groupTitleServices}
	cvCard := checkGroup{Title: "cvCard"}

	if key := storageKey(vm, services); key != "health-source-Services-collapsed" {
		t.Errorf("Services card key = %q (want health-source-Services-collapsed)", key)
	}

	if key := storageKey(vm, cvCard); key != "health-source-cv-collapsed" {
		t.Errorf("cvCard card key = %q", key)
	}

	vm.PersistCollapse = false

	if key := storageKey(vm, cvCard); key != "" {
		t.Errorf("persistence disabled must yield no key, got %q", key)
	}

	public := vm
	public.PersistCollapse = true
	anonymizeViewModel(&public)

	for _, group := range public.Groups {
		if key := storageKey(
			public,
			group,
		); strings.Contains(key, "worker") ||
			strings.Contains(key, "api") {
			t.Errorf("public-mode key %q leaks a source name", key)
		}
	}

	severity := buildViewModel(
		health.Response{Checks: sourceChecks()},
		"T",
		"/sse",
		GroupBySeverity,
	)
	severity.PersistCollapse = true

	if key := storageKey(severity, severity.Groups[0]); key != collapseStorageKeyName {
		t.Errorf("storageKey in severity mode: want %q, got %q", collapseStorageKeyName, key)
	}
}

// TestStorageSlug_IsInjective pins the key-fragment encoder: distinct titles
// never share a key, whatever characters they contain.
func TestStorageSlug_IsInjective(t *testing.T) {
	t.Parallel()

	titles := []string{
		"Indexer-Web",
		"indexer web",
		"indexer/web",
		"indexer-web",
		"indexer_web",
		"cv.agent",
		"tq",
		"tq ",
		"über",
		"",
	}
	seen := make(map[string]string, len(titles))

	for _, title := range titles {
		slug := storageSlug(title)

		if other, clash := seen[slug]; clash {
			t.Errorf("titles %q and %q share slug %q", other, title, slug)
		}

		seen[slug] = title

		for _, c := range []byte(slug) {
			isPlain := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
			if !isPlain && c != '-' && c != '%' {
				t.Errorf("slug %q of %q carries character %q", slug, title, c)
			}
		}
	}

	if got := storageSlug("Indexer-Web"); got != "Indexer-Web" {
		t.Errorf("plain titles pass through verbatim, got %q", got)
	}
}

func TestAnonymizeViewModel_MasksSourceTitles(t *testing.T) {
	t.Parallel()

	vm := buildViewModel(health.Response{Checks: sourceChecks()}, "T", "/sse", GroupBySource)
	anonymizeViewModel(&vm)

	for i, group := range vm.Groups {
		if group.Title == "api" || group.Title == "worker" || group.Title == groupTitleServices {
			t.Errorf("group %d title %q leaks the source topology in public mode", i, group.Title)
		}
	}
}

func TestAnonymizeViewModel_KeepsMetadataTexts(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 16, 12, 17, 0, 0, time.UTC)
	resp := health.Response{
		Status: health.StatusWarn,
		Checks: map[string]health.Check{
			"api/mail": {
				Status:      health.StatusWarn,
				Error:       "secret host unreachable",
				StatusSince: now.Add(-17 * time.Minute),
			},
		},
	}

	vm := buildViewModelAt(resp, "T", "/sse", GroupBySeverity, now)
	anonymizeViewModel(&vm)

	row := vm.Groups[0].Rows[0]
	if row.Name == "api/mail" || row.Error != "" {
		t.Errorf("identifying fields must be masked, got name %q error %q", row.Name, row.Error)
	}
	if row.SinceText != "since 12:00:00 UTC (17m)" {
		t.Errorf(
			"since metadata is non-identifying and must survive masking, got %q",
			row.SinceText,
		)
	}
}

// TestGroupChecks_NeverEmitEmptyGroups is the zero-count property guard:
// no grouping mode may produce an empty group (the badge pluralization
// helper and the healthy summary are unreachable at 0 by construction).
// Sweeps deterministic edge maps plus pseudo-random subsets.
func TestGroupChecks_NeverEmitEmptyGroups(t *testing.T) {
	t.Parallel()

	allStatuses := []health.Status{
		health.StatusPass,
		health.StatusWarn,
		health.StatusFail,
		"unknown",
	}

	fixtures := make([]map[string]health.Check, 0, 53)
	fixtures = append(fixtures,
		map[string]health.Check{},
		map[string]health.Check{"only": {Status: health.StatusPass}},
		map[string]health.Check{
			"a": {Status: health.StatusFail},
			"b": {Status: health.StatusWarn},
			"c": {Status: health.StatusPass},
		},
	)

	for i := range 50 {
		checks := map[string]health.Check{}

		for j := range i%7 + 1 {
			checks[string(rune('a'+j%26))+string(rune('a'+i%26))] = health.Check{
				Status: allStatuses[(i+j)%len(allStatuses)],
			}
		}

		fixtures = append(fixtures, checks)
	}

	for fixtureIndex, checks := range fixtures {
		for _, mode := range []GroupMode{GroupBySeverity, GroupBySource} {
			for _, group := range groupChecksBy(mode, checks) {
				if len(group.Rows) == 0 {
					t.Errorf(
						"fixture %d mode %s: group %q has zero rows — empty groups must never render",
						fixtureIndex,
						mode,
						group.Title,
					)
				}
			}
		}
	}
}

// TestCollapse_SourceModeCollapsesEachLargePassCard pins the source-grouped
// page at the render boundary: every pass-status card with at least
// threshold rows renders as a closed <details> (a 120-check hub otherwise
// renders every green table expanded), a problem card stays a plain card,
// and each collapsible card carries its own persistence key.
func TestCollapse_SourceModeCollapsesEachLargePassCard(t *testing.T) {
	t.Parallel()

	checks := map[string]health.Check{}
	for i := range 9 {
		name := fmt.Sprintf("svc-%02d", i+1)
		checks["cv/"+name] = health.Check{Status: health.StatusPass}
		checks["tq/"+name] = health.Check{Status: health.StatusPass}
	}
	checks["bad/api"] = health.Check{Status: health.StatusWarn, Error: "dead letters"}
	checks["tiny/api"] = health.Check{Status: health.StatusPass}

	probe := &plainProber{resp: health.Response{Status: health.StatusWarn, Checks: checks}}
	dash := New(probe,
		WithGrouping(GroupBySource),
		WithPersistCollapse(),
	)

	rec := httptest.NewRecorder()
	dash.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("render failed: %d", rec.Code)
	}

	body := rec.Body.String()

	for _, key := range []string{"health-source-cv-collapsed", "health-source-tq-collapsed"} {
		if tag := collapsibleOpenTag(body, key); tag == "" {
			t.Fatalf("card %s is not a persistence-keyed collapsible section, body:\n%s", key, body)
		} else if strings.Contains(tag, " open") {
			t.Errorf("card %s renders open; want closed (9 rows ≥ threshold 8): %s", key, tag)
		}
	}

	// A small pass card is collapsible too (the operator may fold it by
	// hand and keep it folded), but the default leaves it open.
	if tag := collapsibleOpenTag(
		body,
		"health-source-tiny-collapsed",
	); !strings.Contains(
		tag,
		" open",
	) {
		t.Errorf("a pass card below the threshold must default to open: %s", tag)
	}

	if strings.Count(body, "data-collapsible=") != 3 {
		t.Errorf(
			"collapsible cards = %d, want exactly 3 (cv, tq, tiny)",
			strings.Count(body, "data-collapsible="),
		)
	}

	if !strings.Contains(body, `id="group-problems"`) ||
		strings.Contains(body, "health-source-tq-dlq") {
		t.Error("the problem card must stay a plain problem card")
	}
}

// collapsibleOpenTag returns the <details> opening tag carrying the given
// persistence key, or "" when no such section is rendered.
func collapsibleOpenTag(body, key string) string {
	keyOffset := strings.Index(body, `data-collapsible="`+key+`"`)
	if keyOffset < 0 {
		return ""
	}

	start := strings.LastIndex(body[:keyOffset], "<details")
	end := keyOffset + strings.Index(body[keyOffset:], ">")

	if start < 0 || end < keyOffset {
		return ""
	}

	return body[start : end+1]
}
