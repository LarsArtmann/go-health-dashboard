package dashboard

import (
	"encoding/json/v2"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/a-h/templ"
	health "github.com/larsartmann/go-health"
	"github.com/larsartmann/templ-components/display"
	"github.com/larsartmann/templ-components/feedback"
)

// mapStatusToBadge converts a go-health Status to the corresponding
// templ-components BadgeType. Off renders neutral: an intentionally
// unconfigured dependency is visibility, not an alarm (go-health v0.5.1 —
// off beats criticality and never alerts).
func mapStatusToBadge(s health.Status) display.BadgeType {
	switch s {
	case health.StatusPass:
		return display.BadgeSuccess
	case health.StatusWarn:
		return display.BadgeWarning
	case health.StatusFail:
		return display.BadgeError
	case health.StatusOff:
		return display.BadgeNeutral
	default:
		return display.BadgeNeutral
	}
}

// groupCountTone colors a group card's row-count chip by the group's
// verdict: warn and fail escalate to the badge palette (the count joins the
// severity signal, e.g. a red "3" on a failing source card), while pass and
// off stay neutral gray so only problems carry color. The pairs mirror
// upstream's BadgeWarning/BadgeError fills, which the page's WCAG decisions
// already accept for badges (TestRender_ContrastSafeStatusColors).
func groupCountTone(s health.Status) string {
	switch s {
	case health.StatusFail:
		return "bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-300"
	case health.StatusWarn:
		return "bg-amber-100 text-amber-800 dark:bg-amber-900/30 dark:text-amber-300"
	case health.StatusPass:
		return countToneNeutral
	case health.StatusOff:
		return countToneNeutral
	default:
		return countToneNeutral
	}
}

// countToneNeutral is the gray pass-tier chip: no verdict, no color.
const countToneNeutral = "bg-gray-100 text-gray-600 dark:bg-gray-700 dark:text-gray-300"

// mapStatusToFeedback converts a go-health Status to the corresponding
// templ-components FeedbackType for the overall status banner. Off is
// unreachable here — the roll-up never reports off (go-health v0.5.1:
// off is visibility, never a verdict) — the case exists for totality.
func mapStatusToFeedback(s health.Status) feedback.FeedbackType {
	switch s {
	case health.StatusPass:
		return feedback.FeedbackSuccess
	case health.StatusWarn:
		return feedback.FeedbackWarning
	case health.StatusFail:
		return feedback.FeedbackError
	case health.StatusOff:
		return feedback.FeedbackInfo
	default:
		return feedback.FeedbackInfo
	}
}

// mapStatusToText returns human-readable display text for each status.
// Off is unreachable at the roll-up (never reports off); the text exists
// so the mapping stays total.
func mapStatusToText(s health.Status) string {
	switch s {
	case health.StatusPass:
		return "All Systems Operational"
	case health.StatusWarn:
		return "Degraded — Non-Critical Issues"
	case health.StatusFail:
		return "Unhealthy — Critical Failures"
	case health.StatusOff:
		return "Off"
	default:
		return fmt.Sprintf("Unknown status: %s", s)
	}
}

// checkRow is a single service row in the dashboard table. Name is the raw
// check key (often a fully-qualified Go type name); Display is the shortened
// form shown in the table (see shortDisplayName). Since and DurationNanos
// carry the go-health v0.2.0 per-check metadata verbatim; SinceText and
// DurationText are their render-ready forms (empty = unknown, the metadata
// part is omitted), derived once per build so HTML and SSE patches agree.
type checkRow struct {
	Name          string
	Display       string
	Status        health.Status
	Error         string
	Since         time.Time
	DurationNanos int64
	SinceText     string
	DurationText  string
}

// GroupMode selects the axis that partitions checks into dashboard cards.
type GroupMode string

const (
	// GroupBySeverity partitions checks into Critical Failures,
	// Non-Critical Issues, and Healthy Services (the default).
	GroupBySeverity GroupMode = "severity"
	// GroupBySource partitions aggregate source/check keys into one card
	// per source, each card carrying its worst-of status; checks without
	// a source/ prefix share one fallback card. Made for aggregate pages
	// where per-service cards beat a severity-sorted wall of rows.
	GroupBySource GroupMode = "source"
)

// groupTitleServices is the GroupBySource fallback card for checks whose
// key has no source/ namespace (single-probe dashboards).
const groupTitleServices = "Services"

// checkGroup groups checks by severity or source for card-based layout.
type checkGroup struct {
	Title  string
	Status health.Status
	Rows   []checkRow
	// Collapsed is the server-derived default open/closed state of a
	// pass-status card rendered as a collapsible section (see
	// applyCollapsePolicy). It is a default only: with WithPersistCollapse
	// the operator's stored choice replaces it client-side.
	Collapsed bool
}

// viewModel is the template-ready representation of a health.Response.
type viewModel struct {
	Title        string
	Status       health.Status
	FeedbackType feedback.FeedbackType
	StatusText   string
	Version      string
	// InstanceID is the serving replica's identity (go-health's branded
	// health.InstanceID from WithInstanceID), rendered as its own stat
	// card when set so replicas behind one load balancer are
	// distinguishable. Cleared in public mode: instance IDs are
	// semi-identifying (they often encode host or zone names).
	InstanceID health.InstanceID
	Uptime     string
	LatencyMs  int64
	// RefreshIntervalText is the probe's refresh cadence in display form
	// ("5s"), empty when the probe reports none. It contextualizes the
	// latency number: the batch must fit inside this budget, which is the
	// judgment applyLatencyTone grades and latencyTooltipText explains.
	RefreshIntervalText string
	// LatencyTone grades the batch latency against the probe's refresh
	// cadence (applyLatencyTone): neutral within half the interval, warn
	// past half, critical past the whole interval. Derived at build time so
	// HTML and SSE patches agree and goldens stay deterministic. The tile
	// keeps its metrics blue — the value text carries the judgment.
	LatencyTone latencyTone
	Groups      []checkGroup
	SSEURL      string
	FaviconURL  string
	CSSPath     string
	// EmbeddedCSSURL is the route serving the embedded precompiled
	// stylesheet (Routes.CSS). Empty when the route is disabled or
	// CSSPath overrides it — the page then links no embedded stylesheet.
	EmbeddedCSSURL string
	DatastarSrc    string
	DatastarNonce  string
	// History holds recent overall-status samples for the trend sparkline
	// (pass=1, warn=0.5, fail=0, oldest first). Nil when the trend is
	// disabled (default) or no samples recorded yet.
	History  []float64
	Timeline []TimelineEntry
	// TimelineTotal is the pre-cap transition count when the ring held more
	// transitions than maxTimelineEntries (zero when nothing was dropped).
	// The timeline note discloses the cap honestly: "Showing the latest 5
	// of 12 status changes." Aged-out entries (WithTimelineMaxAge) are the
	// operator's own window choice and are not counted — the note discloses
	// only the dashboard's own bounding.
	TimelineTotal int
	// LastUpdated is the "Updated <time>" stamp. With trend history enabled
	// it is the observation time of the most recent sample (when the health
	// state was actually seen); without it, the render time.
	LastUpdated string
	// LastUpdatedTime is the machine timestamp behind LastUpdated, used to
	// render the coarse "2m ago" age next to the absolute stamp.
	LastUpdatedTime time.Time
	// PublicMode marks the anonymized presentation (WithPublicMode). The
	// Updated age keys off it: precise client-ticked ages fingerprint a
	// deployment (exact restart times, instance uptime), so public mode
	// keeps the coarse stamp while private deployments get the precise one
	// (decided 2026-10-09, ROADMAP Open Questions Q2).
	PublicMode bool
	// InitialRender marks the page HTML (vs an SSE patch). The age's
	// auto-refresh script may install only here — patches must stay
	// script-free (TestSSE_PatchesContainNoInlineScripts); patch renders
	// emit the bare <time data-tc-relative> element, which the singleton
	// script installed at page load keeps ticking via its 30s re-query.
	InitialRender bool
	// ExportURL, TrendURL, and MetricsURL are the non-empty endpoints
	// surfaced in the header links row: export/history JSON, trend JSON, and
	// Prometheus metrics. Empty means the endpoint is disabled.
	ExportURL   string
	TrendURL    string
	MetricsURL  string
	Description string
	// ShowStatCards renders the version/uptime/latency card grid.
	// Enabled by default; disabled via WithHideStatCards.
	ShowStatCards bool
	// HealthyCount is the number of rows in the healthy group (0 when no
	// healthy group exists). Rendered in the group's summary line.
	HealthyCount int
	// HealthyCollapsed collapses the healthy group behind a native
	// <details> element on initial render. Derived from HealthyCount and
	// the configured collapse threshold by applyCollapsePolicy; both render
	// paths (initial HTML and SSE patches) re-derive it, so a patch always
	// restores the default collapse state.
	HealthyCollapsed bool
	// PersistCollapse enables the localStorage persistence script for the
	// healthy group's open/closed state (WithPersistCollapse).
	PersistCollapse bool
	// Grouping records the configured GroupMode so render helpers can
	// adapt (collapse policy and persistence apply to severity mode only).
	Grouping GroupMode
	// HasDatastarRuntime is false when the page is served without the
	// Datastar SDK (WithNoDatastarRuntime); SDK-dependent UI is omitted.
	HasDatastarRuntime bool
	// ShuttingDown mirrors go-health's Response flag: the probe is draining
	// and the overall banner announces that instead of the health story.
	// The alert's scale summary suppresses itself while set — "All services
	// pass" would contradict "Shutting Down".
	ShuttingDown bool
	// Evidence summarizes the observational record behind the green rows:
	// how many of the current checks have ever deviated from pass under
	// this pusher, and since when. Populated by populateEvidence; zero
	// (Since unset) when the pusher has not started, and the truth strip
	// stays unrendered — no observations, no evidence claims.
	Evidence evidenceSummary
}

// updatedStampFormat is the wall-clock format of the viewModel LastUpdated
// stamp. UTC is used so the stamp is stable across server timezones.
const updatedStampFormat = "15:04:05 MST"

// buildViewModel transforms a health.Response into a template-ready viewModel.
// Checks are sorted alphabetically by name and grouped by the configured
// mode: severity (failing first, then warnings, then healthy) or source.
func buildViewModel(resp health.Response, title, sseURL string, mode GroupMode) viewModel {
	return buildViewModelAt(resp, title, sseURL, mode, time.Now().UTC())
}

// buildViewModelAt is buildViewModel with an injected clock: the Updated
// stamp and the per-check since-ages all derive from now, so tests and
// golden files pin it and never time-bomb.
func buildViewModelAt(
	resp health.Response,
	title, sseURL string,
	mode GroupMode,
	now time.Time,
) viewModel {
	return buildViewModelAtWithSourceStatuses(resp, title, sseURL, mode, now, nil)
}

// buildViewModelAtWithSourceStatuses is buildViewModelAt with the probe's
// optional per-source roll-ups ([SourceStatuser]; nil when the probe lacks
// the capability). In source grouping mode the map escalates card statuses
// (applySourceStatuses); every other input combination renders identically
// to buildViewModelAt.
func buildViewModelAtWithSourceStatuses(
	resp health.Response,
	title, sseURL string,
	mode GroupMode,
	now time.Time,
	sourceStatuses map[string]health.Status,
) viewModel {
	groups := groupChecksBy(mode, resp.Checks)

	if mode == GroupBySource {
		applySourceStatuses(groups, sourceStatuses)
	}

	for gi := range groups {
		for ri := range groups[gi].Rows {
			row := &groups[gi].Rows[ri]
			row.SinceText, row.DurationText = rowMetadataTexts(row.Since, now, row.DurationNanos)
		}
	}

	feedbackType := mapStatusToFeedback(resp.Status)
	statusText := mapStatusToText(resp.Status)

	if resp.ShuttingDown {
		feedbackType = feedback.FeedbackWarning
		statusText = "Shutting Down — Draining Traffic"
	}

	return viewModel{
		LastUpdated:     now.Format(updatedStampFormat),
		LastUpdatedTime: now,
		Title:           title,
		Status:          resp.Status,
		FeedbackType:    feedbackType,
		StatusText:      statusText,
		Version:         resp.Version,
		InstanceID:      resp.InstanceID,
		Uptime:          resp.Uptime,
		LatencyMs:       resp.TotalLatencyMs,
		Groups:          groups,
		SSEURL:          sseURL,
		ShowStatCards:   true,
		Grouping:        mode,
		ShuttingDown:    resp.ShuttingDown,
	}
}

// alertSummary renders the one-line scale inside the overall-status alert:
// "1 of 3 services reporting issues." when anything is non-pass, otherwise
// "N of N services reporting pass." so the banner also answers "how many
// services am I looking at". Empty when nothing is registered (the bare
// title reads better than "0 of 0") and while shutting down (the title
// carries that story; a health verdict would contradict it). Off services
// are outside the population entirely — they are not reporting at all
// (go-health v0.5.1: intentionally unconfigured, never a verdict).
func alertSummary(vm viewModel) string {
	if vm.ShuttingDown {
		return ""
	}

	total, problems := 0, 0

	for _, group := range vm.Groups {
		for _, row := range group.Rows {
			if row.Status == health.StatusOff {
				continue
			}

			total++

			if row.Status != health.StatusPass {
				problems++
			}
		}
	}

	if total == 0 {
		return ""
	}

	state := "pass"
	if problems > 0 {
		state = "issues"
	}

	return fmt.Sprintf("%d of %d services reporting %s.", problems, total, state)
}

// latencyTone grades the most recent probe batch against the refresh
// cadence it has to fit into.
type latencyTone int

const (
	// latencyToneNeutral: the batch fits comfortably in its cadence — and
	// the no-judgment default when either side is unknown (zero latency or
	// no refresh interval).
	latencyToneNeutral latencyTone = iota
	// latencyToneWarn: the batch consumed more than half the refresh
	// interval.
	latencyToneWarn
	// latencyToneCritical: the batch exceeded the whole refresh interval —
	// the checks cannot keep up with their own cadence.
	latencyToneCritical
)

// latencyWarnDivisor is the warn line of the latency budget: a batch that
// consumes more than 1/divisor of the refresh interval turns warn (half the
// cadence spent checking is the early-warning line; the whole interval is
// the critical one).
const latencyWarnDivisor = 2

// latencyToneFor grades a probe batch duration against the probe's refresh
// interval: critical at or past the whole interval, warn past half of it,
// neutral otherwise. Non-positive input on either side is neutral — no
// cadence, no judgment.
func latencyToneFor(latency, refresh time.Duration) latencyTone {
	if refresh <= 0 || latency <= 0 {
		return latencyToneNeutral
	}

	switch {
	case latency >= refresh:
		return latencyToneCritical
	case latency*latencyWarnDivisor > refresh:
		return latencyToneWarn
	default:
		return latencyToneNeutral
	}
}

// applyLatencyTone stamps vm.LatencyTone from the probe's refresh cadence.
// Both render paths (initial HTML and SSE patches) call it next to
// applyCollapsePolicy, so a patch always re-derives the same judgment. The
// cadence's display form is stamped alongside (RefreshIntervalText) so the
// latency card can disclose the budget the tone grades against.
func applyLatencyTone(vm *viewModel, refreshInterval time.Duration) {
	vm.LatencyTone = latencyToneFor(time.Duration(vm.LatencyMs)*time.Millisecond, refreshInterval)
	if refreshInterval > 0 {
		vm.RefreshIntervalText = formatCheckDuration(refreshInterval.Nanoseconds())
	}
}

// latencyTooltipText explains the Check Latency card: what the number
// measures, and (when the probe reports a cadence) the refresh budget the
// value is graded against, so an amber 3s carries its own yardstick.
func latencyTooltipText(vm viewModel) string {
	if vm.RefreshIntervalText == "" {
		return "Duration of the most recent probe batch across all services"
	}

	return fmt.Sprintf(
		"Duration of the most recent probe batch across all services; the probe refreshes every %s, and the value turns amber past half that budget",
		vm.RefreshIntervalText,
	)
}

// latencyValueClass maps the latency tone onto the value-text color. The
// pairs are the page's WCAG decisions, computed from the Tailwind palette
// constants in contrast_test.go — the same pairs
// TestRender_ContrastSafeStatusColors locks.
func latencyValueClass(t latencyTone) string {
	switch t {
	case latencyToneNeutral:
		return "text-gray-900 dark:text-white"
	case latencyToneWarn:
		return "text-amber-700 dark:text-amber-400"
	case latencyToneCritical:
		return "text-red-600 dark:text-red-400"
	default:
		return "text-gray-900 dark:text-white"
	}
}

// Trend scale values for the sparkline.
const (
	trendPassValue = 1
	trendWarnValue = 0.5
	trendFailValue = 0
)

// statusValue maps a status to the 0..1 trend scale used by the sparkline:
// pass=1, warn=0.5, fail=0. This is a plot scale, not a re-encoding of
// [health.Status.Rank]: for known statuses it is exactly Rank/2 (the
// severity ladder inverted and rescaled so worse plots lower, warn at the
// midpoint), derived rather than restated so the two cannot drift. Off
// ranks pass-tier upstream (visibility, never a verdict), so it plots
// green — unreachable in production: the sparkline plots the roll-up only
// and the roll-up never reports off. Unknown statuses plot as fail — the
// trend line dips on anything that is not provably healthy, stricter than
// Rank's unknown→pass merge default.
func statusValue(s health.Status) float64 {
	switch s {
	case health.StatusPass, health.StatusOff, health.StatusWarn, health.StatusFail:
		return float64(s.Rank()) / 2
	default:
		return trendFailValue
	}
}

const (
	groupTitleFailing = "Critical Failures"
	groupTitleWarning = "Non-Critical Issues"
	groupTitleHealthy = "Healthy Services"
)

// groupChecks partitions checks into severity-ordered groups: failing,
// warning, and healthy. Each group is sorted alphabetically by name.
// Empty groups are omitted.
func groupChecks(checks map[string]health.Check) []checkGroup {
	var failing, warning, healthy []checkRow

	for name, check := range checks {
		row := checkRow{
			Name:          name,
			Display:       shortDisplayName(name),
			Status:        check.Status,
			Error:         check.Error,
			Since:         check.StatusSince,
			DurationNanos: check.DurationNanos,
		}

		switch check.Status {
		case health.StatusFail:
			failing = append(failing, row)
		case health.StatusWarn:
			warning = append(warning, row)
		case health.StatusPass:
			healthy = append(healthy, row)
		case health.StatusOff:
			// Off is visibility, not a verdict (go-health v0.5.1): an
			// intentionally unconfigured dependency must not inflate the
			// problem groups, and lands healthy pass-tier like upstream's
			// Rank order.
			healthy = append(healthy, row)
		default:
			healthy = append(healthy, row)
		}
	}

	sortByName(failing)
	sortByName(warning)
	sortByName(healthy)

	var groups []checkGroup

	if len(failing) > 0 {
		groups = append(groups, checkGroup{
			Title:  groupTitleFailing,
			Status: health.StatusFail,
			Rows:   failing,
		})
	}

	if len(warning) > 0 {
		groups = append(groups, checkGroup{
			Title:  groupTitleWarning,
			Status: health.StatusWarn,
			Rows:   warning,
		})
	}

	if len(healthy) > 0 {
		groups = append(groups, checkGroup{
			Title:  groupTitleHealthy,
			Status: health.StatusPass,
			Rows:   healthy,
		})
	}

	return groups
}

// groupChecksBy dispatches grouping to the configured mode. Unknown modes
// fall back to severity grouping so a typo can never produce an empty page.
func groupChecksBy(mode GroupMode, checks map[string]health.Check) []checkGroup {
	if mode == GroupBySource {
		return groupChecksBySource(checks)
	}

	return groupChecks(checks)
}

// groupChecksBySource partitions aggregate source/check keys into one group
// per source prefix ("api/postgres" → source "api"); keys without a slash
// share the groupTitleServices fallback. Each group carries its worst-of
// row status (fail > warn > pass), groups sort by title, rows by name.
func groupChecksBySource(checks map[string]health.Check) []checkGroup {
	rowsBySource := map[string][]checkRow{}

	for name, check := range checks {
		source, _, namespaced := strings.Cut(
			name,
			"/",
		)
		if !namespaced || source == "" {
			source = groupTitleServices
		}

		rowsBySource[source] = append(rowsBySource[source], checkRow{
			Name:          name,
			Display:       shortDisplayName(name),
			Status:        check.Status,
			Error:         check.Error,
			Since:         check.StatusSince,
			DurationNanos: check.DurationNanos,
		})
	}

	sources := make([]string, 0, len(rowsBySource))
	for source := range rowsBySource {
		sources = append(sources, source)
	}

	sort.Strings(sources)

	groups := make([]checkGroup, 0, len(sources))
	for _, source := range sources {
		rows := rowsBySource[source]
		sortByName(rows)

		groups = append(groups, checkGroup{
			Title:  source,
			Status: worstGroupStatus(rows),
			Rows:   rows,
		})
	}

	return groups
}

// worstGroupStatus rolls a group's rows up to one status: fail if any row
// fails, warn if any row warns, pass otherwise. The ladder mirrors
// [health.Status.Rank]'s severity order (fail 0 < warn 1 < pass 2), spelled
// as an early-returning switch because fail short-circuits. Unknown
// statuses count as warn — deliberately stricter than Rank's unknown→pass
// default, which is a merge policy for boundary-validated input; a rendered
// group containing something unreadable must not read as healthy.
func worstGroupStatus(rows []checkRow) health.Status {
	status := health.StatusPass

	for _, row := range rows {
		switch row.Status {
		case health.StatusFail:
			return health.StatusFail
		case health.StatusWarn:
			status = health.StatusWarn
		case health.StatusPass:
			// pass keeps the floor
		case health.StatusOff:
			// off keeps the floor: pass-tier upstream — an intentionally
			// unconfigured dependency must not warn the group
		default:
			status = health.StatusWarn
		}
	}

	return status
}

// applySourceStatuses escalates source-group card statuses from the probe's
// per-source roll-ups (the optional [SourceStatuser] capability). Escalation
// only: a source can be unhealthy in a way no row shows (a shutting-down
// source keeps its own all-pass checks), so the accessor's verdict may
// worsen the card; it may never soften a row-derived verdict — the card must
// not read healthier than either signal agrees to. Sources absent from the
// map (the "Services" fallback group, a map snapshot racing a newer
// response) keep their row fold. Grouping modes other than source have no
// per-source cards, so callers pass an empty map there.
func applySourceStatuses(groups []checkGroup, statuses map[string]health.Status) {
	if len(statuses) == 0 {
		return
	}

	for groupIdx := range groups {
		source, ok := statuses[groups[groupIdx].Title]
		if !ok {
			continue
		}

		if source.Rank() < groups[groupIdx].Status.Rank() {
			groups[groupIdx].Status = source
		}
	}
}

// shortDisplayName condenses a fully-qualified Go type name for table
// display. The module path is the noise: a service registered as
//
//	*github.com/host/repo/internal/features/healthdash/handlers.Handlers
//
// reads as "handlers.Handlers", and "github.com/larsartmann/go-health.Probe"
// as "go-health.Probe". Names that are already short ("database.Service"),
// single words, and aggregate source/check keys pass through unchanged.
// The raw name stays available on the row (title attribute and details
// cell), so shortening is presentation-only and lossless.
func shortDisplayName(raw string) string {
	name := strings.TrimPrefix(raw, "*")

	dot := strings.LastIndex(name, ".")
	if dot <= 0 || dot == len(name)-1 {
		return raw
	}

	pkgPath, typeName := name[:dot], name[dot+1:]

	if slash := strings.LastIndex(pkgPath, "/"); slash >= 0 {
		pkgPath = pkgPath[slash+1:]
	}

	return pkgPath + "." + typeName
}

// hasShortDisplay reports whether the row's raw key was shortened for
// display — when false, the details column need not repeat it.
func (row checkRow) hasShortDisplay() bool {
	return row.Display != "" && row.Display != row.Name
}

// hasProblems reports whether any check group is failing or warning — used
// to decide whether the "jump to problems" anchor link renders.
func hasProblems(vm viewModel) bool {
	for _, group := range vm.Groups {
		if group.Status != health.StatusPass {
			return true
		}
	}

	return false
}

// filterEmptyAttrs builds the attribute set for the filter no-match
// EmptyState: the data-filter-empty marker and the data-class:hidden
// expression that reveals it while a query is active and nothing matches.
func filterEmptyAttrs(vm viewModel) templ.Attributes {
	return templ.Attributes{
		"data-filter-empty": "",
		"data-class:hidden": filterEmptyExpr(vm),
	}
}

// rootNonceAttrs stamps the CSP nonce as data-nonce onto the <html> root
// when a nonce is wired (issue #23): the Datastar SDK reads the page nonce
// from the root element to evaluate its expressions without the new
// Function path, which a strict CSP forbids. An empty nonce returns nil,
// so ungated hosts keep a byte-identical page.
func rootNonceAttrs(data viewModel) templ.Attributes {
	if data.DatastarNonce == "" {
		return nil
	}

	return templ.Attributes{"data-nonce": data.DatastarNonce}
}

// statusFilterSignal is the Datastar signal the status chips write and every
// row's hide expression reads. It is deliberately never initialized: an
// undefined value compares false against both chip values, which is exactly
// the "All" default.
const statusFilterSignal = "statusFilter"

// The writable states of the status filter chips. "problems" keeps warn and
// fail rows, "pass" keeps pass rows; off is neither and hides under both
// (an unconfigured dependency is not a problem, nor a green).
const (
	statusFilterAll      = "all"
	statusFilterProblems = "problems"
	statusFilterPass     = "pass"
)

// The chip's two visual states: an inverted (dark on light, light on dark)
// active pill and a quiet idle label. Pairwise classes so the Datastar
// class plugin can swap the whole set on signal changes.
const (
	statusChipActiveClass = "bg-gray-900 text-white dark:bg-gray-100 dark:text-gray-900"
	statusChipIdleClass   = "text-gray-600 hover:text-gray-900 dark:text-gray-400 dark:hover:text-gray-200"
)

// statusFilterChipBaseClass is the chip skeleton shared by both states.
const statusFilterChipBaseClass = "rounded-md px-3 py-1.5 text-xs font-medium transition-colors motion-reduce:transition-none focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-600 dark:focus-visible:outline-blue-500"

// isStatusFilterExpr returns the truthy-when-active expression for a chip
// value. "all" is the default state, so it matches whenever the signal holds
// neither other value (undefined included).
func isStatusFilterExpr(value string) string {
	switch value {
	case statusFilterProblems, statusFilterPass:
		return "$" + statusFilterSignal + " === '" + value + "'"
	default:
		return "$" + statusFilterSignal + " !== '" + statusFilterProblems + "' && $" +
			statusFilterSignal + " !== '" + statusFilterPass + "'"
	}
}

// notStatusFilterExpr is the negation of isStatusFilterExpr.
func notStatusFilterExpr(value string) string {
	switch value {
	case statusFilterProblems, statusFilterPass:
		return "$" + statusFilterSignal + " !== '" + value + "'"
	default:
		return "$" + statusFilterSignal + " === '" + statusFilterProblems + "' || $" +
			statusFilterSignal + " === '" + statusFilterPass + "'"
	}
}

// statusChipClassExpr builds the data-class object for a chip: the active
// classes keyed to the match expression, the idle classes to its negation,
// so the class plugin swaps the pair as the signal changes.
func statusChipClassExpr(value string) string {
	return "{'" + statusChipActiveClass + "': " + isStatusFilterExpr(value) +
		", '" + statusChipIdleClass + "': " + notStatusFilterExpr(value) + "}"
}

// statusChipPressedExpr keeps the chip's aria-pressed in sync. The values
// must be strings: the attr plugin writes boolean true as an empty attribute
// value, which is not a valid aria-pressed.
func statusChipPressedExpr(value string) string {
	return isStatusFilterExpr(value) + " ? 'true' : 'false'"
}

// rowFilterExpr builds the data-class:hidden expression for one row: hidden
// while the text query misses its haystack, or while the status filter
// excludes its status.
func rowFilterExpr(row checkRow) string {
	status := jsStringLiteral(string(row.Status))

	return "($query !== '' && !" + jsStringLiteral(
		filterHaystack(row),
	) + ".includes($query.toLowerCase()))" +
		" || ($" + statusFilterSignal + " === '" + statusFilterProblems + "' && " + status + " !== 'warn' && " + status + " !== 'fail')" +
		" || ($" + statusFilterSignal + " === '" + statusFilterPass + "' && " + status + " !== 'pass')"
}

// filterHaystack returns the lowercase search text a row is matched against
// by the client-side filter: short display name plus raw check key.
func filterHaystack(row checkRow) string {
	return strings.ToLower(row.displayName() + " " + row.Name)
}

// jsStringLiteral encodes s as a double-quoted JavaScript string literal.
// JSON strings are valid ES2019+ literals (the JSON-superset proposal), so
// encoding/json's output is used directly — it handles quotes, control
// characters, and non-ASCII safely. Marshal cannot fail for strings; the
// fallback exists for exhaustiveness.
func jsStringLiteral(s string) string {
	encoded, err := json.Marshal(s)
	if err != nil {
		return strconv.Quote(s)
	}

	return string(encoded)
}

// filterEmptyExpr builds the data-class-hidden expression for the
// "no services match" hint. The hidden class stays applied while NO
// miss-condition holds: a miss is an active text query that matches no row
// haystack, or an active status filter that no row satisfies (the existence
// terms are server-side facts baked as absent clauses). Undefined-safe on
// both signals: before the input's bind initializes $query (undefined), the
// text-miss clause is false, so the hint stays hidden. The expression also
// keeps the hint hidden after a typed query is cleared (the previous
// inverted logic revealed it there and hid it on actual misses).
func filterEmptyExpr(vm viewModel) string {
	all := &strings.Builder{}
	hasProblems, hasPass := false, false

	for _, group := range vm.Groups {
		for _, row := range group.Rows {
			all.WriteString(filterHaystack(row))
			all.WriteString("\n")

			switch row.Status {
			case health.StatusWarn, health.StatusFail:
				hasProblems = true
			case health.StatusPass:
				hasPass = true
			case health.StatusOff:
				// outside both filter populations
			default:
				// unknown statuses are grouped healthy but prove neither population
			}
		}
	}

	textMiss := "$query !== undefined && $query !== '' && !" +
		jsStringLiteral(all.String()) + ".includes($query.toLowerCase())"

	expr := "!(" + textMiss + ")"

	if !hasProblems {
		expr += " && !($" + statusFilterSignal + " === '" + statusFilterProblems + "')"
	}

	if !hasPass {
		expr += " && !($" + statusFilterSignal + " === '" + statusFilterPass + "')"
	}

	return expr
}

// errorSummaryMax bounds the error text shown before the details expansion.
const errorSummaryMax = 80

// truncateError shortens long error text for the collapsed summary,
// rune-safe so multi-byte characters are never split.
func truncateError(s string) string {
	if utf8.RuneCountInString(s) <= errorSummaryMax {
		return s
	}

	runes := []rune(s)

	return string(runes[:errorSummaryMax]) + "…"
}

// formatAge renders a coarse human age for the Updated stamp: "just now",
// "42s ago", "3m ago", or "2h ago". Future timestamps clamp to "just now".
func formatAge(observation, now time.Time) string {
	//nolint:gohumanize // coarse stamp is deliberate (anti-fingerprint, golden-pinned); humanize.Time renders finer ages
	d := now.Sub(observation)

	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
}

// hoursPerDay converts hour-based durations to whole days in formatStateAge.
const hoursPerDay = 24

// durationDisplayStep is the rounding granularity for second-scale check
// durations: precise enough to stay honest, coarse enough to stay readable.
const durationDisplayStep = 10 * time.Millisecond

// formatStateAge renders a coarse age for "since <stamp> (<age>)" on a check
// row: "<1m", "17m", "5h", or "3d". Future timestamps (clock skew) clamp to
// "<1m" — a negative age must never render.
func formatStateAge(since, now time.Time) string {
	d := now.Sub(since)

	switch {
	case d < time.Minute:
		return "<1m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < hoursPerDay*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/hoursPerDay))
	}
}

// formatCheckDuration renders an executor-reported execution duration for
// display: "823µs", "42ms", "1.23s". Zero or negative (unknown — go-health
// omits it via omitzero) renders as empty: absent, never "0s".
func formatCheckDuration(nanos int64) string {
	if nanos <= 0 {
		return ""
	}

	d := time.Duration(nanos)

	switch {
	case d < time.Microsecond:
		return "<1µs"
	case d < time.Millisecond:
		return d.Round(time.Microsecond).String()
	case d < time.Second:
		return d.Round(time.Millisecond).String()
	default:
		return d.Round(durationDisplayStep).String()
	}
}

// rowMetadataTexts derives the render-ready per-check metadata strings from
// the go-health v0.2.0 Check fields: SinceText pins the wall-clock stamp plus
// coarse age ("since 14:02:05 UTC (17m)"), DurationText the execution
// duration ("42ms"). Empty means unknown — the renderer omits the part.
func rowMetadataTexts(since, now time.Time, durationNanos int64) (string, string) {
	sinceText := ""
	if !since.IsZero() {
		sinceText = fmt.Sprintf(
			"since %s (%s)",
			since.UTC().Format(updatedStampFormat),
			formatStateAge(since, now),
		)
	}

	durationText := formatCheckDuration(durationNanos)

	return sinceText, durationText
}

// sortByName sorts check rows alphabetically by service name.
func sortByName(rows []checkRow) {
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].Name < rows[j].Name
	})
}

// unprovenBadgeClass marks a pass badge whose check has never been observed
// deviating: a dashed provisional outline that reads at a glance as "green,
// but not yet backed by evidence". Class-only markup survives SSE patches and
// needs no stylesheet or script (CSP-safe); proven greens keep the solid
// badge. The full story rides the focusable disclosure (see statusBadge).
const unprovenBadgeClass = "outline-1 outline-dashed outline-offset-1 outline-green-700/60 dark:outline-green-400/60"

// badgeForStatus creates a display.BadgeProps for the given row's status.
// The observational evidence disclosure (badgeEvidenceTitle) renders through
// the statusBadge wrapper as a focusable, touch-reachable tooltip; rows
// outside the evidence window (no pusher observations) render a plain badge.
// Unproven greens additionally carry the dashed provisional outline.
func badgeForStatus(row checkRow, evidence evidenceSummary) display.BadgeProps {
	props := display.BadgeProps{
		Text: string(row.Status),
		Type: mapStatusToBadge(row.Status),
	}

	if row.Status == health.StatusPass && !evidence.Since.IsZero() &&
		!evidence.everNonPass(row.Name) {
		props.Class = unprovenBadgeClass
	}

	return props
}

// displayName returns the shortened display name, falling back to the raw
// name when no short form was derived.
func (row checkRow) displayName() string {
	if row.Display != "" {
		return row.Display
	}

	return row.Name
}

// fingerprintChecks creates a deterministic string fingerprint of the checks
// map for change detection. Keys are sorted to ensure the same input always
// produces the same output (Go map iteration order is randomized). Each
// field is length-prefixed so names containing delimiter characters can
// never collide with a different split across name, status, and error.
//
// Stability contract (2026-11-05): the returned string IS the fingerprint —
// per check in sorted-name order, "<len>:<name>;<len>:<status>;<len>:<error>;"
// concatenated. Metadata is deliberately excluded (duration changes every
// tick and would turn PushOnChange into a broadcast storm). The format is
// pinned byte-exactly by TestFingerprintChecks_GoldenVectors; any change to
// it is a BREAKING change to push-mode change detection and webhook dedup
// semantics and must ship with a CHANGELOG note and a minor-version bump —
// never as a silent refactor.
func fingerprintChecks(checks map[string]health.Check) string {
	keys := sortedCheckNames(checks)

	var buf []byte

	for _, name := range keys {
		check := checks[name]
		buf = appendField(buf, name)
		buf = appendField(buf, string(check.Status))
		buf = appendField(buf, check.Error)
	}

	return string(buf)
}

// appendField appends "<length>:<value>;" so field boundaries are explicit
// regardless of the value's content.
func appendField(buf []byte, value string) []byte {
	buf = append(buf, strconv.Itoa(len(value))...)
	buf = append(buf, ':')
	buf = append(buf, value...)

	return append(buf, ';')
}

// TimelineEntry is one recent status flip rendered in the dashboard's
// status-change timeline.
type TimelineEntry struct {
	At       string // HH:MM:SS render timestamp
	Status   string
	Degraded bool
}

// anonymizeViewModel replaces identifying details with generic labels so
// the rendered page can be shared with untrusted audiences. Group titles,
// check names, and error messages are masked; statuses remain visible. In
// GroupBySource mode the titles are the source names themselves, so they
// are masked too — topology is as identifying as names. The instance ID is
// cleared outright: it often encodes a host or zone name.
func anonymizeViewModel(vm *viewModel) {
	vm.PublicMode = true
	vm.InstanceID = health.NewInstanceID("")

	for groupIdx := range vm.Groups {
		group := &vm.Groups[groupIdx]

		if vm.Grouping == GroupBySource {
			group.Title = fmt.Sprintf("group-%d", groupIdx+1)
		}

		for rowIdx := range group.Rows {
			row := &group.Rows[rowIdx]
			row.Name = fmt.Sprintf("check-%d", groupIdx*100+rowIdx+1)
			row.Display = row.Name
			row.Error = ""
		}
	}
}

// applyCollapsePolicy derives the pass-card collapse defaults from the view
// model's groups and the configured threshold: a card collapses when it has
// at least threshold rows. A threshold of zero or less never collapses.
// Both render paths (initial HTML and SSE patches) call this, so a patch
// re-applies the default collapse state by design.
//
// Severity mode has one healthy group, so its state is the page-level
// HealthyCount/HealthyCollapsed pair. Source mode has no single healthy
// group (HealthyCount stays zero so no summary claims one): the policy
// applies per card instead, on that card's own Collapsed field, so a hub
// with many all-pass sources does not render every green table expanded.
func applyCollapsePolicy(vm *viewModel, threshold int) {
	for i := range vm.Groups {
		group := &vm.Groups[i]

		if group.Status != health.StatusPass {
			continue
		}

		group.Collapsed = threshold > 0 && len(group.Rows) >= threshold

		if vm.Grouping != GroupBySource {
			vm.HealthyCount = len(group.Rows)
			vm.HealthyCollapsed = group.Collapsed

			return
		}
	}
}

// healthyGroupSummary builds the healthy group's summary line, e.g.
// "Healthy Services \u00b7 57 \u00b7 all pass". The "all pass" suffix is appended only
// when every row in the group is a pass: unknown statuses are grouped as
// healthy too and must not be claimed as passing.
func healthyGroupSummary(group checkGroup) string {
	summary := fmt.Sprintf("%s \u00b7 %d", group.Title, len(group.Rows))

	for _, row := range group.Rows {
		if row.Status != health.StatusPass {
			return summary
		}
	}

	return summary + " \u00b7 all pass"
}
