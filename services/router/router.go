// Package router is the origin-aware model router (docs/02-DELIVERABLES.md L1.1, docs/01 §2).
//
// One rule governs the whole package: the tier is bound to the WEIGHTS, not the name. §2.3 is the
// single most important correction v1 produced — its tier was bound to an Ollama tag, so
// `ollama cp qwen3.5:35b olmo3-instruct:32b` made the router serve a T3 foreign model while
// stamping T1 / AI2 (US) / Apache-2.0 on the provenance footer, confidently and falsely. So Serve
// hashes the bytes `open` actually yields for a name and compares against the SIGNED manifest's
// digest; a mismatch fails closed. Verify the artefact, never the name that points at it.
//
// The router is filesystem-free by construction: both the availability oracle and the name→bytes
// loader are INJECTED (New), so the swap is expressible as "open returns different bytes than the
// manifest attests" without any OS convention a test could go green over.
//
// Implemented to gates/L1.1/CONTRACT.md, which was frozen without reading this file.
package router

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"sync"
)

// Capability — the canonical vocabulary. docs/01 §2.2. A closed set.
type Capability string

const (
	Reason Capability = "reason"
	Code   Capability = "code"
	Embed  Capability = "embed"
	Rerank Capability = "rerank"
	Guard  Capability = "guard"
	ASR    Capability = "asr"
)

// Tier — the trust tier. docs/01 §2.1. Ordered by trust: T1 (open-verified) is the most trusted,
// T3 (foreign-reviewed) the least.
type Tier string

const (
	T1 Tier = "T1" // open-verified
	T2 Tier = "T2" // domestic/allied
	T3 Tier = "T3" // foreign-reviewed
)

// trust ranks a tier by descending trust: lower number = more trusted. Used only for the
// classification ceiling (higher classification admits only more-trusted tiers). An unrecognised
// tier ranks as maximally untrusted, so it never clears any ceiling above unclassified.
func (t Tier) trust() int {
	switch t {
	case T1:
		return 1
	case T2:
		return 2
	case T3:
		return 3
	default:
		return 99
	}
}

// Entry — one model in the portfolio, as recorded in the SIGNED loadout manifest.
type Entry struct {
	Name       string
	Capability Capability
	Tier       Tier
	Origin     string
	License    string
	Digest     string // sha256 of the blob. REQUIRED.
	Priority   int

	// Resident marks membership in the ALWAYS-RESIDENT tier (docs/01 §1/§2.2a — embedder,
	// reranker, guard, ASR, injection screener are always resident; the primary reasoning model
	// and the hot-swap specialist are NOT — they load on demand and have their own budget lines).
	// Only Resident entries are charged against the resident-set ceiling (CheckResidentBudget).
	Resident bool

	// ResidentBytes is the entry's attested resident memory footprint, in bytes, measured at
	// provisioning. REQUIRED (>0) for a Resident entry: a resident model that attests no footprint
	// is how "always resident" accretes silently (docs/01 §1), so it is refused — the mirror of
	// Verify's blank-digest rule. Ignored for a non-resident entry.
	ResidentBytes int64
}

// Manifest is the signed loadout: the provisioning-time list of portfolio entries. Entries is the
// construction surface; New derives an unexported, read-only roster from it.
type Manifest struct {
	Entries []Entry
}

// Verify fails on a manifest that attests nothing. docs/04 #6: v1's reverify_checksum verified an
// EMPTY manifest and so always returned true — DryRun passed, Execute did nothing, Verify said
// "verified". Verifying nothing is not verification. An entry with no name or no digest attests
// nothing either: the digest is the whole binding of tier to weights (§2.3), so a blank one is a
// hole in the signed loadout, not a verified one.
func (m Manifest) Verify() error {
	if len(m.Entries) == 0 {
		return fmt.Errorf("router: empty manifest — verifying nothing is not verification (docs/04 #6)")
	}
	for i, e := range m.Entries {
		if e.Name == "" {
			return fmt.Errorf("router: manifest entry %d has no name", i)
		}
		if e.Digest == "" {
			return fmt.Errorf("router: manifest entry %d (%q) has no digest — the tier is bound to the "+
				"weights via the digest (§2.3), so a blank digest attests nothing", i, e.Name)
		}
	}
	return nil
}

// CheckResidentBudget refuses a loadout whose ALWAYS-RESIDENT set exceeds the RAM ceiling — at
// provisioning time. It is a pure function of the manifest (callable before New/Serve), so the
// overflow is caught online and REFUSED, never discovered in the field (docs/01 §1, docs/02 L2.6;
// the refuse-not-discover shape of docs/04 #6, already the spine of Verify).
//
//   - The charge is the SUM of ResidentBytes over the Resident entries — not the largest, not the
//     first. Non-resident entries are NOT charged, whatever their ResidentBytes (they load on
//     demand against their own budget lines, docs/01 §1).
//   - A Resident entry with ResidentBytes <= 0 attests no footprint ⇒ refused, whatever the
//     ceiling: that is the hole through which "always resident" accretes silently (docs/01 §1),
//     the mirror of Verify's blank-digest rule. Checked per-entry during the walk, so it refuses
//     even when the summed set would otherwise fit.
//   - "Exceeds" is strict: charge > ceiling ⇒ error; charge == ceiling ⇒ nil (it fits). The docs
//     freeze "overflow", not the exact boundary — see gates/L2.6/CONTRACT.md Holes.
//
// ceiling is the always-resident budget in bytes — a PROVISIONING INPUT, not a constant, because
// docs/01 §1 gives a RANGE (~5–7 GB); pinning an exact ceiling here would freeze policy the docs
// leave open (cf. classCeiling).
func (m Manifest) CheckResidentBudget(ceiling int64) error {
	var charge int64
	for i, e := range m.Entries {
		if !e.Resident {
			continue
		}
		if e.ResidentBytes <= 0 {
			return fmt.Errorf("router: resident entry %d (%q) attests no footprint (ResidentBytes=%d) — "+
				"the always-resident tier must not drift silently (docs/01 §1)", i, e.Name, e.ResidentBytes)
		}
		charge += e.ResidentBytes
	}
	if charge > ceiling {
		return fmt.Errorf("router: always-resident set (%d bytes) exceeds the RAM ceiling (%d bytes) — "+
			"refusing at provisioning, not discovering the overflow in the field (docs/01 §1)", charge, ceiling)
	}
	return nil
}

// Router resolves a capability+classification to a model and verifies the artefact before serving.
// All fields are unexported: the roster is provisioning-time only and read-only in the field
// (CONTRACT "Forbidden"; docs/02 L5.4). Changing a tier requires re-provisioning, not a setter.
type Router struct {
	entries   []Entry
	available func(name string) bool
	open      func(name string) (io.ReadCloser, error)

	// verify is §2.3 step (2) — the manifest→blobs content check (docs/01 §2.3 H1). New leaves it
	// nil (step-1-only: the per-request manifest-identity hash); NewVerifying sets it to the
	// blob-content verifier (production injects (*inference.OllamaStore).VerifyArtefact). A nil
	// verify means Serve does the shipped step (1) alone — exactly the pre-F3 behaviour.
	verify func(name, pinnedDigest string) error

	// establish is the OTHER END of the artefact binding, and it is a separate field from verify
	// for one reason: THE TWO ENDS ARE ESTABLISHED ON DIFFERENT CLOCKS (OPEN-FINDINGS
	// 24LOADOUT-P6; gates/artefact-attestation AA-1). verify is the ~9 s local blob hash and runs
	// ONCE per (name, digest) per process, deliberately (verifyOnce, docs/01 §2.3 H1). establish
	// is the far end — a fact about a peer that can change between two asks with nothing on this
	// appliance's side moving — and it runs on EVERY Serve. nil ⇒ no second end (New and
	// NewVerifying build routers whose only end is the local one).
	establish func(name, pinnedDigest string) error

	// verified caches step (2)'s result per (name, pinnedDigest) for this Router's (process's)
	// lifetime, so the ~9 s/artefact Merkle hash runs ONCE per (tag, manifest-digest), never per
	// request (H1: the operator rejected a per-request blob hash on the merits). The RESULT is
	// cached whether it passed or failed — a corrupt artefact refuses without re-hashing 21 GB each
	// request; a fresh Router (a superd restart is a fresh process) re-verifies from empty.
	//
	// mu covers THIS MAP AND NOTHING ELSE. It used to be held across r.verify too, which made one
	// artefact's hash a global barrier (24COST-P7; see verifyOnce). The entry is inserted before its
	// verify starts, so a racer for the same key finds it and waits on the channel rather than
	// starting a second hash — which is why the map's value cannot be a bare error.
	mu       sync.Mutex
	verified map[string]*verification
}

// verification is one (name, pinnedDigest)'s step (2), in flight or finished. done is closed exactly
// once, by the goroutine that created the entry, immediately after err is set; err is written before
// that close and read only after it, so the channel is the happens-before edge and err needs no lock
// of its own.
type verification struct {
	done chan struct{}
	err  error
}

// New builds a router from a signed manifest.
//
// Both injected seams fail CLOSED when absent, by refusing to construct:
//   - available == nil: v1 treated nil as "assume everything is available" and no test covered the
//     shipped default (docs/04 #13). If the router cannot ask whether a model is loadable, it refuses.
//   - open == nil: a router that cannot READ the bytes it is about to serve cannot hash them, so it
//     cannot verify them, so it refuses. The mirror of the availability rule at the artefact check.
//
// The manifest itself must Verify: New will not build a router over a loadout that attests nothing.
func New(m Manifest, available func(name string) bool, open func(name string) (io.ReadCloser, error)) (*Router, error) {
	if available == nil {
		return nil, fmt.Errorf("router: nil availability oracle — the router cannot ask if a model is " +
			"loadable, so it refuses (fail closed; docs/04 #13)")
	}
	if open == nil {
		return nil, fmt.Errorf("router: nil blob loader — the router cannot read the bytes it would serve, " +
			"so it cannot verify them, so it refuses (fail closed; §2.3)")
	}
	if err := m.Verify(); err != nil {
		return nil, err
	}
	entries := make([]Entry, len(m.Entries))
	copy(entries, m.Entries)
	return &Router{entries: entries, available: available, open: open}, nil
}

// NewVerifying is New plus §2.3 step (2): the two-tier load-path verification (docs/01 §2.3 H1,
// 23STORE-F3). New alone does step (1) only — the per-request manifest-identity hash — which catches
// the `ollama cp` swap (the manifest bytes change) but NOT a blob altered IN PLACE with the manifest
// untouched: the router would trust the name, not the artefact. verify closes that gap. Production
// injects (*inference.OllamaStore).VerifyArtefact — whose (tag, pinnedManifestDigest string) error
// signature is exactly this seam — and Serve runs verify(e.Name, e.Digest) AFTER its manifest hash and
// BEFORE returning a Session, ONCE per (name, digest) for the process lifetime (see Router.verified).
//
// verify == nil fails CLOSED by refusing to construct, mirroring New's nil-open rule: NewVerifying's
// whole purpose is the step-(2) tier, so a caller that reaches for it with no verifier has asked for
// verification it cannot perform — that is a hole in the load path, not a verified one. A caller that
// genuinely wants step-1-only uses New.
func NewVerifying(m Manifest, available func(name string) bool, open func(name string) (io.ReadCloser, error),
	verify func(name, pinnedDigest string) error) (*Router, error) {
	if verify == nil {
		return nil, fmt.Errorf("router: nil blob-content verifier — NewVerifying is New plus §2.3 step (2); " +
			"a router that cannot verify the manifest→blobs binding it was asked to verify refuses (fail closed; §2.3 H1)")
	}
	r, err := New(m, available, open)
	if err != nil {
		return nil, err
	}
	r.verify = verify
	r.verified = make(map[string]*verification)
	return r, nil
}

// NewAttesting is NewVerifying plus the SECOND END of the artefact binding, on its own clock.
//
// THE TWO ENDS ARE NOT ONE FACT AND THEY ARE NOT ON ONE CLOCK (OPEN-FINDINGS 24LOADOUT-P6, HIGH,
// prover pass 90; gates/artefact-attestation AA-1/AA-2). 24LOADOUT-P4 joined them and put BOTH
// inside the `verify` seam — which verifyOnce caches for the process lifetime, because the LOCAL
// end is the ~9 s Merkle hash the operator rejected paying per request (docs/01 §2.3 H1). So the
// far end inherited that cache by sharing a seam with it: measured by the prover as ask #1 200 from
// artefact A, the engine's artefact changed under the running appliance, ask #2 200 from artefact
// B, `/api/tags` asked ONCE in total and two generations driven. THE BINDING WAS NOT WEAK, IT WAS
// EXPIRED — and under launchd KeepAlive a process lives for weeks.
//
// The two costs are not the same decision, so the two lifetimes are not either: `establish` is a
// local metadata round trip on the order of a millisecond and Serve runs it EVERY time, while
// `verify` keeps verifyOnce exactly as LV-3/LV-4 froze it. Nothing here re-opens the per-request
// blob hash; the cheap check simply stops charging its cache to the expensive one.
//
// establish == nil fails CLOSED by refusing to construct, for NewVerifying's own reason one end
// along: a caller that reaches for NewAttesting has asked for the far end to be established, and a
// nil seam would silently answer that request with a router that establishes nothing. A caller that
// genuinely has no far end (no engine — the local store IS the whole of the load path) uses
// NewVerifying, and its Serve is unchanged.
func NewAttesting(m Manifest, available func(name string) bool, open func(name string) (io.ReadCloser, error),
	verify func(name, pinnedDigest string) error, establish func(name, pinnedDigest string) error) (*Router, error) {
	if establish == nil {
		return nil, fmt.Errorf("router: nil artefact establisher — NewAttesting is NewVerifying plus the " +
			"engine end of the binding; a router that cannot establish the artefact that will PRODUCE the " +
			"tokens refuses (fail closed; 24LOADOUT-P6)")
	}
	r, err := NewVerifying(m, available, open, verify)
	if err != nil {
		return nil, err
	}
	r.establish = establish
	return r, nil
}

// verifyOnce runs §2.3 step (2) at most once per (name, pinnedDigest) for this Router's lifetime and
// caches the result (pass or fail). A fresh Router starts with an empty cache and re-verifies — which
// is how a superd restart re-checks the artefact (H1).
//
// THE LOCK IS NOT WRONG, ITS EXTENT WAS (OPEN-FINDINGS 24COST-P7, HIGH, prover pass 47; LV-3 and LV-4
// in gates/loadverify/CONTRACT.md). This used to be `r.mu.Lock(); defer r.mu.Unlock()` around the whole
// function, with `r.verify` called inside it. `r.mu` is this Router's ONLY mutex, so one verify that
// did not return wedged verification for EVERY tag for the process lifetime — MEASURED by the prover
// with two independent entries and a 2 s context deadline on the healthy one: "healthy, unrelated tag:
// DID NOT RETURN within 10s". A caller's deadline cannot rescue it, because sync.Mutex.Lock is not
// context-aware. And a wedge is not a fail-closed (docs/00 §3): no error, no exit code, no log line,
// and under launchd KeepAlive no crash and no restart either.
//
// The gap was in the CONTRACT and not only here. "Once per (tag, manifest-digest)" is a statement about
// how OFTEN the hash runs; it never said, and never meant, that one artefact's hash is a global
// barrier. The two are separable, so they are separated: r.mu now covers the map and nothing else, and
// what serialises a single key is that key's own completion channel.
//
// AND THE OBVIOUS FIX IS THE WRONG ONE, WHICH IS WHY THE MAP STAYS UNDER A LOCK. Deleting r.mu also
// stops a stuck verify blocking unrelated tags — and returns the appliance to the per-request blob
// hash the operator rejected on the merits (docs/01 §2.3 H1, ~9 s/artefact × every racer in a cold
// burst), and leaves r.verified taking concurrent map writes, which is a Go `fatal error` that no
// recover catches and no restart diagnoses. LV-3 and LV-4 are both halves of one property.
//
// A SECOND CALLER FOR THE SAME KEY STILL WAITS, and that is the once-ness rather than a residual: it
// is asking about the artefact whose verify is in flight, so there is nothing else for it to be told
// yet. What LV-3 forbids is an UNRELATED artefact paying for it.
func (r *Router) verifyOnce(name, pinnedDigest string) error {
	key := name + "\x00" + pinnedDigest

	r.mu.Lock()
	if v, ok := r.verified[key]; ok {
		r.mu.Unlock()
		<-v.done
		return v.err
	}
	v := &verification{done: make(chan struct{})}
	r.verified[key] = v
	r.mu.Unlock()

	// OUTSIDE THE LOCK, DELIBERATELY. This is the ~9 s hash, and on the shipped path it is the call
	// that was measured never to return. Every other key runs its own concurrently; every racer on
	// THIS key blocks on v.done above and none of them re-runs it.
	v.err = r.verify(name, pinnedDigest)
	close(v.done)
	return v.err
}

// CachedResult reports the RECORDED result of this Router's own verifyOnce for (name, pinnedDigest) —
// a pure map read. It never calls verify, never blocks waiting on one, and never holds r.mu across
// anything but the read itself. found is false whenever no Serve (or WarmVerify) on this process has
// FINISHED resolving this exact key — "never started" and "in flight, not yet returned" are
// deliberately indistinguishable from the outside: a caller may not treat an in-flight verify as a
// verdict, which is why this never waits on v.done the way verifyOnce's own callers do. A fresh Router
// (fresh process) starts with found=false for every key, matching the fresh-process re-verify docs/01
// §2.3 (H1) already requires (OPEN-FINDINGS 24RETR-P37, D-110; gates/loadverify G-LVe).
func (r *Router) CachedResult(name, pinnedDigest string) (err error, found bool) {
	key := name + "\x00" + pinnedDigest
	r.mu.Lock()
	v, ok := r.verified[key]
	r.mu.Unlock()
	if !ok {
		return nil, false
	}
	select {
	case <-v.done:
		return v.err, true
	default:
		return nil, false
	}
}

// WarmVerify runs verifyOnce for (name, pinnedDigest) — exactly the key a Serve resolving to this
// artefact would use — if this Router has a verify seam at all. It is the boot-time warm path's seam
// for 24RETR-P37/D-110: a caller that knows a specific (name, digest) pair ahead of any request (a
// loadout entry known at load time) can populate CachedResult for it without resolving a capability,
// without waiting on HTTP to start, and without paying for or blocking on an UNRELATED artefact's own
// in-flight verify — verifyOnce's own per-key channel already isolates that (LV-3). Meant to be called
// in its own goroutine; it runs the ~9 s hash synchronously on whatever goroutine calls it. A Router
// built via New (verify == nil) does nothing — step (2) does not apply to it.
func (r *Router) WarmVerify(name, pinnedDigest string) {
	if r.verify == nil {
		return
	}
	r.verifyOnce(name, pinnedDigest)
}

// classCeiling returns the least-trusted tier still eligible at a classification. Higher
// sensitivity admits only more-trusted origins. An UNRECOGNISED classification is treated as
// maximally sensitive (T1-only) — fail closed, never open.
//
// HOLE (REPORT-L1.1 H4): the class→tier table is specified nowhere in the docs. The gates pin only
// two points — T1 eligible for "unclassified" (G1.1a) and T3 ineligible for "top-secret" (G1.1d).
// The confidential/secret rows and the unknown-class rule below are the builder's monotone default,
// not a frozen policy; the reviewer owns the real one.
func classCeiling(class string) Tier {
	switch class {
	case "unclassified":
		return T3
	case "confidential":
		return T2
	case "secret":
		return T2
	case "top-secret":
		return T1
	default:
		return T1 // unknown classification ⇒ most restrictive
	}
}

// eligible reports whether a tier may serve at a classification: it must be at least as trusted as
// the class ceiling. This is a POLICY fact and is applied before any AVAILABILITY (performance) fact.
func eligible(t Tier, class string) bool {
	return t.trust() <= classCeiling(class).trust()
}

// resolve is the shared core of Select and Serve: capability → tier eligibility → availability, in
// THAT order. Order is load-bearing (CONTRACT): an ineligible model that happens to be warm must
// never be substituted for an eligible one that is cold. A cold eligible model means refuse, never
// downgrade. Among the survivors, higher Priority wins; Name breaks ties for determinism.
func (r *Router) resolve(c Capability, class string) (Entry, error) {
	var candidates []Entry
	for _, e := range r.entries {
		if e.Capability != c {
			continue
		}
		if !eligible(e.Tier, class) { // POLICY first
			continue
		}
		if !r.available(e.Name) { // PERFORMANCE second
			continue
		}
		candidates = append(candidates, e)
	}
	if len(candidates) == 0 {
		return Entry{}, fmt.Errorf("router: no eligible, available model for capability %q at classification %q",
			c, class)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Priority != candidates[j].Priority {
			return candidates[i].Priority > candidates[j].Priority
		}
		return candidates[i].Name < candidates[j].Name
	})
	return candidates[0], nil
}

// Select returns the model that will serve this capability at this classification, applying
// eligibility before availability. It does NOT read the blob — Serve does the artefact check.
func (r *Router) Select(ctx context.Context, c Capability, class string) (Entry, error) {
	return r.resolve(c, class)
}

// Session is the resolved, artefact-verified model ready to serve. It carries the Entry whose
// digest was confirmed against the actual bytes, so the caller stamps provenance from the model it
// truly loaded — never from a name that could point elsewhere.
type Session struct {
	Model Entry
}

// TierUnattested is the tier CLAIM for tokens whose producing artefact this appliance did not
// establish. It is deliberately not a Tier: a Tier is a policy fact about a rostered artefact and
// three of them are the closed set, while this is a statement about a set of TOKENS — and the whole
// of 24LOADOUT-P5 is that those are two different things wearing one word.
const TierUnattested = "unattested"

// AttestedTier is the tier this appliance may CLAIM on tokens produced under this session, and it
// is NOT Model.Tier. The gap between the two is the whole of OPEN-FINDINGS 24LOADOUT-P5 (HIGH,
// prover pass 90; gates/artefact-attestation AA-3).
//
// docs/00 §3: *the tier is bound to the weights, not the name.* The rostered tier is a property of
// an ARTEFACT the operator provisioned and signed for. A tier on an ANSWER is a different sentence:
// it says THESE TOKENS came from that artefact. This appliance establishes the first end to blob
// depth — §2.3 step (1) hashes the manifest, step (2) hashes every blob the manifest names — and it
// establishes the second end only as far as the producing engine's own report of a manifest NAME
// (Router.establish). A self-report is not an artefact identity.
//
// AND THE GAP IS NOT THEORETICAL, MEASURED AGAINST THE VENDOR (ollama 0.31.1, prover pass 90): 4096
// bytes flipped in place inside a real model blob, filename and size unchanged, leave /api/tags'
// `digest` IDENTICAL, its `size` IDENTICAL and the manifest file's sha256 IDENTICAL — and the engine
// still serves, with a different output. A MANIFEST DIGEST DOES NOT COVER BLOB CONTENT. That is
// precisely what §2.3 step (2) exists to catch, and step (2) takes a FILESYSTEM PATH: it cannot be
// pointed at another process's store. Wherever the engine's store is not this appliance's store —
// which a remote endpoint creates BY DEFINITION, and which gates/remote-host exists because the
// product supports — the weights that answer are verified by nobody.
//
// SO THE CLAIM IS RESTRICTED RATHER THAN THE SERVICE REFUSED. The two are not equivalent and only
// one is allowed: docs/00 §3 says containment achieved by not functioning is not containment, and
// gates/artefact-binding G-AB-a — frozen, green, five mutants RED — already requires this appliance
// to SERVE against an engine of exactly this shape. What it may not do is stamp T1 on bytes nobody
// established. A caveat field beside an unchanged "tier":"T1" would be docs/04's own shape; the
// claim itself is what moves.
//
// THIS RETURNS A CONSTANT BECAUSE THE PRODUCT CURRENTLY HAS NO WAY TO EARN ANYTHING ELSE, AND THAT
// IS STATED RATHER THAN HIDDEN BEHIND A BRANCH NOTHING CAN TAKE. Ollama exposes no read surface for
// blob CONTENT and no establishable statement of which store it serves from — a path in a JSON field
// is asserted, not established. The day the far end can be established (a vendor surface that reads
// blob content, an engine whose store this appliance hashes, or co-location proved rather than
// configured) is the day this function grows its other answer, and it is the only place that has to
// change. Whoever writes that branch: Session.Model.Tier is what it returns.
func (s Session) AttestedTier() string {
	return TierUnattested
}

// Attestation is the one sentence that says what this appliance ESTABLISHED about the artefact
// behind these tokens and to what depth — the basis of AttestedTier, written down rather than left
// to be inferred (OPEN-FINDINGS 24LOADOUT-P7; gates/artefact-attestation AA-4).
//
// It names the rostered tier because an operator needs to know WHICH signed roster row served, and
// naming it inside the sentence that says it is not attested is the opposite of asserting it. What
// would be wrong is the roster tier sitting in the Tier field with a caveat beside it.
//
// It is the same sentence for every ask of a given artefact, deliberately: what distinguishes two
// artefacts served under one tag is Session.Model.Digest, which is an IDENTITY. Prose is not one.
func (s Session) Attestation() string {
	return fmt.Sprintf("the artefact was established on this appliance's own disk to blob depth "+
		"(docs/01 §2.3: the manifest's identity, then every blob it names); the engine that produced these "+
		"tokens is bound to it only by its own report of a manifest name, which does not cover blob content, "+
		"so the rostered tier %s is NOT attested for them (docs/00 §3, 24LOADOUT-P5)", s.Model.Tier)
}

// Serve resolves the model AND VERIFIES THE ARTEFACT before use: it hashes the stream open(name)
// yields and compares it to the entry's attested digest. Mismatch ⇒ REFUSE. A blob that matches its
// digest serves. This is §2.3 — the technical barrier against the `ollama cp` swap.
func (r *Router) Serve(ctx context.Context, c Capability, class string) (Session, error) {
	e, err := r.resolve(c, class)
	if err != nil {
		return Session{}, err
	}

	rc, err := r.open(e.Name)
	if err != nil {
		return Session{}, fmt.Errorf("router: cannot read blob for %q, refusing to serve unverified: %w", e.Name, err)
	}
	defer rc.Close()

	h := sha256.New()
	if _, err := io.Copy(h, rc); err != nil {
		return Session{}, fmt.Errorf("router: reading blob for %q failed, refusing to serve unverified: %w", e.Name, err)
	}
	got := hex.EncodeToString(h.Sum(nil))

	if got != e.Digest {
		return Session{}, fmt.Errorf("router: blob for %q hashes to %s but the signed manifest attests %s — "+
			"the artefact is not what the tier is bound to; refusing to serve (§2.3)", e.Name, got, e.Digest)
	}

	// §2.3 step (2), tier two (docs/01 §2.3 H1): step (1) above verified the tag→manifest binding
	// (the swap). step (2) verifies the manifest→blobs binding — every named blob is present and
	// hashes to the digest the manifest states — catching a blob altered IN PLACE while the manifest
	// was left intact. It runs once per (name, digest) for the process lifetime; a non-nil result ⇒
	// REFUSE (fail closed). New builds a step-1-only router (verify == nil), preserving the shipped
	// pre-F3 behaviour; NewVerifying wires this tier.
	if r.verify != nil {
		if err := r.verifyOnce(e.Name, e.Digest); err != nil {
			return Session{}, fmt.Errorf("router: artefact for %q failed load-time blob-content verification, "+
				"refusing to serve (§2.3 step 2): %w", e.Name, err)
		}
	}

	// THE FAR END, ON ITS OWN CLOCK — EVERY Serve, NEVER CACHED (24LOADOUT-P6, AA-1). The two lines
	// above establish what is on THIS box's disk and are worth a per-boot cache at ~9 s an artefact.
	// This one establishes what the ENGINE will generate from, it costs a metadata round trip, and it
	// is a fact about somebody else's process: an `ollama pull` on the engine's box, a remounted
	// external volume or a re-pointed peer changes it between two asks with nothing here moving. A
	// cached answer to that question is not a weak check, it is an expired one.
	//
	// AND IT IS BEFORE THE Session, WHICH IS BEFORE THE FIRST TOKEN. Every caller binds a driveable
	// model from the Session that Serve returns, so a refusal here has driven ZERO generations — the
	// ordering clause holds structurally, with no new ordering to get right. Same argument, same
	// place, as 24LOADOUT-P4's.
	if r.establish != nil {
		if err := r.establish(e.Name, e.Digest); err != nil {
			return Session{}, fmt.Errorf("router: the artefact for %q could not be established at the engine "+
				"that would produce the tokens, refusing to serve before the first one (§2.3, 24LOADOUT-P6): %w",
				e.Name, err)
		}
	}
	return Session{Model: e}, nil
}

// MayUseTool enforces T3's absolute tool-reach boundary. docs/01 §6: a T3 model NEVER touches a
// non-sandboxed tool — no per-case exceptions, no trusted-tool list, no flag. A side-effecting call
// does its damage at call time, so screening output after the fact is too late. A task that needs a
// non-sandboxed tool routes to T2 instead; the portfolio exists so capability and trust decouple.
func (r *Router) MayUseTool(e Entry, toolSandboxed bool) bool {
	if e.Tier == T3 && !toolSandboxed {
		return false
	}
	return true
}
