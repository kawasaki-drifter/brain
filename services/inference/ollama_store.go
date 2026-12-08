// Package inference is the production model boundary: the LIVE Ollama ModelProvider (docs/08 §2,
// docs/02 L1.3) and the on-disk resolver that binds an Ollama tag to the WEIGHTS-LAYER BLOB the router
// hash-verifies (docs/01 §2.3). It is the counterpart to the //go:build gate fixture provider — the
// real engine that drives real weights — and its conformance gate is LIVE (gates/L1.3, //go:build
// livegate). Nothing here re-verifies a blob: router.Serve already did (§2.3) and refused otherwise.
package inference

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"brain/core/artefact"
)

// OllamaStore resolves an Ollama tag to its artefact — the manifest and every blob it names (§2.3,
// DECISION 2026-07-23) — reading the real content-addressed store under root (default
// ~/.ollama/models). It supplies the router's two injected seams (router.New): Available (does the
// tag's manifest parse and is every named blob present?) and Open (a reader over the manifest bytes,
// the artefact's identity — the Merkle root over every blob digest — which the router hashes against
// the attested manifest digest). So this type is where "the tag can lie; the artefact cannot" becomes
// filesystem reality: an `ollama cp` rewrites the manifest, its bytes change, and Serve's hash breaks.
// There is ONE resolution path (loadManifest) with no branch on engine or mediaType — a GGUF artefact
// (one image.model layer) and an MLX/NVFP4 artefact (many image.tensor shards, no image.model) are the
// same rule, so whatever is Available is Openable (23STORE-F1 F2).
type OllamaStore struct {
	root string // ~/.ollama/models, or an override (tests, non-default OLLAMA_MODELS)
}

// ResolveStoreRoot is THE derivation of the appliance's model store root, and it is exported so there can
// be exactly ONE of it (OPEN-FINDINGS 24LOADOUT-P4 AB-3, gates/artefact-binding).
//
// It was inline in NewOllamaStore, which the shipped composition calls TWICE — verbs_prod.go and
// compute_prod.go — so the environment was read independently by each half of the appliance and NEITHER
// read was recorded anywhere an operator could see. AB-3's complaint is the disclosure; the fact that a
// caller could not obtain the root WITHOUT constructing a store is what made the disclosure awkward to
// write, and that is what this function fixes. cmd/scd now resolves once, LOGS it, and hands the resolved
// root to both stores — endpoint.go's shape ("THERE IS ONE RESOLUTION AND EVERY HALF OBEYS IT") applied to
// the store half, which is the argument gates/artefact-binding/CONTRACT.md §2 AB-3 makes in its own words.
//
// THE DERIVATION IS UNCHANGED, BYTE FOR BYTE, and deliberately so: $OLLAMA_MODELS if it is set to anything
// non-empty, else ~/.ollama/models, else a fail-closed error. Ollama's own variable, Ollama's own default.
// This is a MOVE, not a re-decision — a fix that tightened the derivation while relocating it would be two
// changes wearing one commit, and the operator whose models live on an external volume is precisely the
// person AB-3 exists for.
func ResolveStoreRoot() (string, error) {
	if root := os.Getenv("OLLAMA_MODELS"); root != "" {
		return root, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("inference: cannot locate ~/.ollama/models: %w", err)
	}
	return filepath.Join(home, ".ollama", "models"), nil
}

// NewOllamaStore roots the store at models. An empty models resolves through ResolveStoreRoot above —
// $OLLAMA_MODELS, else ~/.ollama/models (Ollama's default). It never creates the directory — it reads an
// already-populated store the operator provisioned; an absent store surfaces as Available==false, not a
// fabricated blob.
//
// The shipped composition now passes a NON-empty root (cmd/scd/store.go), so the empty case is the
// hermetic-test and third-party shape rather than the field one. It is kept, and kept identical, because
// removing it would change every caller in the tree for no property.
func NewOllamaStore(models string) (*OllamaStore, error) {
	root := models
	if root == "" {
		resolved, err := ResolveStoreRoot()
		if err != nil {
			return nil, err
		}
		root = resolved
	}
	return &OllamaStore{root: root}, nil
}

// ollamaManifest is the subset of an Ollama manifest we read: the config blob and the layer list.
// Each entry carries a mediaType and a content-addressed digest (`sha256:<hex>`). Under §2.3 the
// artefact is the manifest and EVERY blob it names — its config blob and every layers[] entry — so
// this struct reads both, format-agnostic (nothing branches on which mediaType "counts").
type ollamaManifest struct {
	Config struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
	} `json:"config"`
	Layers []struct {
		MediaType string `json:"mediaType"`
		Digest    string `json:"digest"`
	} `json:"layers"`
}

// wrappedManifestLayerMediaType is the layer Ollama >= 0.40 writes in addition to the weights/config
// blobs: the original registry manifest, wrapped as an ordinary content-addressed layer (24CODE-P67,
// `gates/artefact-manifest-wrap` AMW-1). `/api/tags` reports THIS layer's own digest for the tag under
// that engine version, not the manifest FILE's hash — see artefact_binding.go EstablishAtEngine, the
// one place that distinction matters.
const wrappedManifestLayerMediaType = "application/vnd.docker.distribution.manifest.v2+json"

// LoadoutPin (23STORE-F5) is the operator's ATTESTATION of an artefact's identity: the bare
// lowercase-hex sha256 of the manifest file, exactly as scripts/provision-loadout.sh emits
// (hexdigest()) and router.Serve compares (Entry.Digest). It is the ONLY thing VerifyArtefact
// checks the on-disk artefact against.
type LoadoutPin string

// ManifestDigest (23STORE-F5) is the identity Resolve COMPUTES from the on-disk manifest bytes:
// "sha256:"+hex, Ollama's native prefixed form — a resolved FACT, not an attestation. It is a
// DISTINCT type from LoadoutPin: the two are byte-different formats (prefixed vs bare) produced by
// different parties (the store vs the operator), so passing a ManifestDigest where a LoadoutPin is
// wanted — VerifyArtefact(tag, Resolve(tag).ManifestDigest) — is 23STORE-F4/F5 and, with these
// types, a COMPILE ERROR (G-STOREj) rather than a fail-closed-on-everything runtime bug.
type ManifestDigest string

// Artefact is the resolved identity of a model in the Ollama store. docs/01 §2.3 (DECISION
// 2026-07-23): the artefact is the MANIFEST and every blob it names — GGUF's single image.model
// layer is the degenerate one-layer case of the same rule.
type Artefact struct {
	// ManifestDigest is "sha256:<hex>" of the manifest FILE's raw bytes — the Merkle root the
	// loadout pins (it transitively commits to the complete layer-digest list).
	ManifestDigest ManifestDigest
	// Blobs is the COMPLETE content-addressed set the manifest references: its config blob and
	// EVERY layers[] entry. One image.model layer (GGUF) yields one weights blob; hundreds of
	// image.tensor layers (MLX/NVFP4) yield hundreds. The set is just longer; nothing branches.
	Blobs []BlobRef
}

// BlobRef names one content-addressed blob the manifest references. Digest is the frozen field the
// gate reads.
type BlobRef struct {
	Digest string // "sha256:<hex>" the manifest states for this blob
}

// derivedDir returns the appliance's own derivation `<root>/<name>` — "blobs" or "manifests", the only
// two children of the store root this file derives — and asks the kernel WHAT IS AT THAT NAME at the
// moment of use (OPEN-FINDINGS 24SEC-6 + 24SEC-7, MED, prover passes 59 and 60; gates/STORE G-STOREp).
//
// THE DEFECT, ONE SENTENCE: O_NOFOLLOW and Lstat bind the FINAL COMPONENT. Every directory above it is
// re-resolved by the kernel at each open(2), and both derivations below re-built their string on every
// call and pinned nothing — so replacing an appliance-DERIVED directory with a symlink relocated the
// whole derivation at once, WITH ORDINARY REGULAR FILES AND DIRECTORIES THROUGHOUT. Measured over the
// real store at the shipped entry points: `<root>/manifests` replaced gave Available==true, Resolve
// returning the out-of-root file's own sha256 as this artefact's IDENTITY, Open handing back its bytes
// through the seam router.NewVerifying is wired with, and VerifyArtefact returning nil against its pin;
// `<root>/blobs` replaced gave Available==true, VerifyArtefact==nil over out-of-root blobs, and a
// mismatched digest produced a refusal DISCLOSING the out-of-root file's sha256. Nothing on either
// route was a link at a component the appliance opened, so every check 24SEC-1/-2/-3/-5 installed was
// SATISFIED rather than evaded, and none of them could observe it.
//
// WHERE THE LINE IS DRAWN, AND IT IS THE REVIEWER'S CALL (gates/STORE/CONTRACT.md, G-STOREp's header,
// builder hole H-r27-3, decided by building all four candidate shapes): everything AT and ABOVE
// `<root>` is the OPERATOR'S OWN CONFIGURATION and keeps working — an operator keeping models on a
// second disk points the root at that disk, and both shapes of that (a symlinked ancestor, and the root
// ITSELF a symlink) are admitted. Everything the appliance DERIVES below the root is not the operator's
// to redirect. That is G-STG-v's line one unit over, unchanged.
//
// ASKED AT EVERY USE, NOT PINNED AT CONSTRUCTION. cmd/scd/verbs_prod.go and compute_prod.go both call
// NewOllamaStore("") at BOOT on a possibly-unprovisioned box and log.Fatalf on an error — under launchd
// KeepAlive that is a crash loop, not a degraded appliance — so a pin taken at construction either
// fails the box closed at boot or silently degrades to lazy resolution. And validating once then
// re-deriving the STRING is check-then-use over a NAME, which is the window rather than the fix. Hence:
// no state on the struct, one question per derivation, asked when the derivation happens.
//
// ABSENCE IS TOLERATED AND A NON-DIRECTORY IS REFUSED, deliberately. Lstat does not follow, so a
// symlink here IS a symlink — dangling or not — and is refused; a regular file, a fifo or a device at
// this name is refused for the same reason O_DIRECTORY is not decoration one unit over. But ENOENT
// means there is NO ENTRY AT ALL, so there is nothing to be redirected through and every path beneath
// it fails at the open regardless: turning that into a refusal here would change no outcome and would
// wedge the unprovisioned-boot shape above, which is exactly the flow that populates these directories
// after superd is already running. "I could not tell" (any other Lstat error) is NEVER "it is fine".
//
// WHAT IT DOES NOT CLOSE, recorded rather than implied away: the window between this Lstat and the open
// below it. The relocation both rows measured is closed — the answer is about what the appliance's own
// derivation names when it is used — but a swap landing INSIDE that window is not, and closing that
// means resolving the final components THROUGH a held descriptor (obligation 17's shape,
// services/knowledge/staging_links_unix.go). G-STOREp's swap arm is disjunctive for exactly this
// reason. And this says NOTHING about the four components below `<root>/manifests`: parseTag lets the
// TAG supply registry/namespace/name, so those are operator-supplied names, and the gate asserts
// neither direction about them (H-r27-4).
func (s *OllamaStore) derivedDir(name string) (string, error) {
	dir := filepath.Join(s.root, name)
	fi, err := os.Lstat(dir)
	switch {
	case os.IsNotExist(err):
		return dir, nil
	case err != nil:
		return "", fmt.Errorf("inference: cannot establish what the store's %s directory is: %w", name, err)
	case !fi.IsDir():
		return "", fmt.Errorf("inference: the store's %s directory is not an ordinary directory (it is %s) — the appliance derives that name from the root it was pointed at, so it is not the operator's to redirect", name, fi.Mode().Type())
	}
	return dir, nil
}

// blobPath maps a content-addressed digest ("sha256:<hex>") to its on-disk file
// (blobs/sha256-<hex>). It is the single place `:` → `-` happens.
//
// It fails closed on a digest that would derive a path outside the store's blob directory (24SEC-2,
// 2026-07-31). 24SEC-1 hardened the TAG→path derivation in manifestPath and this one, a function
// over, inherited neither of its guards — and the digest it joins comes from the manifest FILE's
// JSON, data the appliance READS rather than a value it derived. MEASURED at the parent commit: a
// manifest naming layer digest `sha256:../../../../OUTSIDE/operator-secret.txt` made Available stat,
// and verifyBlob open, read and hash, a file outside the root — and print that file's sha256 into an
// operator-facing refusal. A read primitive plus a content oracle (G-STOREk).
//
// This is the second of the two defence-in-depth guards; validateDigest at the loadManifest source is
// the first, and it is the one that is REACHED today — a digest that satisfies the shape rule derives
// a name with no separator and no dot, so it cannot leave this directory. This guard is what keeps
// containment true if that shape rule is ever widened for a new digest format, which is precisely the
// coupling 24SEC-1's own containment check exists to break at the sibling site. Returning the error
// rather than checking at each call site keeps ONE home for the derivation: every caller inherits it.
func (s *OllamaStore) blobPath(digest string) (string, error) {
	blobsDir, err := s.derivedDir("blobs")
	if err != nil {
		return "", err
	}
	path := filepath.Join(blobsDir, strings.Replace(digest, ":", "-", 1))
	if !strings.HasPrefix(path, blobsDir+string(os.PathSeparator)) {
		return "", fmt.Errorf("inference: refusing blob digest %q: derived path %q escapes the store's blob directory %q", digest, path, blobsDir)
	}
	return path, nil
}

// statBlob answers ONE question — what OBJECT is at this blob's content-addressed name? — and refuses when
// the answer is "a name for something else" (24SEC-3, G-STOREn, prover pass 58).
//
// blobPath above is the derivation and it was never the defect: 24SEC-2 made the derived name provably
// spotless, and a symlink planted at blobs/sha256-<64 hex> satisfies every rule that round installed. The
// defect was that containment survived CONSTRUCTION and not RESOLUTION — os.Stat follows a link, so the
// per-routing-decision presence check became an existence-and-size oracle over any path the link reached.
// os.Lstat is the same syscall asked without that credulity, and requiring a REGULAR entry is what turns
// its answer into the property: the directory entry at this name must itself be the blob.
//
// IT IS A STAT AND NOT AN OPEN, DELIBERATELY. Available is frozen as presence-and-parse, consulted on every
// routing decision over an artefact that may name hundreds of shards; opening each one to learn what it is
// would answer a question nobody asked at a cost §2.3 refuses. verifyBlob, which DOES open, asks the same
// question its own way (O_NOFOLLOW, decided by the kernel at its own open) rather than trusting this one —
// two acts, two syscalls, neither asking twice about a name it already has an answer for.
//
// A HARD LINK IS ADMITTED, and that is a decision. A hard link at a blob name IS an object in this
// directory — it has a directory entry here — so it does not fail the property this function enforces, and
// it reads as a regular file to Lstat exactly as it does to the open below. Closing it is a different
// question (st_nlink, ownership) belonging to a row that does not exist yet.
func (s *OllamaStore) statBlob(digest string) (os.FileInfo, error) {
	path, err := s.blobPath(digest)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("inference: named blob %s at %s is not a regular file: a content-addressed name must BE the blob, not point at one", digest, path)
	}
	return info, nil
}

// validateDigest rejects a manifest-named blob digest that is not a content address (24SEC-2). A
// content address is `<algorithm>:<hex>`: a non-empty algorithm of ASCII alphanumerics, then a
// non-empty run of hex digits. A path fragment, an absolute path, a bare relative path with no
// algorithm at all, a non-hex body and an empty body are none of them a digest, and each is a value
// the derivation would otherwise join onto the blobs directory.
//
// IT ASSERTS NO LENGTH, NO CASE AND NO ALGORITHM NAME, deliberately. Those are strictness questions
// the measured finding does not require, and G-STOREl was written not to freeze them (its header
// records the same restraint on the gate side). The restraint is also load-bearing rather than
// cosmetic: gates/bounded-read plants a real manifest naming `sha256:aa`, so a 64-character rule here
// would fail a frozen gate in another unit over a property no finding asked for.
func validateDigest(digest string) error {
	algorithm, digits, hasAlgorithm := strings.Cut(digest, ":")
	switch {
	case !hasAlgorithm:
		return fmt.Errorf("named blob digest %q is not a content address: no %q separating an algorithm from its hex", digest, ":")
	case algorithm == "":
		return fmt.Errorf("named blob digest %q is not a content address: empty algorithm", digest)
	case !isAlphanumeric(algorithm):
		return fmt.Errorf("named blob digest %q is not a content address: algorithm %q is not a plain name", digest, algorithm)
	case digits == "":
		return fmt.Errorf("named blob digest %q is not a content address: empty hex — it addresses no content", digest)
	case !isHex(digits):
		return fmt.Errorf("named blob digest %q is not a content address: %q is not hex", digest, digits)
	}
	return nil
}

// isAlphanumeric reports whether s is a non-empty run of ASCII letters and digits — no separator, no
// dot, no NUL, nothing that survives into a path element with meaning.
func isAlphanumeric(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return s != ""
}

// isHex reports whether s is a non-empty run of hex digits, either case.
func isHex(s string) bool {
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return s != ""
}

// loadManifest reads the tag's manifest file and returns its raw bytes and the COMPLETE set of
// blobs it names (config, if present, then every layer), in manifest order. It fails closed on a
// missing manifest, an unparseable manifest, OR a manifest that names ZERO blobs — the three
// states docs/04 #6 forbids reading as "available". The zero-blob case is a partial/weightless
// artefact (an interrupted provisioning write, or json.Unmarshal's silent zero-value over a schema
// drift): valid JSON, no error, but nothing to load. A loadable artefact names at least one blob;
// this is format-agnostic (it does NOT ask which layer is "the weights" — that would reintroduce
// the mediaType branch 23STORE-F1 exists to kill). No branch on engine or mediaType decides which
// blobs count: every named blob is in the set.
//
// wrappedDigest is the bare lowercase hex digest of the ONE layer, if any, whose mediaType is
// wrappedManifestLayerMediaType — "" when the manifest names none (24CODE-P67). It is read out of
// the same parse pass rather than a second file read, keeping loadManifest the single resolution
// path 23STORE-F1 names; the wrapped layer is still an ordinary entry in blobs too (OllamaStore has
// no mediaType branch for verification — it is verified exactly like any other layer).
func (s *OllamaStore) loadManifest(tag string) (raw []byte, blobs []BlobRef, wrappedDigest string, err error) {
	path, err := s.manifestPath(tag)
	if err != nil {
		return nil, nil, "", err
	}
	// BOUNDED BEFORE IT IS ATTEMPTED (OPEN-FINDINGS 24COST-P2, gates/bounded-read/CONTRACT.md §1 site 3).
	// MEASURED by the prover: `PANIC: makeslice: cap out of range` over a manifest of 1 PiB apparent size and
	// one allocated block. Containment to the store root — which manifestPath does establish, 24SEC-1 — says
	// where the artefact may be; it says nothing about what reading it costs, and those are different
	// questions asked of the same path.
	//
	// AND NO-FOLLOW, WHICH IS A THIRD QUESTION ABOUT THE SAME PATH (OPEN-FINDINGS 24SEC-5, MED, prover pass
	// 59; gates/STORE G-STOREo; gates/bounded-read/CONTRACT.md §6 BR-9). manifestPath's Clean+HasPrefix
	// judges the NAME; open(2) resolves the OBJECT. This name the APPLIANCE derived —
	// manifests/<registry>/<namespace>/<name>/<version>, with registry and namespace defaulted by parseTag
	// itself — so a symlink at it is a claim no producer made, and following it was measured to read an
	// arbitrary out-of-root file as this artefact's IDENTITY: Available true, Resolve returning the outside
	// file's own sha256, Open handing back its bytes through the seam router.NewVerifying is wired with, and
	// VerifyArtefact returning nil against its pin. 24SEC-3 taught THIS FILE'S OTHER derivation (blobPath →
	// statBlob/verifyBlob) to ask the kernel this at its own open; the criterion in OpenRegularNoFollow's
	// doc comment selected this site too, and the fix did not visit it.
	//
	// The bound is unchanged and shared — ReadWholeNoFollow is a second ENTRY POINT and not a second home,
	// so there is no copy of the bound arithmetic here. ReadWhole itself still follows links, for the
	// operator-named artefacts on the boot path that BR-9 keeps that way.
	raw, err = artefact.ReadWholeNoFollow(path, artefact.ControlFileMax)
	if err != nil {
		return nil, nil, "", fmt.Errorf("inference: no Ollama manifest for %q (looked in %s): %w", tag, path, err)
	}
	var m ollamaManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, nil, "", fmt.Errorf("inference: Ollama manifest for %q is not JSON: %w", tag, err)
	}
	if m.Config.Digest != "" {
		if err := validateDigest(m.Config.Digest); err != nil {
			return nil, nil, "", fmt.Errorf("inference: Ollama manifest for %q: %w", tag, err)
		}
		blobs = append(blobs, BlobRef{Digest: m.Config.Digest})
	}
	for _, l := range m.Layers {
		if err := validateDigest(l.Digest); err != nil {
			return nil, nil, "", fmt.Errorf("inference: Ollama manifest for %q: %w", tag, err)
		}
		blobs = append(blobs, BlobRef{Digest: l.Digest})
		if l.MediaType == wrappedManifestLayerMediaType {
			wrappedDigest = strings.ToLower(strings.TrimPrefix(l.Digest, "sha256:"))
		}
	}
	if len(blobs) == 0 {
		return nil, nil, "", fmt.Errorf("inference: Ollama manifest for %q names zero blobs — a partial/weightless artefact, not loadable (docs/04 #6)", tag)
	}
	return raw, blobs, wrappedDigest, nil
}

// Resolve returns the artefact identity for a tag. CHEAP: it parses the manifest and records the
// blobs it names, and hashes the MANIFEST bytes for the pinned identity — it does NOT hash blob
// contents (that is VerifyArtefact, a load-time act). Fails closed if the manifest is absent or
// unparseable.
func (s *OllamaStore) Resolve(tag string) (Artefact, error) {
	raw, blobs, _, err := s.loadManifest(tag)
	if err != nil {
		return Artefact{}, err
	}
	return Artefact{ManifestDigest: ManifestDigest("sha256:" + hashBytes(raw)), Blobs: blobs}, nil
}

// WrappedManifestLayerDigest returns the bare lowercase hex digest of the tag's wrapped
// registry-manifest layer (wrappedManifestLayerMediaType), and ok=true, when the manifest names one;
// ok=false when it does not (the shape every rostered model is pulled under today). This is
// `services/inference`'s own half of 24CODE-P67: the identity a >= 0.40 engine reports for the tag is
// this layer's digest, not the manifest file's hash, so EstablishAtEngine asks for it by tag rather
// than assuming the old shape unconditionally.
func (s *OllamaStore) WrappedManifestLayerDigest(tag string) (digest string, ok bool, err error) {
	_, _, wrapped, err := s.loadManifest(tag)
	if err != nil {
		return "", false, err
	}
	return wrapped, wrapped != "", nil
}

// VerifyArtefact is the LOAD-TIME act (docs/01 §2.3 — "verification is a load-time act, never an
// availability act"). It returns nil iff BOTH hold, and an error (fail closed) otherwise:
//
//	(1) the manifest FILE's bytes hash to pinnedManifestDigest, AND
//	(2) every blob the manifest names is present AND hashes to the digest the manifest states.
//
// ONE path: GGUF's single model layer is the degenerate case of "every named blob"; there is no
// branch on engine or format that decides WHETHER, or WHICH blobs, to verify.
func (s *OllamaStore) VerifyArtefact(tag string, pin LoadoutPin) error {
	raw, blobs, _, err := s.loadManifest(tag)
	if err != nil {
		return err
	}
	// The loadout pin is bare lowercase hex (provision-loadout.sh's hexdigest(), the same form
	// router.Serve compares against Entry.Digest). Compare bare hex to bare hex — do NOT prepend
	// "sha256:" and do NOT normalise-to-accept-both (gates/STORE/CONTRACT.md, 23STORE-F4). The pin
	// is a LoadoutPin (23STORE-F5) — a distinct type from Resolve().ManifestDigest so the natural
	// mis-wire will not compile — converted to string only for the bare-hex comparison here.
	if got := hashBytes(raw); got != string(pin) {
		return fmt.Errorf("inference: manifest identity for %q is %s, loadout pinned %s — not the pinned artefact", tag, got, string(pin))
	}
	for _, b := range blobs {
		if err := s.verifyBlob(b.Digest); err != nil {
			return fmt.Errorf("inference: artefact %q: %w", tag, err)
		}
	}
	return nil
}

// verifyBlob checks one named blob is present on disk AND that its bytes hash to the digest the
// manifest states. A missing blob and a content mismatch are both fail-closed errors.
//
// THE ENTRY TYPE IS DECIDED BEFORE THE HASH, AND THIS FUNCTION IS WHY THAT DECISION IS NOT INSIDE
// ReadWhole (OPEN-FINDINGS 24COST-P7, HIGH, prover pass 47; gates/bounded-read/CONTRACT.md §5 BR-7).
// It used to be a bare os.Open, which is O_RDONLY with no O_NONBLOCK: open(2) on a fifo waits for a
// peer, so a blob planted as a named pipe hung the LOAD PATH — MEASURED three times independently,
// by the builder, then the prover, then G-BR-h, all of them "DID NOT RETURN". `24COST-P4` had already
// closed exactly this at core/artefact.ReadWhole one round earlier, and this site did not inherit it
// for a reason that is the finding rather than an oversight: BR-1's class was whole-FILE reads, a
// streaming digest read is not one, so the site was invisible to a grep for the class AND ineligible
// for the class's own fix — a 21 GB NVFP4 shard must never be buffered, and buffering is all
// ReadWhole does. **The precondition is separable from the buffering strategy**, so it now lives
// alone in core/artefact and this function takes it and streams.
//
// AND IT OPENS THE OBJECT, NOT THE NAME (24SEC-3, G-STOREn). The no-follow entry point is the second half
// of the same sentence: a blob's name is derived from its own bytes, so a symbolic link at that name is a
// claim the store never made, and following one made this function open, read, hash and then PRINT the
// digest of a file outside the root into the refusal below. That refusal is fail-closed and it was still a
// content oracle — 24SEC-2's own finding by a route its fix did not narrow, because Clean+HasPrefix judges
// the NAME one function up while open(2) resolves the OBJECT here. It is asked of the kernel at the open,
// never by an lstat above it: a name checked and then opened is two questions about possibly two objects
// (24STAGE-P6, 24STAGE-P9), which is the defect one unit over, not a fix for this one.
//
// AND THE REFUSAL IS A DECISION, NOT A READ. A fifo WITH a writer opens fine even under O_NONBLOCK,
// and io.Copy over one never reaches EOF while the writer lives — so an entry-type check that ran
// after the first byte moved would still hang, and one that merely produced SOME error would be the
// vacuity G-BR-f was measured to have. OpenRegular fstats the descriptor and consumes nothing, which
// is what G-BR-i asserts by counting the bytes still in the pipe afterwards.
func (s *OllamaStore) verifyBlob(digest string) error {
	// The derivation is refused BEFORE the open, which is the whole of 24SEC-2's content-oracle half:
	// a store that fails closed only after opening, reading and hashing the file has already read it,
	// and its refusal can carry that file's digest to the operator.
	path, err := s.blobPath(digest)
	if err != nil {
		return err
	}
	f, _, err := artefact.OpenRegularNoFollow(path)
	if err != nil {
		return fmt.Errorf("named blob %s cannot be hashed: %w", digest, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("named blob %s unreadable: %w", digest, err)
	}
	if got := "sha256:" + hex.EncodeToString(h.Sum(nil)); got != digest {
		return fmt.Errorf("named blob content mismatch: file hashes to %s, manifest states %s", got, digest)
	}
	return nil
}

// hashBytes is the sha256 hex of b, without the "sha256:" prefix.
func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// manifestPath maps an Ollama tag to its manifest file. A tag is `[registry/][namespace/]name:tag`;
// Ollama defaults the registry to registry.ollama.ai and the namespace to library, and stores the
// manifest at manifests/<registry>/<namespace>/<name>/<tag>. A tag with no colon defaults to :latest,
// matching `ollama run name`.
//
// It fails closed on a tag that would escape the store root (24SEC-1, 2026-07-24). parseTag is a pure
// string split with no ".." rejection, and filepath.Join cleans traversal AFTER the segments resolve,
// so a tag like "../../../../etc/hosts" would otherwise map to /etc/hosts. Two independent guards,
// defence in depth: validateTag rejects a traversal/separator/NUL/leading-slash segment at the
// boundary, and the containment check confirms the built path is still under the store root — so
// confinement does not depend on every future caller validating the tag first. This is the single
// tag→filesystem-path derivation; every public method (Available/Open/Resolve/VerifyArtefact) reaches
// it through loadManifest, so guarding here closes the primitive for all of them.
func (s *OllamaStore) manifestPath(tag string) (string, error) {
	if err := validateTag(tag); err != nil {
		return "", fmt.Errorf("inference: refusing tag %q: %w", tag, err)
	}
	manifestsDir, err := s.derivedDir("manifests")
	if err != nil {
		return "", err
	}
	registry, namespace, name, version := parseTag(tag)
	path := filepath.Join(manifestsDir, registry, namespace, name, version)
	root := filepath.Clean(s.root)
	if clean := filepath.Clean(path); clean != root && !strings.HasPrefix(clean, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("inference: refusing tag %q: manifest path %q escapes store root %q", tag, path, s.root)
	}
	return path, nil
}

// validateTag rejects any tag whose '/'-delimited segments (plus the ':'-suffixed version) could
// traverse out of the store root when joined into a filesystem path (24SEC-1). A tag is
// `[registry/][namespace/]name[:version]` over a plain-path-element charset; a ".." or "." segment, a
// segment carrying its own path separator, a NUL, or a leading separator is not a tag. An empty
// segment is left to parseTag/filepath.Join (which drop it) and to the containment check.
func validateTag(tag string) error {
	if tag == "" {
		return fmt.Errorf("empty tag")
	}
	if strings.ContainsRune(tag, 0) {
		return fmt.Errorf("tag contains NUL")
	}
	if strings.HasPrefix(tag, "/") {
		return fmt.Errorf("tag has a leading path separator")
	}
	repo, version, _ := strings.Cut(tag, ":")
	for _, seg := range append(strings.Split(repo, "/"), version) {
		if seg == ".." || seg == "." {
			return fmt.Errorf("tag segment %q is a path-traversal element", seg)
		}
		if strings.ContainsAny(seg, `/\`) {
			return fmt.Errorf("tag segment %q contains a path separator", seg)
		}
	}
	return nil
}

// parseTag splits `[registry/][namespace/]name:tag` into its parts, applying Ollama's defaults. It is
// a pure string split — the same one `ollama cp sc-live-reason:probe` produces, so the swap the gate
// stages (a probe tag with olmo3's attested digest) resolves through exactly this path.
func parseTag(tag string) (registry, namespace, name, version string) {
	registry, namespace = "registry.ollama.ai", "library"

	repo, version, hasVersion := strings.Cut(tag, ":")
	if !hasVersion || version == "" {
		version = "latest"
	}

	parts := strings.Split(repo, "/")
	switch len(parts) {
	case 1:
		name = parts[0]
	case 2:
		namespace, name = parts[0], parts[1]
	default:
		registry = parts[0]
		namespace = strings.Join(parts[1:len(parts)-1], "/")
		name = parts[len(parts)-1]
	}
	return registry, namespace, name, version
}

// Available reports whether the tag's artefact is loadable — the router's PERFORMANCE oracle
// (docs/01 §2, applied after tier eligibility), consulted per routing decision. §2.3: it is
// true iff the manifest parses AND every blob it names is present on disk AND non-empty —
// presence and parse ONLY, never a content hash (that is VerifyArtefact, a load-time act; hashing
// here would put a full-artefact hash on every routing decision). It no longer requires an
// image.model layer (that requirement WAS 23STORE-F1 — it made every MLX/NVFP4 artefact read as
// unavailable). It fails closed: a missing manifest, an unparseable manifest, or any absent named
// blob is "not available", never an assumed-loadable default (the L1.1 `available == nil` disease,
// docs/04 #13).
//
// "Present" is statBlob's — an object of the right KIND at the blob's own name, since 24SEC-3 — and
// "non-empty" is that same stat's Size()>0: the file metadata the presence check ALREADY returns, not a
// read or hash of the blob's bytes, so it stays inside the frozen presence-and-parse semantics.
// A present-but-ZERO-BYTE named blob (an interrupted/partial provisioning write at the
// content-addressed path) would otherwise pass the bare directory-entry check while
// holding no weights — docs/04 #6, one level below G-STOREf's blobless-manifest guard (23GATE-F1).
// Content MISMATCH (right size, wrong bytes) stays VerifyArtefact's load-time Merkle job — G-STOREd
// deliberately keeps Available==true over a present-but-corrupt blob — so this draws the line at
// content PRESENCE (size), never content CORRECTNESS (hash).
func (s *OllamaStore) Available(tag string) bool {
	_, blobs, _, err := s.loadManifest(tag)
	if err != nil {
		return false
	}
	for _, b := range blobs {
		info, err := s.statBlob(b.Digest)
		if err != nil || info.Size() == 0 {
			return false
		}
	}
	return true
}

// Open returns a reader over the tag's artefact IDENTITY — the manifest file bytes, which are the
// Merkle root over every blob digest the artefact names (§2.3). This is the stream router.Serve hashes
// against the attested digest: the pinned digest is the MANIFEST digest, so a matching hash proves the
// tag still resolves to the attested artefact. It resolves through the SAME loadManifest as
// Available/Resolve/VerifyArtefact — ONE path, no image.model/mediaType branch — so an MLX/NVFP4
// artefact (no image.model layer, K image.tensor shards) is as openable as a GGUF one: whatever is
// Available is Openable (23STORE-F1 F2). loadManifest fails closed on a missing/unparseable/blobless
// manifest, so Open never yields an identity for a partial artefact.
//
// This is CHEAP by construction (the manifest is a few KB, not the ~21 GB of weights) and it is the
// anti-SWAP check: a mid-run `ollama cp` rewrites the manifest to list different blob digests, so the
// next Open yields different bytes and Serve's hash breaks. It is NOT the anti-CORRUPTION check — a blob
// tampered without touching the manifest is caught by VerifyArtefact's load-time Merkle pass (§2.3:
// "verification is a load-time act"), which hashes every named blob's contents. Serve verifies the
// tag→manifest binding; VerifyArtefact verifies the manifest→blobs binding. The caller closes the reader.
func (s *OllamaStore) Open(tag string) (io.ReadCloser, error) {
	raw, _, _, err := s.loadManifest(tag)
	if err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(raw)), nil
}
