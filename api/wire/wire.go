// Package wire is the app↔agent wire-contract manifest — the single source of truth for the
// app-facing HTTP surface (docs/07-APP-API.md §1). It is the S.6 pattern applied to the wire:
// one versioned, CONTENT-DERIVED manifest, consumed by both the Go server and the Swift client and
// gated against the real binary, so the two sides cannot drift (docs/07 §0). v1's Ask client shipped
// a surface that 403'd because the client's idea of the contract drifted from the server's; the fix
// is to make drift impossible to REPRESENT — both sides derive from this one artifact.
//
// The version is derived from the manifest's own bytes (the same discipline as api/prompts.VersionOf,
// docs/04 #15), never a hand-bumped integer: a route or auth change that isn't reflected in a
// re-derived version is not constructable. The routes list below is the ONE list — the served
// manifest, the version, and the client's bundled copy all read from it, so there is no second list
// to drift (docs/02 L3.2).
//
// This is `api/` and Python-free (the home docs/05 §2 names for "contracts everything shares").
package wire

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// scheme tags the derivation so it can rotate without silent ambiguity (mirrors prompts.scheme and
// core/auth's signing-scheme label). Rotating the scheme moves every derived version — correct,
// because a derivation change IS a contract change.
const scheme = "wire-v1-sha256"

// AuthScheme declares, IN THE MANIFEST, how the client authenticates (docs/07 §2). Declaring the
// scheme here is what stops the client drifting onto a retired handshake — the v1 defect's own fix,
// now covering auth as well as shape. The §5.3 conformance gate reads this: "a client deriving auth
// from anything but the manifest is red."
type AuthScheme struct {
	Kind      string `json:"kind"`       // "bearer" — Authorization: Bearer <token>
	Header    string `json:"header"`     // "Authorization"
	Format    string `json:"format"`     // "Bearer <token>"
	TokenFile string `json:"token_file"` // ".run/token" — owner-only (0600), minted per run by `just run`
}

// Route is one app-facing endpoint: its method, path, whether it requires the token, and a
// description of its request/response shape. Descriptions are prose (the gate observes the real
// decoded shape, docs/07 §5); they document the contract for a reader.
type Route struct {
	Method   string `json:"method"`
	Path     string `json:"path"`
	Auth     bool   `json:"auth"` // token required? (docs/07 §2 — every route but /v1/status)
	Request  string `json:"request,omitempty"`
	Response string `json:"response"`
}

// Manifest is the served artifact (GET /v1/wire): the version, the auth scheme, and every route the
// server currently serves. Version is ALWAYS Version() over the (Auth, Routes) content — Current is
// the only constructor that fills it, so a Manifest cannot carry a version that disagrees with its
// content.
type Manifest struct {
	Version string     `json:"version"`
	Auth    AuthScheme `json:"auth"`
	Routes  []Route    `json:"routes"`
}

// authScheme is the per-run capability-token scheme (docs/07 §2, H3 decided).
var authScheme = AuthScheme{
	Kind:      "bearer",
	Header:    "Authorization",
	Format:    "Bearer <token>",
	TokenFile: ".run/token",
}

// routes is the SINGLE SOURCE OF TRUTH for the app-facing surface. It enumerates exactly the routes
// the server serves TODAY (Phase 1: the read surfaces + the liveness carve-out + the manifest
// itself). Declaring a route that 404s would advertise a surface the client cannot reach — the v1
// drift this manifest exists to prevent — so verb/provision routes (docs/07 §3) are added here when
// their handlers land (Phase 2/3/4), and the content-derived version moves then, by design.
var routes = []Route{
	{Method: "GET", Path: "/v1/status", Auth: false,
		Response: "object: capability-name -> state (never-fired|exercised). The tokenless liveness carve-out (docs/07 §2)."},
	{Method: "GET", Path: "/v1/wire", Auth: true,
		Response: "this manifest (docs/07 §1)."},
	{Method: "GET", Path: "/v1/roster", Auth: true,
		Response: "array of {name, capability, tier, origin, resident} from the signed loadout (docs/07 §3)."},
	{Method: "GET", Path: "/v1/inventory", Auth: true,
		Response: "object {loadout, models: [{role, name, runtime, tier, origin, license, digest, digest_source, " +
			"pinned_by, state}], tools: [{name, version, kind, source}]} — what this appliance is running; a value " +
			"nothing on the box records is served empty (cmd/scd/inventory.go)."},
	{Method: "GET", Path: "/v1/library", Auth: true,
		Response: "array of onboard corpus rows carrying provenance (docs/07 §3; source/last_refreshed complete at Phase 4)."},
	{Method: "GET", Path: "/v1/transparency", Auth: true,
		Response: "ordered array of envelopes — the record/transparency log (docs/07 §3, §4 shape)."},
	// /v1/ask and /v1/report — Phase B / wire-v2 (ops/CAMPAIGN-2026-09-10.md B1/B2/B3/B6). Both are
	// text/event-stream (docs/07 §3), not a single JSON body — Response below names the event sequence.
	// This entry existing at all, describing the CURRENT shape, is what re-derives Version() on every
	// future shape change to either verb — the same content-derived discipline this file's own header
	// names, applied to the two routes Phase B actually changed. (/v1/compute and /v1/provision/* are
	// registered handlers not yet listed here — a pre-existing gap this commit found but does not
	// close; out of scope for the wire-v2 emission pass.)
	{Method: "POST", Path: "/v1/ask", Auth: true,
		Request: "{question: string}",
		Response: "text/event-stream: zero or more `stage` ({stage}), `source` (post-attribution " +
			"admitted chunk: {chunk_id, doc_id, section, section_grade, store, text}), `adjudication` " +
			"({class, citations, text — text omitted when class=ungrounded}) and one `guard` " +
			"({screening, flagged, categories}) event, THEN exactly one terminal `result` " +
			"({kind, class, producer, claims: [{text, citations: [{chunk_id, doc_id, section, " +
			"section_grade, store}], class, grounded_child_only}], refused_claims, refusal}) — OR, if " +
			"content-blocked, a `screened` event and nothing else. No `token` event exists (B1: the " +
			"provisional pre-grounding channel was deleted, not narrowed)."},
	{Method: "POST", Path: "/v1/report", Auth: true,
		Request:  "{request: string}",
		Response: "identical event sequence to /v1/ask, terminal `result` carries `lines` instead of `claims`."},
	// /v1/code — L3.9/L5.8 (docs/07 §3 "Code (L3.9 / L5.8)", rev 3, 2026-10-11). Eight routes, every
	// one token-bearing (gates/wire G-WIRE-e, 24CODE surface-code tree).
	{Method: "GET", Path: "/v1/code", Auth: true,
		Response: "{serving, model, workspace, session} — what the Code surface may draw (S1)."},
	{Method: "POST", Path: "/v1/code/workspace", Auth: true,
		Request: "{path}",
		Response: "200 {root, files, checks[]}; 422 {error, refusal} with refusal one of " +
			"appliance-path|not-a-directory|over-cap; 409 {error, refusal:\"check-running\"} while an " +
			"operator-started check is in flight."},
	{Method: "POST", Path: "/v1/code/task", Auth: true,
		Request: "{task, session?}",
		Response: "text/event-stream: `stage` (planning|reading|editing|checking|result) and `tool` " +
			"({tool, path, outcome}) events, then exactly one terminal `result` carrying the Code " +
			"envelope, or one terminal `error`. No `token` events."},
	{Method: "POST", Path: "/v1/code/check", Auth: true,
		Request: "{session, check_id, target?}",
		Response: "a computed envelope: {id, time, kind:\"computation\", class:\"computed\", producer, " +
			"check_id, outcome, body}; outcome in passed|failed|limit."},
	{Method: "GET", Path: "/v1/code/file", Auth: true,
		Response: "{path, side, digest, from, lines[]} — the file pane; root-confined, paged."},
	{Method: "POST", Path: "/v1/code/apply", Auth: true,
		Request: "{session, change_set, files[]}",
		Response: "{apply_id, applied[], refused[]}, each refusal {path, reason} with reason one of " +
			"stale|outside-root|not-in-change-set. Recorded before it answers."},
	{Method: "POST", Path: "/v1/code/revert", Auth: true,
		Request:  "{apply_id}",
		Response: "the same shape as apply."},
	{Method: "POST", Path: "/v1/code/close", Auth: true,
		Request: "{session}",
		Response: "204; 409 {error, refusal:\"check-running\"} while an operator-started check is in " +
			"flight."},
}

// canonical marshals the version-independent content (Auth + Routes) deterministically. json.Marshal
// of a struct is field-ordered and stable, so the same content yields the same bytes on every process
// and machine — no map iteration, no clock, no salt (the properties prompts.VersionOf relies on too).
func canonical() []byte {
	b, err := json.Marshal(struct {
		Auth   AuthScheme `json:"auth"`
		Routes []Route    `json:"routes"`
	}{authScheme, routes})
	if err != nil {
		// The inputs are plain structs of strings/bools — Marshal cannot fail. Panic rather than
		// return a silent empty version that would let two contents share a version.
		panic("wire: manifest content is unmarshalable: " + err.Error())
	}
	return b
}

// Version is the content-derived wire version: sha256 over the (Auth, Routes) content, scheme-tagged.
// Same content => same version (provenance reproducible); any route/auth edit => a different version
// (a contract change cannot hide behind an unchanged version). Never empty.
func Version() string {
	sum := sha256.Sum256(canonical())
	return scheme + ":" + hex.EncodeToString(sum[:])
}

// Current returns the served manifest with its Version filled from its own content. It is the only
// constructor: callers cannot mint a Manifest whose Version disagrees with its Routes.
func Current() Manifest {
	return Manifest{
		Version: Version(),
		Auth:    authScheme,
		Routes:  append([]Route(nil), routes...), // defensive copy — the served list is read-only
	}
}
