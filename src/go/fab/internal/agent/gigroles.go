package agent

// The gig roles fab asks for. fab's stages and its retired role names map onto
// these four; gig owns what each role means (which CLI, model and effort).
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

// gigRoleAliases map fab's retired role names to gig roles for one release.
// `operator` joined the Brief's four so hexokit's operator tier, which still
// resolves through `fab agent operator`, lands on the session depth.
var gigRoleAliases = map[string]string{
	"default":  GigRoleSession,
	"operator": GigRoleSession,
	"doing":    GigRoleWorker,
	"fast":     GigRoleQuick,
	"hydrate":  GigRoleWorker,
}

// gigRoleNames are the roles fab passes through unchanged (kind "role").
var gigRoleNames = map[string]bool{
	GigRoleSession: true, GigRoleWorker: true, GigRoleReview: true, GigRoleQuick: true,
}

// GigRoleForStage returns the gig role a pipeline stage maps to and whether the
// stage is known.
func GigRoleForStage(stage string) (string, bool) {
	role, ok := gigStageRoles[stage]
	return role, ok
}

// GigRole resolves what a `fab agent` / `fab resolve-agent` selector means to
// gig: a retired role name via the alias table, else a stage via the stage map,
// else the name itself (gig warns and resolves an unregistered role as a worker).
// An empty selector is the session role. kind is "stage" for a stage name and
// "role" otherwise; role names win over stages, so the shared names (review,
// hydrate) report as roles.
func GigRole(selector string) (role, kind string) {
	if selector == "" {
		return GigRoleSession, "role"
	}
	if role, ok := gigRoleAliases[selector]; ok {
		return role, "role"
	}
	if gigRoleNames[selector] {
		return selector, "role"
	}
	if role, ok := gigStageRoles[selector]; ok {
		return role, "stage"
	}
	return selector, "role"
}
