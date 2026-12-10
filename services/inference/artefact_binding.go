package inference

// THE ARTEFACT THAT IS VERIFIED IS THE ARTEFACT THAT ANSWERS.
//
// OPEN-FINDINGS `24LOADOUT-P4` (HIGH, tripwire-class, prover pass 89), `gates/artefact-binding/CONTRACT.md`
// §2 AB-1/AB-2. `docs/01` §2.3 owns the two-tier load-time verification; `docs/00` §3 owns the sentence this
// file exists to make true — *the tier is bound to the weights, not the name.*
//
// THE FINDING, IN ONE SENTENCE. THE APPLIANCE HASH-VERIFIED A DIRECTORY ON THE FILESYSTEM AND GENERATED ITS
// TOKENS AT A URL, AND NOTHING BOUND THE TWO. §2.3 ran against `OllamaStore` — a FILESYSTEM object rooted at
// `$OLLAMA_MODELS`, else `~/.ollama/models` — while every token came from `applianceEndpoint()`, an HTTP
// object. `cmd/scd/endpoint.go`'s *"THERE IS ONE RESOLUTION AND EVERY HALF OBEYS IT"* is true and it
// quantifies over the ENDPOINT; there was no analogous single resolution for the STORE and, worse, no
// mechanism anywhere that checked the two named the same BYTES. The only thing they shared was the tag.
//
// THIS TREE'S OWN LAW: CHECK-THEN-USE MUST BE THE SAME OBJECT, NOT THE SAME NAME. Here it was not even the
// same KIND of thing — and the machinery was alive, correct and fail-closed the whole time. A blob of the
// appliance's own store altered in place still refuses before a single token (`gates/loadverify`,
// `gates/artefact-binding` clause 0/b). The check RAN. It BIT. It was pointed at a different OBJECT from the
// one producing the tokens. ⭐ THE CONTROL IS THE FINDING.
//
// AND THE DAMAGE MODE HAS NO ADVERSARY IN IT. An operator keeps models on an external volume — the
// documented reason Ollama's `OLLAMA_MODELS` exists — the daemon hash-verifies THAT store and the engine
// serves from ITS OWN, and every answer carries a `T1` producer envelope assembled from the loadout entry.
// A green box whose attestation is about a directory nothing generated from.
//
// WHY THE JOIN IS THE ROUTER'S VERIFY SEAM AND NOT `ollamaProvider.For`, WHICH IS THE PRETTIER SEAM.
// `For` receives the verified `router.Session` and holds the engine client, so it is where this sentence
// most wants to live, and its own doc comment is the false claim `24LOADOUT-P4` measured (struck there, in
// place). It is not touched, for a reason that is measured rather than aesthetic:
// `gates/remote-host/g_rh_client_test.go:88` drives `For` with `router.Entry{Name: "qwen3:8b"}` — a ZERO
// Digest — against four hostile fixture hosts and then asserts on what `Turn` returned. A `For` that
// consulted the engine and failed closed would return before `Turn` ran, and would silently gut a frozen,
// 25/25-mutant-certified unit; and a `For` that SKIPPED the check on an empty Digest would be fail-open on
// the one input a wrong composition produces. The router's seam has neither problem: `router.Serve` refuses
// on a non-nil verify BEFORE it returns a `Session`, and `cmd/scd` calls `Serve` before the SSE stream opens
// (`verbs.go` `bind`, `compute.go`), so a refusal is a non-200 with **zero generations** — AB-1's ordering
// clause, structurally, with no new ordering to get right. ~~`router.verifyOnce` also caches per~~
// ~~`(name, pinnedDigest)` for the process lifetime, so the engine is asked once per artefact per boot.~~
//
// THAT LAST SENTENCE WAS TRUE, IT WAS WRITTEN AS A BENEFIT, AND IT WAS THE NEXT FINDING (`24LOADOUT-P6`,
// HIGH, prover pass 90 — MEASURED: ask #1 200 from artefact A, the engine's artefact changed under the
// running appliance, ask #2 200 from artefact B, `/api/tags` asked ONCE in total, two generations driven).
// It is STRUCK IN PLACE rather than deleted, because the sentence is the evidence: a cache bought for a
// ~9 s local hash was charged to a ~1 ms question about somebody else's process, and the binding was then
// not weak but EXPIRED. The two ends are now two methods on two clocks (`VerifyOnDisk` cached by
// `verifyOnce` exactly as before, `EstablishAtEngine` run by `Serve` on every ask) and `verifyOnce` itself
// is untouched — `gates/loadverify` LV-3/LV-4 own it and the 9 s is still not paid per request.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// apiTagsMax bounds what this appliance will read from an engine describing itself. A real Ollama box
// answers `/api/tags` in a few hundred bytes per model; a host that answers in gigabytes is a host, and
// BOUNDED BEFORE IT IS ATTEMPTED is `24COST-P2`'s law wherever the length is somebody else's to choose.
const apiTagsMax = 1 << 20

// engineAskTimeout bounds the one metadata call. It is a client timeout and not a context deadline because
// the router's seams are `func(name, pinnedDigest string) error` — carrying no context — so the caller's
// deadline cannot reach this call. `24COST-P7` is why that matters and why the bound is here: a verify that
// does not return used to wedge every tag, and now wedges only its own key (`router.verifyOnce`), but "only
// its own key" forever is still forever.
//
// AND THE COST THIS BOUND CARRIES MOVED WITH THE CLOCK (24LOADOUT-P6). This call is no longer answered from
// `verifyOnce`'s cache, so a dead or slow engine costs up to `engineAskTimeout` on EVERY ask rather than
// once per key per boot. That is the honest direction of the trade and it is bounded in both places: the
// wedge `24COST-P7` measured is a verify that never returns, and this one always returns. The old shape
// also cached the FAILURE for the process lifetime, so a single transient engine hiccup refused that
// artefact until the daemon restarted; per-ask, a recovered engine serves the next ask.
const engineAskTimeout = 30 * time.Second

// ArtefactBinding holds the two ends of the sentence: the filesystem store whose artefact §2.3 verifies,
// and the engine that will be asked to produce the tokens.
//
// IT EXPOSES THEM AS TWO METHODS BECAUSE THEY ARE ESTABLISHED TO DIFFERENT DEPTHS AND ON DIFFERENT CLOCKS
// (OPEN-FINDINGS 24LOADOUT-P5 and -P6, prover pass 90; `gates/artefact-attestation` AA-1/AA-3). It used to
// be one closure, and one closure is one clock: `router.verifyOnce` caches its seam for the process
// lifetime — correctly, for a ~9 s Merkle hash the operator rejected paying per request (`docs/01` §2.3 H1)
// — so a ~1 ms metadata round trip to somebody else's process inherited that cache by sharing a seam with
// it. The join is unchanged and the comparison is unchanged; what is separated is WHEN each half runs.
type ArtefactBinding struct {
	store  *OllamaStore
	root   string // the engine's NATIVE root, e.g. http://127.0.0.1:11434 — `/api/tags` is root-relative
	client *http.Client
}

// BindStoreToEngine returns the appliance's ONE artefact binding: the local artefact is verified exactly
// as before, AND the engine that will generate is required to hold THAT artefact under THAT tag. It is the
// ONE home of the join, and `cmd/scd`'s two composition roots (`verbs_prod.go`, `compute_prod.go`) both
// wire both of its ends into `router.NewAttesting`.
//
// IT TAKES THE SAME `endpoint` STRING THE PROVIDER TAKES, AND THAT IS THE POINT. The binding is worth
// nothing unless it is checked at the engine that will actually answer, so both call sites pass the value
// `applianceEndpoint()` returned and this function derives the native root itself — the same derivation
// `cmd/scd/verbs_prod.go` already does for the content guard, which drives Ollama's native surface for the
// same reason. A parameter naming a second host would be a second endpoint resolution, which is
// `24SPILL-P14` re-entering through the door built to close it.
//
// It fails closed on a nil store or an empty endpoint, mirroring `router.New`'s nil-seam rule and
// `NewOllamaProvider`'s empty-endpoint rule: a verifier that cannot reach one of the two ends cannot bind
// them, so it refuses to be constructed rather than existing as a check that always passes.
func BindStoreToEngine(store *OllamaStore, endpoint string) (*ArtefactBinding, error) {
	if store == nil {
		return nil, fmt.Errorf("inference: nil store — the artefact binding has no verified end to bind, so it refuses (fail closed; 24LOADOUT-P4)")
	}
	root := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(endpoint), "/"), "/v1")
	if root == "" {
		return nil, fmt.Errorf("inference: empty engine endpoint — the artefact binding has no serving end to bind, so it refuses (fail closed; 24LOADOUT-P4)")
	}
	b := &ArtefactBinding{
		store: store,
		root:  root,
		client: &http.Client{
			Timeout: engineAskTimeout,
			// THE SAME TWO SAFETY PROPERTIES THIS PACKAGE'S OTHER CLIENT CARRIES, SPELT OUT AT THIS MEMBER
			// RATHER THAN SHARED. `Proxy: nil` is `24SPILL-P15` — never proxy, decided by the transport on
			// every request, not a list of variable names refused (which is fail-open on every name its
			// author did not think of, and blind to a system-configured proxy entirely). `ErrUseLastResponse`
			// is `24SPILL-P10` — a peer does not get to choose where this appliance's next request goes, and
			// a 3xx arrives here as an ordinary non-200 and is refused like any other answer.
			//
			// b54's law is why this is not hoisted into a helper shared across packages: ⭐ A SHARED HOME FOR
			// A CLASS CAN RED THE VERY CENSUS THAT DEFINES THE CLASS. `noProxyTransport` is reused because it
			// is in THIS package already (`ollama.go`); nothing new is created for it to live in.
			Transport:     noProxyTransport(),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	return b, nil
}

// VerifyOnDisk is the LOCAL end, and it is the seam `router.NewVerifying`/`NewAttesting` cache per
// (name, pinnedDigest) for the process lifetime. That cache is correct and is not touched: this is §2.3
// step (2), the manifest→blobs content hash the operator priced at ~9 s an artefact and decided against
// paying per request (`docs/01` §2.3 H1, `gates/loadverify` LV-3/LV-4).
//
// It carries the bare-hex→LoadoutPin conversion (23STORE-F5) at inference's own boundary, which is where
// the router's string-typed seam stops being string-typed.
func (b *ArtefactBinding) VerifyOnDisk(name, pinnedDigest string) error {
	return b.store.VerifyArtefact(name, LoadoutPin(pinnedDigest))
}

// EstablishAtEngine is the ENGINE end, and `router.Serve` runs it on EVERY ask (24LOADOUT-P6, AA-1).
//
// ORDER IS STILL LOAD-BEARING AND IT IS STILL THE SAME ORDER: `Serve` runs the cached local half FIRST, so
// the artefact this appliance is talking about is established on disk before the engine is asked anything
// about it, and a store that fails step (2) never causes an outbound call at all. What changed is only
// that this half is no longer answered from a cache bought for the other one.
//
// WHAT IT ESTABLISHES IS BOUNDED AND THE BOUND IS THE POINT: the engine's answer is its own report of a
// manifest NAME, not a fact about the bytes it will generate from. See `router.Session.AttestedTier` —
// this call is why the appliance refuses a DIVERGENT peer, and its depth is why the appliance does not
// claim T1 on an agreeing one.
//
// THE EXPECTED IDENTITY IS SHAPE-DEPENDENT (24CODE-P67, `gates/artefact-manifest-wrap` AMW-1/AMW-2/AMW-3).
// Ollama >= 0.40 writes an additional manifest layer wrapping the original registry manifest, and
// `/api/tags` reports THAT layer's own digest for the tag instead of the manifest file's hash. So the
// comparand is the wrapped layer's digest when the on-disk manifest names one, and the manifest-file pin
// otherwise — never both accepted at once (AMW-2: that would admit any digest once a wrapped layer
// exists, which defeats this check for every artefact pulled under the new shape rather than repairing it
// for them).
func (b *ArtefactBinding) EstablishAtEngine(name, pinnedDigest string) error {
	held, err := b.heldByEngine(name)
	if err != nil {
		return err
	}

	// pinnedDigest is bare lowercase hex — `provision-loadout.sh`'s `hexdigest()` — and by the time this
	// line runs `VerifyOnDisk` has compared it byte-for-byte against the manifest file's own sha256, so it
	// IS the identity of the bytes on disk. That ordering is `router.Serve`'s and is stated there; it is not
	// re-asserted here, because the two halves no longer share a call frame and a comment claiming a
	// neighbour it does not have is the shape this file already struck once.
	wrapped, wrappedOK, err := b.store.WrappedManifestLayerDigest(name)
	if err != nil {
		return err
	}
	expected := pinnedDigest
	if wrappedOK {
		expected = wrapped
	}

	// heldByEngine normalises the engine's answer into the same form. Bare hex to bare hex, no
	// normalise-to-accept-both (`23STORE-F4`'s law, one object along).
	if held != expected {
		wrapNote := ""
		if wrappedOK {
			wrapNote = fmt.Sprintf(" — the on-disk manifest wraps an Ollama >= 0.40 registry-manifest layer "+
				"whose own digest, %s, is what the engine is expected to report under that shape, not the "+
				"manifest file's hash", wrapped)
		}
		return fmt.Errorf("inference: the artefact this appliance VERIFIED is not the artefact the engine "+
			"ANSWERS with. Tag %q resolves in the store at %s to manifest sha256 %s, which is what the signed "+
			"loadout pins and what §2.3 hash-verified%s; the engine at %s reports it holds %s under that same "+
			"tag. Refusing before the first token: the tier is bound to the weights, not to the name "+
			"(docs/00 §3, docs/01 §2.3, 24LOADOUT-P4, 24CODE-P67)",
			name, b.store.root, pinnedDigest, wrapNote, b.root, held)
	}
	return nil
}

// sameTag reports whether two Ollama tags name the same model, comparing them STRUCTURALLY — through
// parseTag, the store's own single tag→path derivation — rather than as strings.
//
// IT IS A STRING COMPARISON THAT WOULD HAVE REFUSED A PERFECTLY GOOD BOX, AND THAT IS MEASURED. `parseTag`
// defaults a colon-less tag to `:latest` (matching `ollama run name`), so a loadout entry whose
// `ollama_tag` is `nomic-embed-text` resolves on disk to `manifests/registry.ollama.ai/library/
// nomic-embed-text/latest` and hash-verifies perfectly. The ENGINE always spells the version out. Measured
// against the resident engine, 2026-08-02 — every one of the seven artefacts on this box is reported with
// an explicit version, and the one pulled without a version reads back as `nomic-embed-text:latest`:
//
//	name=olmo3-instruct:7b   name=nomic-embed-text:latest   name=llama-guard3:1b   …
//
// So `m.Name != tag` would have found NO entry for a tag the store had just verified, and this appliance
// would have refused to serve, fail-closed and loud, on a correct configuration — with `gates/artefact-
// binding` green throughout, because its fixture plants and asks for the same fully-spelt tag on both
// sides. The two ends must default the tag the SAME WAY, and the way to be sure of that is to use the
// store's own parse rather than to write a second one here. Registry and namespace defaulting comes free
// with it, which matters for a `hf.co/…` tag where one side omits what the other supplies.
func sameTag(a, b string) bool {
	ar, an, am, av := parseTag(a)
	br, bn, bm, bv := parseTag(b)
	return ar == br && an == bn && am == bm && av == bv
}

// SameTag is sameTag, exported for callers outside this package (cmd/scd's posture probes) that need the
// identical colon-defaults-to-`:latest` structural comparison against a served /api/tags entry, without
// re-deriving a second tag parser that could drift from this one (24RETR-P30).
func SameTag(a, b string) bool {
	return sameTag(a, b)
}

// tagsDocument is the subset of Ollama's `/api/tags` this appliance reads. `digest` is the sha256 of the
// model's MANIFEST FILE — the same artefact identity `provision-loadout.sh` pins and `OllamaStore.Resolve`
// computes — which is why the two ends can be compared at all without either side being taught a new
// vocabulary. `model` and `name` are both read because Ollama populates both and a client that keyed on one
// would be asserting a field's presence rather than the property.
type tagsDocument struct {
	Models []struct {
		Name   string `json:"name"`
		Model  string `json:"model"`
		Digest string `json:"digest"`
	} `json:"models"`
}

// heldByEngine asks the engine what it holds under tag and returns the bare lowercase hex of its manifest
// digest.
//
// IT ASKS `/api/tags` AND NOT `/api/show`. `/api/tags` is the documented surface that carries a per-model
// `digest`, and it is the one `gates/artefact-binding/CONTRACT.md` §2 names as the mechanism that already
// exists. `/api/show` is not documented to carry a top-level digest, and a mechanism that works against a
// gate's fixture and not against a real engine is not a mechanism.
//
// AND THAT THE TWO ENDS SPEAK THE SAME IDENTITY IS MEASURED AGAINST THE VENDOR, NOT REASONED FROM THE
// DOCUMENTATION. The whole fix rests on `/api/tags`.digest being the sha256 of the MANIFEST FILE — the same
// value `provision-loadout.sh`'s `hexdigest()` pins and `OllamaStore.Resolve` computes. If it were anything
// else, this appliance would refuse to serve on every perfectly good box and `gates/artefact-binding` would
// still be green, because its fixture engine is told what to say. So it was measured, 2026-08-02, against
// the resident engine (ollama 0.31.1) over every artefact on the box, comparing the engine's reported digest
// to `sha256(manifest file bytes)` computed independently:
//
//	olmo3-instruct:7b  olmo3-think:32b  olmo-3:32b-think  nomic-embed-text:latest
//	llama-guard3:1b    qwen3.5:35b-a3b-coding-nvfp4       qwen3:14b
//	                                          SAME=7  DIFFERENT=0  MANIFEST-MISSING=0
//
// Two of those are this appliance's own reasoning and guard models. The vendor emits it BARE (no `sha256:`
// prefix); the prefix is tolerated below anyway, because tolerating a form nobody currently emits is cheap
// and being wrong about it is a box that will not serve. This is a LIVE property of a component this tree
// does not author, so it is a measurement with a date on it and not a guarantee — `H-b59-3`.
//
// NO BYTE THE ENGINE SENT IS RENDERED INTO AN ERROR (`24SPILL-P9`/`P11`, `gates/remote-host` `G-RH-b`/`d`).
// Every failure below composes product-fixed prose plus the endpoint — configuration, identical on a blank
// box, outside `core/opaque`'s perimeter by that package's own definition — and hands the host's own bytes
// to `hostFailure`, which withholds them behind a keyed handle for every renderer, including the SSE
// `err.Error()` at `verbs.go:207`.
//
// THE ONE HOST-CHOSEN VALUE THIS FUNCTION EVER RETURNS IS A 64-CHARACTER LOWERCASE HEX STRING, and that
// restriction is the perimeter STATED BY ITS SAFE SIDE (r52). The digest is read out of the host's reply
// and the caller renders it into an operator-facing refusal, so a host that answered with prose — or with
// four kilobytes of hex — would be choosing bytes on this appliance's error channel. A fixed-width,
// fixed-alphabet field is not a channel. Anything else is withheld and named as malformed.
func (b *ArtefactBinding) heldByEngine(tag string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, b.root+"/api/tags", nil)
	if err != nil {
		return "", fmt.Errorf("inference: building the artefact-binding request to the engine at %s: %w", b.root, err)
	}
	resp, err := b.client.Do(req) // netaudit-allow: core-inherited Ollama engine client (docs/CORE-IMPORT.md L1); cmd/braind never calls this path, only ResolveLoadoutPath/LoadASRArtifact/LoadDetectArtifacts
	if err != nil {
		return "", hostFailure(fmt.Sprintf("the engine at %s could not be asked which artefacts it holds, so "+
			"the appliance cannot establish that the artefact it verified is the artefact that would answer, "+
			"and it refuses to serve (fail closed; 24LOADOUT-P4)", b.root), []byte(err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, apiTagsMax))
	if resp.StatusCode != http.StatusOK {
		return "", hostFailure(fmt.Sprintf("the engine at %s answered HTTP %d when asked which artefacts it "+
			"holds, so the artefact binding cannot be established and the appliance refuses to serve "+
			"(fail closed; 24LOADOUT-P4)", b.root, resp.StatusCode), raw)
	}

	var doc tagsDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", hostFailure(fmt.Sprintf("the engine at %s did not answer the artefact-binding question in "+
			"the JSON this layer asked for, so the appliance refuses to serve (fail closed; 24LOADOUT-P4)",
			b.root), raw)
	}

	for _, m := range doc.Models {
		if !sameTag(m.Name, tag) && !sameTag(m.Model, tag) {
			continue
		}
		digest := strings.ToLower(strings.TrimSpace(m.Digest))
		digest = strings.TrimPrefix(digest, "sha256:")
		if len(digest) != 64 || !isHex(digest) {
			return "", hostFailure(fmt.Sprintf("the engine at %s named an artefact for %q whose digest is not "+
				"a sha256, so there is nothing to bind the verified artefact to and the appliance refuses to "+
				"serve (fail closed; 24LOADOUT-P4)", b.root, tag), []byte(m.Digest))
		}
		return digest, nil
	}
	// NOT a host-bytes failure: what is reported is this appliance's own tag and endpoint, and the fact of
	// an absence. Nothing the host sent is in it.
	return "", fmt.Errorf("inference: the engine at %s does not hold %q at all, so the artefact this "+
		"appliance verified in the store at %s cannot be the artefact that answers; refusing to serve "+
		"(fail closed; 24LOADOUT-P4)", b.root, tag, b.store.root)
}
