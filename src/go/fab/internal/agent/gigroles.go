// Package agent holds the small, fab-owned policy that stays on fab's side of the
// gig seam: which gig role each pipeline stage asks for, the Claude model-alias
// rules the native dispatch rung needs, and the skill-invocation prefix. Which
// CLI, model and effort actually play a role is gig's decision (internal/gig);
// nothing here resolves one.
package agent

import (
	"sort"
	"strings"
)

// The gig roles fab asks for. fab's stages map onto these four; gig owns what
// each role means (which CLI, model and effort).
const (
	GigRoleSession = "session" // the agents a user talks to; intake
	GigRoleWorker  = "worker"  // execution: apply, review-pr, hydrate
	GigRoleReview  = "review"  // review — author/critic separation
	GigRoleQuick   = "quick"   // ship and other near-mechanical work
)

// gigStageRoles is the FIXED stage → gig role map: Go policy, not user-overridable
// (the user's lever is `gig preset`, which changes what a role resolves to).
var gigStageRoles = map[string]string{
	"intake":    GigRoleSession,
	"apply":     GigRoleWorker,
	"review-pr": GigRoleWorker,
	"review":    GigRoleReview,
	"hydrate":   GigRoleWorker,
	"ship":      GigRoleQuick,
}

// gigRoleNames are the four gig roles fab uses, accepted as selectors as themselves.
var gigRoleNames = map[string]bool{
	GigRoleSession: true, GigRoleWorker: true, GigRoleReview: true, GigRoleQuick: true,
}

// GigRoleForStage returns the gig role a pipeline stage maps to and whether the
// stage is known.
func GigRoleForStage(stage string) (string, bool) {
	role, ok := gigStageRoles[stage]
	return role, ok
}

// StageNames returns the pipeline stage names fab maps to gig roles, sorted
// (stable for help text, the stage_hooks reference and the doc drift guard).
func StageNames() []string {
	names := make([]string, 0, len(gigStageRoles))
	for stage := range gigStageRoles {
		names = append(names, stage)
	}
	sort.Strings(names)
	return names
}

// GigRoleNames returns the four gig roles fab uses, sorted.
func GigRoleNames() []string {
	names := make([]string, 0, len(gigRoleNames))
	for role := range gigRoleNames {
		names = append(names, role)
	}
	sort.Strings(names)
	return names
}

// GigRole resolves a `fab dispatch resolve` selector to the gig role it asks
// for: a pipeline stage maps through the stage map (kind "stage"); one of the
// four gig roles fab uses passes through as itself (kind "role"). A stage name wins,
// so `review` — both a stage and a role, asking gig for the same role either
// way — reports as the stage the pipeline skills typed. Anything else, including
// the retired fab role aliases (default, operator, doing, fast), is not a
// selector: ok is false.
func GigRole(selector string) (role, kind string, ok bool) {
	if role, ok := gigStageRoles[selector]; ok {
		return role, "stage", true
	}
	if gigRoleNames[selector] {
		return selector, "role", true
	}
	return "", "", false
}

// SelectorHelp names every valid selector for usage errors.
func SelectorHelp() string {
	return "stages: " + strings.Join(StageNames(), ", ") + "; roles: " + strings.Join(GigRoleNames(), ", ")
}
