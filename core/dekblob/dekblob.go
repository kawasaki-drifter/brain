// Package dekblob owns the on-disk custody of a mission's wrapped-DEK blob: deciding whether a mission
// exists, and creating the blob for one that does not. It performs no crypto and holds no key material
// in the clear beyond the already-wrapped bytes it moves.
//
// It exists because of a measured defect, not a preference (OPEN-FINDINGS 24PROV-P4, prover pass 33, and
// the builder's H-p3-atomic-write-unassigned). `cmd/scd/provision.go:46` selected the reopen branch by
// "os.ReadFile succeeded", which answers "I could not read it" as "it is not there". With an existing
// `.dek` at mode 0200, ReadFile returns permission-denied while WriteFile on the same path succeeds: the
// blob is replaced by one wrapping a freshly generated random DEK, the SE key is unchanged so nothing
// refuses, and the sealed store it protected is unreadable forever. The operator learns about it when
// OpenSealed fails — strictly after the destruction. Mode 0200 is contrived; the CLASS is not. Any
// non-ENOENT error reaches it: EIO on failing flash, an ACL, fd exhaustion clearing between the two calls.
//
// docs/00 §3 rules that out in terms: the only wipe is operator-initiated zeroize behind the confirm
// boundary, "no automatic trigger ... because an unattended appliance that can destroy its own data on a
// misread signal is a worse failure". This was that automatic trigger, arriving through a path nobody had
// classified as a wipe.
//
// WHY A PACKAGE AND NOT THREE LINES IN cmd/scd (gates/provision-dek/CONTRACT.md §2, a reviewer design
// decision recorded so it stays contestable): `errors.Is(rerr, fs.ErrNotExist)` at the call site is
// correct and UNOBSERVABLE — the branch sits in an unexported function in package main, which no gate can
// import, reached only after seal.LoadOrCreatePersistentKey succeeds, which on an unbundled host it does
// not. The decision it makes is pure file-state reasoning, so moved here it is deterministically
// observable with nothing but a temp directory: no Enclave, no keychain, no entitlement, no bundle, no
// network. core/bundlepath is the precedent. cmd/scd keeps the crypto and the custody decision; it loses
// only the two file operations.
//
// L0 core: stdlib plus core/artefact, which is L0 too (the core-is-the-floor depguard rule forbids importing
// UPWARD — services and app — and says nothing about sideways within the floor). It was stdlib-only until
// 24COST-P2, and the one import it gained is the bounded whole-file read this file's own blob read is a member
// of; a private copy of that here is exactly the second bespoke bound BR-3 refuses. Implemented to
// gates/provision-dek/CONTRACT.md, which was written before this file existed.
package dekblob

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"brain/core/artefact"
)

// State is what Inspect concluded from the on-disk evidence. The zero value is deliberately NOT a
// meaningful state: a caller that ignores the error and switches on State must not land on a branch.
type State int

const (
	// Reopen — a blob is present and was read whole. Unwrap it.
	Reopen State = iota + 1
	// FirstProvision — there is demonstrably no mission here. Mint a DEK.
	FirstProvision
	// ReopenStoreAbsent — a blob is present and was read whole, AND the sealed store it was minted for is
	// not there. Unwrap it exactly as for Reopen: the DEK is still the mission's, and this is NOT an
	// authority to mint a new one. What is different is the FACT the caller is now holding, which it could
	// not hold before (OPEN-FINDINGS 24SPILL-P24, gates/provision-dek/CONTRACT.md §3 row 2, G-DEK-i).
	//
	// IT IS A STATE AND NOT A REFUSAL, and the difference is the whole of the non-bricking half. Create
	// publishes the blob at first provision and the sealed store appears only at the first Seal, a whole
	// session later — so this corner is the LEGITIMATE state of every box interrupted during its first
	// mission, and refusing it would refuse that box's next boot with docs/00 §5 offering no terminal to
	// get out of it. docs/00 §3 forbids exactly that class: "an unattended appliance that can destroy its
	// own data on a misread signal is a worse failure."
	//
	// The CONSEQUENCE — that a box must not serve a mission whose sealed store was removed — is not this
	// package's and is deliberately not decided here. It belongs to whatever holds the evidence that a
	// mission was ever SEALED at that path, which is services/knowledge's mission commitment
	// (gates/seal-absence). This state exists so the adjudicator carries the distinction its caller needs
	// instead of returning the two corners byte-identically.
	ReopenStoreAbsent
)

// String keeps the zero value legible in a failure message. A state printed as "0" reads as a value the
// author chose; "INVALID" reads as the absence it is.
func (s State) String() string {
	switch s {
	case Reopen:
		return "Reopen"
	case FirstProvision:
		return "FirstProvision"
	case ReopenStoreAbsent:
		return "ReopenStoreAbsent"
	default:
		return fmt.Sprintf("INVALID(%d)", int(s))
	}
}

// The three refusals Inspect can return, kept as named sentinels so the distinct causes stay legible in
// the message an operator reads and in this file's own control flow.
//
// UNEXPORTED ON PURPOSE. Exporting them would offer a discrimination surface no caller uses:
// cmd/scd's provisionDEKWithSE takes the same action on all three (refuse, return the wrapped error), and
// gates/provision-dek asserts on fs.ErrNotExist and fs.ErrExist — never on these. Three exported symbols
// with no production consumer is docs/04 #11/#12, and A03 would NOT have caught it: its scanner considers
// only *ast.FuncDecl, so exported vars, consts and types are outside its reach entirely (measured this
// round; the same blind spot as [[a03-method-blindspot]] on exported methods). Reported rather than
// relied on.
//
// The one discriminator a caller may read as "no mission yet" is a nil error with FirstProvision, and
// nothing else. That is the whole of the contract's promise and it needs no sentinel.
var (
	// errBlobUnreadable — the blob exists and could not be read. THE finding: this is never an absence.
	errBlobUnreadable = errors.New("dekblob: the wrapped-DEK blob exists and cannot be read")

	// errMissionLost — the sealed store is here and its wrapped-DEK blob is gone. Evidence of loss, not
	// of newness (the builder's H-p3): minting a fresh DEK for a store already sealed under the old one
	// makes the store permanently unreadable AND reports a successful provision.
	errMissionLost = errors.New("dekblob: the sealed store exists and its wrapped-DEK blob is missing")

	// errBlobEmpty — a zero-length blob, which is what a crashed provision, a full disk or an interrupted
	// copy leaves behind. Neither a mission nor an absence.
	errBlobEmpty = errors.New("dekblob: the wrapped-DEK blob is zero-length")
)

// Inspect reports what provisioning may do with the mission whose sealed store is at storePath and whose
// wrapped-DEK blob is at blobPath.
//
// It returns FirstProvision ONLY on positive evidence that there is no mission: the blob is absent AND
// the store is absent. Every other state returns a non-nil error and State(0) — including, and this is
// the finding, a blob that exists and cannot be read. "I could not read it" is never "it is not there".
//
// Inspect never writes, deletes, truncates or repairs anything. It is not allowed to make the state it
// dislikes go away (docs/00 §3, no automatic wipe): refusing and leaving the evidence in place is the
// whole of its authority.
func Inspect(storePath, blobPath string) ([]byte, State, error) {
	// ABSENCE IS A PROPERTY OF THE DIRECTORY ENTRY, AND os.Lstat IS THE ONLY CALL THAT ASKS ABOUT IT
	// (CONTRACT.md §3 row 6, OPEN-FINDINGS 24PROV-P5). os.ReadFile FOLLOWS a symlink and reports the
	// TARGET's ENOENT, which is byte-for-byte the answer an empty directory gives — so a dangling
	// symlink at blobPath was read as "there is no mission", which is 24PROV-P4's own conflation one
	// indirection along. Deciding the entry first means the ENOENT that routes to the mint branch can
	// only ever have come from the entry itself.
	//
	// Nothing here is defended by Create refusing the same state: Create is a different function under a
	// different contract section, and this decision has to be right on its own or every second consumer
	// of it (a preflight, a /v1/status field, an installer check) inherits the defect.
	if _, lerr := os.Lstat(blobPath); lerr != nil {
		if !errors.Is(lerr, fs.ErrNotExist) {
			// "I cannot tell whether there is an entry" is not "there is no entry" — the same rule as
			// the store's default arm below, in the direction where being wrong destroys a mission.
			return nil, 0, fmt.Errorf("%w (%s): the directory entry could not be examined, so whether a "+
				"mission is present here is UNKNOWN, and only positive evidence of absence may mint a "+
				"DEK: %v", errBlobUnreadable, blobPath, lerr)
		}
		// The blob is absent. That is only half the evidence, and the other half decides between the one
		// state in which minting is correct and the one in which it destroys a mission.
		return inspectStore(storePath, blobPath)
	}

	// There IS an entry. From here a read failure is never an absence, whatever errno it carries: the
	// dangling symlink's ENOENT belongs to the target, not to the entry this function was asked about.
	// BOUNDED BEFORE IT IS ATTEMPTED (OPEN-FINDINGS 24COST-P2, gates/bounded-read/CONTRACT.md §1 site 4).
	// MEASURED by the prover: `PANIC: makeslice: cap out of range` over a blob claiming 1 PiB and occupying one
	// block. A wrapped DEK is a few hundred bytes; nothing about this read was ever unbounded on purpose.
	//
	// It does not disturb the finding this function exists for. The bound's refusal is a read failure like any
	// other, so it takes the branch immediately below — NOT the mint branch — which is the whole point: an
	// artefact whose entry demonstrably exists and whose bytes could not be read is never an absence, whatever
	// stopped the read.
	blob, rerr := artefact.ReadWhole(blobPath, artefact.ControlFileMax)
	if rerr != nil {
		// THE FINDING. Deliberately NOT wrapped in anything satisfying errors.Is(err, fs.ErrNotExist):
		// that sentinel is the single discriminator a caller is entitled to read as "no mission yet", so
		// returning it for a blob whose entry demonstrably exists would re-create 24PROV-P4 one layer
		// down. Hence %v on the cause and not %w.
		return nil, 0, fmt.Errorf("%w (%s): there IS a directory entry here and it could not be read "+
			"through — a permission, an I/O fault, or a link that resolves to nothing. Refusing, because "+
			"answering this as \"there is no mission\" mints a new DEK over a provisioned one and the "+
			"store sealed under the old DEK is then unrecoverable: %v", errBlobUnreadable, blobPath, rerr)
	}
	// A file that carries nothing is not a mission. seal.UnsealDEKPersistent refuses this too
	// (24SEAL-P3, gated by G-L23m) and that refusal stays where it is — but this is the layer where
	// it can be said legibly, and leaving a filesystem fact to be caught by the crypto layer is one
	// refusal deep.
	if len(blob) == 0 {
		return nil, 0, fmt.Errorf("%w at %s: a crashed provision or an interrupted copy leaves this, "+
			"and it is neither a mission to reopen nor an absence to provision over", errBlobEmpty, blobPath)
	}

	// THE STORE AXIS IS CONSULTED ON THIS DIAGONAL TOO (OPEN-FINDINGS 24SPILL-P24, CONTRACT.md §3 rows 1
	// and 2, G-DEK-i). It was not, and that was not an oversight in the code — the frozen truth table wrote
	// the store axis as `anything` on this exact row, so no gate here could reach the corner and the
	// nearest mutant, g-dek-b, mutates the OTHER diagonal.
	//
	// ⭐ AN AXIS A FROZEN CONTRACT WRITES AS `anything` IS AN AXIS NO GATE OR MUTANT CAN REACH. A wildcard
	// in a frozen table is not a statement that the axis does not matter — it is a statement that no one
	// will ever look.
	//
	// Row 4's own sentence convicts the corner from the other side: "A missing blob beside a live store is
	// evidence of loss, not of newness — it must be exactly as loud as a truncated one." A live blob beside
	// a missing store is evidence of loss too, and it was silent. Measured in SE custody, the STRONGEST
	// configuration (prover pass 95 §1): the wrapped DEK survives at <sealedPath>.dek, Inspect said Reopen,
	// the DEK unwrapped, the sealed open read the absent store as cold, and the appliance re-sealed a fresh
	// EMPTY store under that same DEK — provisioned-and-healthy over a destroyed audit trail.
	//
	// os.Stat and not os.Lstat, for inspectStore's reason: a symlinked store is still a store, and
	// following it is what the sealed open does.
	//
	// A STORE THAT CANNOT BE STAT'D STAYS Reopen, and this is a deliberate asymmetry with inspectStore's
	// default arm, not a copy of it that was forgotten. There the consequence of guessing wrong is minting
	// a DEK over a provisioned mission — irreversible destruction — so "I cannot tell" must refuse. Here
	// the consequence is unwrapping the blob that already exists, which destroys nothing, and refusing
	// would brick a box for an unreadable directory. The truth table has no row for this corner; the
	// choice is argued in REPORT-24SPILL-P24-builder.md (H-b63-3) rather than made silently.
	if _, serr := os.Stat(storePath); serr != nil && errors.Is(serr, fs.ErrNotExist) {
		return blob, ReopenStoreAbsent, nil
	}
	return blob, Reopen, nil
}

// inspectStore is the second half of the evidence, reached ONLY when there is no directory entry at
// blobPath. It is split out so the one path that may return FirstProvision is a single small function
// with one predecessor, rather than a fallthrough any future arm could reach by omission.
func inspectStore(storePath, blobPath string) ([]byte, State, error) {

	// os.Stat, not os.Lstat: a symlinked store is still a store, and following it is what the sealed
	// open would do. An unreadable store directory reaches the default arm below rather than the absent
	// one, because "I cannot tell whether the store is there" is not evidence that it is not.
	switch _, serr := os.Stat(storePath); {
	case serr == nil:
		return nil, 0, fmt.Errorf("%w: store=%s blob=%s. A missing blob beside a live store is evidence "+
			"of loss, not of newness — it must be exactly as loud as a truncated one",
			errMissionLost, storePath, blobPath)

	case errors.Is(serr, fs.ErrNotExist):
		// Positive evidence of absence, both halves. This is the one state in which minting a DEK is
		// correct, and it is the control that stops every refusal above from being satisfied by a
		// function that always fails.
		return nil, FirstProvision, nil

	default:
		return nil, 0, fmt.Errorf("dekblob: the wrapped-DEK blob at %s is absent and the sealed store at "+
			"%s could not be examined (%v) — refusing. A store that cannot be stat'd is not a store that "+
			"is known to be absent, and only positive evidence of absence may mint a DEK", blobPath, storePath, serr)
	}
}

// Create writes the first-provision wrapped-DEK blob at blobPath. It REFUSES if blobPath already exists,
// with an error satisfying errors.Is(err, fs.ErrExist), and no path through it truncates, shortens or
// overwrites an existing file. The blob becomes visible at blobPath whole or not at all.
//
// The construction is temp + os.Link in the SAME directory. Two reasons for link over rename, both
// load-bearing:
//
//   - rename REPLACES its destination silently. link refuses with EEXIST, and it does so in the kernel
//     rather than in a check this function performs — so the refusal survives a race with whatever else
//     is touching that path, and there is no window between "it does not exist" and "I overwrote it".
//   - link does not follow a symlink at the destination. A dangling symlink at blobPath reads as ENOENT
//     to Inspect and would arrive here looking like a first provision; rename would replace the link,
//     link refuses it. That path is named in gates/provision-dek/CONTRACT.md §1 as one of the ways the
//     defect class is reached, and it is the one that survives the read-side fix.
//
// Same directory because a temp elsewhere is a cross-device link/rename, which is not atomic and on most
// systems is not permitted at all.
func Create(blobPath string, blob []byte) error {
	// Refusing before a temp exists means a box that already has a mission never gets a second copy of
	// wrapped key material written to its disk at all, however briefly. The os.Link below is the
	// authority; this is the cheaper half of the same refusal.
	if _, err := os.Lstat(blobPath); err == nil {
		return fmt.Errorf("dekblob: a wrapped-DEK blob already exists at %s: %w. This is a provisioned "+
			"mission; minting a DEK over it destroys the store sealed under the old one", blobPath, fs.ErrExist)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("dekblob: cannot determine whether a wrapped-DEK blob exists at %s (%v) — "+
			"refusing rather than writing over an unknown state", blobPath, err)
	}

	// A zero-length blob is exactly the state Inspect refuses to read (errBlobEmpty). Manufacturing one
	// here would leave a box that provisions "successfully" and then cannot reopen.
	if len(blob) == 0 {
		return errors.New("dekblob: refusing to create a zero-length wrapped-DEK blob — it is not a mission")
	}

	dir := filepath.Dir(blobPath)
	tmp, err := os.CreateTemp(dir, filepath.Base(blobPath)+".tmp-*")
	if err != nil {
		return fmt.Errorf("dekblob: create temporary beside %s: %w", blobPath, err)
	}
	tmpName := tmp.Name()
	// Unconditionally, on EVERY path including success: a leftover temp is a second copy of the wrapped
	// DEK at rest, outside the path zeroize removes (provision.go removes wrappedPath and nothing else),
	// so an operator who crypto-shreds would still leave it on disk. G-DEK-f reads the directory and
	// demands exactly one entry.
	defer func() { _ = os.Remove(tmpName) }()

	// os.CreateTemp opens 0600 and os.Link preserves it — the final blob is the same inode. Set it
	// explicitly anyway: this is key material at rest and its mode must not depend on a stdlib default
	// staying what it is today.
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("dekblob: chmod temporary for %s: %w", blobPath, err)
	}
	if _, err := tmp.Write(blob); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("dekblob: write temporary for %s: %w", blobPath, err)
	}
	// Sync before linking, not after: the link is what publishes the name, so the bytes must already be
	// durable when the name appears. Reversed, a crash between them yields a NAMED blob with no content —
	// precisely the zero-length file this unit exists to keep out of the reopen path.
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("dekblob: sync temporary for %s: %w", blobPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("dekblob: close temporary for %s: %w", blobPath, err)
	}

	if err := os.Link(tmpName, blobPath); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("dekblob: a wrapped-DEK blob appeared at %s while this one was being "+
				"written: %w. Refused in the kernel; nothing was overwritten", blobPath, fs.ErrExist)
		}
		return fmt.Errorf("dekblob: publish wrapped-DEK blob at %s: %w", blobPath, err)
	}

	// The directory entry is what makes the blob findable after a power loss, and it is not durable
	// because the file's own contents are. gates/provision-dek/CONTRACT.md §4 bounds the crash residual
	// rather than proving it — no deterministic test on this host can kill a process between two
	// syscalls — so this is the half that can be done rather than the half that can be observed.
	if d, derr := os.Open(dir); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
