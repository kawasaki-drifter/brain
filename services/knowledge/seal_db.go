package knowledge

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"brain/core/artefact"
)

// dbSidecars are the plaintext files sqlite writes BESIDE the main database. They are not incidental:
// the write-ahead log holds committed mission content that has not been checkpointed into the main file,
// so `-wal` is not debris beside the plaintext, it IS the plaintext. The prover's canary was in
// work.db-wal — 103032 bytes, read out of a live mission — with the main DB already gone
// (OPEN-FINDINGS 24ZERO-P3 / 24SBOX-P1).
//
// The list both the destruction and the observation reach is dbWorkingSet below, never this one directly.
var dbSidecars = []string{"-wal", "-shm", "-journal"}

// applianceWorkingCopies are the files THIS APPLIANCE may write beside the working database, as opposed to
// the ones sqlite writes (24SPILL-P36/-P37, gates/seal-image §3.4). `-recovered` is a complete serialization
// taken when the write-ahead log could not be folded into the main file; `-sealcheck` is the materialisation
// of the exact bytes being encrypted, so the parse is a claim about THEM rather than about a path a second
// process still owns. Both are mission PLAINTEXT and both are transient — created and destroyed inside one
// Seal — which is exactly why they are declared here rather than shredded at their own call sites: the
// builder's own dry pass (REPORT-frontier-dry-builder §2 Q4) recorded that shredDBFiles walks dbWorkingSet
// and "would not reach a temp name of its own", so a fix for an availability finding would have
// manufactured new mission plaintext on the durable side of this family's own TRACKB-SEAL boundary.
//
// ⚠️ A SECOND LIST AND NOT AN EXTENSION OF THE FIRST, AND THAT IS A DELIBERATE CHOICE WITH TWO REASONS.
// (i) They are not the same kind of thing: dbSidecars is a fact about sqlite that this appliance must know,
// and this is a fact about this appliance. Folding them together would have made dbWorkingSet's own name for
// them — "every sidecar sqlite may have written" — false. (ii) Two of gates/zeroize-plaintext's accepted
// mutants (g-pt-b, g-pt-d) pin the sqlite list's literal text in their OVER-APPLY self-checks, and extending
// it ROTS BOTH — measured, not predicted. ⭐ IT IS THE OVER-APPLY SELF-CHECK THAT ROTS, NOT THE MUTATION
// (REVIEW-r74's law), and where a fix can hold the same property without spending a reviewer's re-authoring,
// it should (H-r46-1). The property is unchanged: dbWorkingSet is still the ONE place both the destruction
// and the observation get their list from.
var applianceWorkingCopies = []string{sealRecoverSuffix, sealCheckSuffix}

// dbWorkingSet is the main path followed by every sidecar sqlite may have written beside it, and by every
// working copy this appliance may have written beside it.
//
// ONE function, used by BOTH the destruction (shredDBFiles) and the observation (WorkingPlaintextGone), so a
// file can never be shredded but not looked for, or looked for but not shredded.
func dbWorkingSet(path string) []string {
	out := make([]string, 0, len(dbSidecars)+len(applianceWorkingCopies)+1)
	out = append(out, path)
	for _, suffix := range dbSidecars {
		out = append(out, path+suffix)
	}
	for _, suffix := range applianceWorkingCopies {
		out = append(out, path+suffix)
	}
	return out
}

// shredFile overwrites a file's bytes with random data (and fsyncs) BEFORE unlinking it, so
// removing the decrypted working DB doesn't leave the mission's plaintext recoverable on disk —
// the fix for the "a temp file defeats the crypto" gap: a bare os.Remove unlinks but the bytes
// survive until overwritten. The overwrite is best-effort on the MEDIUM: on SSDs (wear-levelling,
// journaling, copy-on-write) a single pass is NOT a forensic guarantee — the working DB SHOULD sit on a
// RAM-backed / tmpfs scratch dir so it never touches durable storage at all; this shred is the backstop
// for when it does.
//
// WHAT IS NOT BEST-EFFORT ANY MORE IS THE REPORT (OPEN-FINDINGS 24ZERO-P3). This returned nothing, so
// every failure on it was invisible by construction: the discipline 24ZERO-P2 installed is "its error is
// never discarded" and a function with no error to discard cannot be caught by a rule about discarded
// errors. Measured: over a non-writable file in a non-unlinkable directory this returned, and the file
// AND its -wal survived byte-identical with the mission canary in them, all the way out to
// /v1/operator/zeroize answering 200 {"zeroized":true}.
//
// THE ORACLE IS THE FILESYSTEM AFTERWARDS, NEVER THE CALLS ABOVE. Neither the overwrite's error nor the
// unlink's decides the verdict — os.Lstat does. A Remove that reports EACCES having actually removed the
// entry is a failure report about a file that is gone, and the caller's question is about the file.
//
// AND WHAT IT MAY SPEND IS NOW PART OF THE CONTRACT (OPEN-FINDINGS 24STAGE-P5,
// gates/zeroize-plaintext/CONTRACT.md §5 obligation 5). This function used to be
// `buf := make([]byte, fi.Size())` — the artefact's APPARENT size, in one allocation, filled from
// crypto/rand and written back in one WriteAt. That was SOUND while its only input was work.db on a RAM
// scratch whose size the PRODUCT chose (OpenSealed(..., scratchSizeMB)); 24STAGE-P1/P2 repointed the same
// helper at durable storage under an OPERATOR-supplied path, and five production call sites now reach it.
// The helper did not change and its precondition silently stopped holding — which is the general lesson,
// recorded in two contracts: nothing re-examines a helper's implicit preconditions when a caller widens
// its input domain, and no mutant can perturb a precondition that was never written down.
//
// MEASURED before the fix: peak allocation tracked apparent size exactly over SPARSE artefacts occupying
// nothing on disk — 64 MB->74.6 MB, 1 GB->1035.8 MB, 8 GB->8212.6 MB, all returning <nil> — and past the
// allocator it was not an error but a PANIC (makeslice: len out of range) on the ONE irreversible path in
// the product, with the boot sweep reaching every regular file under the staging path unbidden at every
// boot. Two things answer it here: overwriteInWindows bounds the WORKING SET, and overwriteInfeasible
// refuses — before the unlink — an artefact whose overwrite this volume could never carry out.
//
// AND WHAT IT MAY NOT TOUCH IS NOW PART OF THE CONTRACT TOO (OPEN-FINDINGS 24STAGE-P6,
// gates/zeroize-plaintext/CONTRACT.md §6 obligations 11 and 12), AND THIS IS THE FUNCTION THE BOUND
// BELONGS TO. Every containment bound this product had lived in scanStagingDir — which ONE of the six
// callers of this function performs. ShredCorpusFile -> shredDBFiles -> shredFile has no traversal on its
// path, so 24STAGE-P3's and 24STAGE-P4's measured defects were reachable again, at a different call site,
// WITH THEIR FIXES IN PLACE AND GREEN: a symlink planted at <staging>/corpus.db.staging (or at a SIDECAR
// name — shredDBFiles hands four fixed paths to this function per call), or a hard link, gave <nil> with the
// operator's file outside the staging directory overwritten with crypto/rand and unlinked. End to end on
// the shipped binary: POST /v1/provision/ingest answered HTTP 422 "nothing written" while their file became
// 1984 bytes of crypto/rand. THE SAME BOOT THAT PRINTED A PARAGRAPH EXPLAINING THAT FOLLOWING THAT LINK
// WOULD BE CATASTROPHIC FOLLOWED IT ON THE NEXT REQUEST — and it is the traversal's guard that made it
// possible, because classifyLink refuses an outbound link and therefore LEAVES IT IN PLACE for the caller
// that has no guard.
//
// Two decisions answer it, and NEITHER REPLACES THE OTHER (measured, prover pass 41, re-measured here):
//
//   - the open never follows a LINK (destructionOpenFlags), because an fstat of the descriptor obtained by
//     FOLLOWING one reports nlink=1 regular=true — it describes the TARGET, so every bound re-checked on it
//     would pass;
//   - every bound is decided about the OBJECT the overwrite is about to write (descriptorRefusal, on the
//     descriptor and never on the path), because a HARD LINK is not a symlink: there is nothing to follow
//     and O_NOFOLLOW opens it happily.
//
// AND EVERY REFUSAL RETURNS BEFORE THE UNLINK, which is the half that makes them mean anything. Before this
// fix the open of a symlink failed, the cause was recorded, os.Remove unlinked THE LINK, and os.Lstat then
// read ErrNotExist as an ABSENCE — so the function returned nil. An entry this destruction may not
// overwrite is one it may not unlink: unlinking without overwriting leaves the plaintext on the medium with
// nothing left to name it (24STAGE-P2), and here it would leave it readable at the operator's own name.
// AND THE PATHNAME IS RE-DERIVED THREE TIMES, WHICH IS OPEN-FINDINGS 24STAGE-P7 (HIGH, prover pass 42,
// gates/zeroize-staging/CONTRACT.md §12 obligation 11) — the open, the unlink, and THE ORACLE THAT DECIDES THE
// VERDICT. O_NOFOLLOW constrains only the FINAL COMPONENT of a pathname, so every intermediate directory in it
// is re-resolved by the kernel at each of those three calls. MEASURED with all six earlier rotations of the
// containment fix green: a separate unprivileged process swapping one intermediate component for a symlink
// out of the staging directory got the operator's 69 MB file OVERWRITTEN with crypto/rand (observed in
// flight), then UNLINKED, with cryptoshred.Shred returning <nil> — and the refusal the operator reads saying
// verbatim "it was NOT followed (whatever is at the far end is untouched)".
//
// So this function no longer names an object by a pathname when something classified it. destructionTarget
// carries the name to resolve THROUGH A PINNED DIRECTORY DESCRIPTOR and the identity the traversal admitted,
// and all three calls above go through it. An fstat identity check ALONE would not have been enough — it
// proves what is being WRITTEN and says nothing about what is being unlinked or stat'd afterwards.
// AND THE AXIS GAINED DEPTH: extension -> TYPE -> INODE -> FILESYSTEM -> COST -> TIME -> ANCESTOR
// (OPEN-FINDINGS 24STAGE-P8, gates/zeroize-staging/CONTRACT.md §14 obligation 15). The comment that used to
// stand inside this function said the five fixed-name sites need no pin because *"a fixed name under the
// operator's staging path, reached with no traversal on the way … and on the FINAL component they are exactly
// right"* — TRUE ABOUT THE FINAL COMPONENT AND FALSE ABOUT THE PATH, which is precisely the class *test the
// property a COMMENT asserts* exists for. MEASURED by the prover with the staging DIRECTORY replaced by a
// symlink and the final component an ordinary regular file: ShredCorpusFile(<base>/staging/corpus.db) returned
// <nil> and a 262-byte operator file at <base>/elsewhere/corpus.db — outside the staging dir, never classified,
// admitted by no traversal — was overwritten and UNLINKED. THE DESTRUCTION REPORTED SUCCESS. identityRefusal's
// own error text above describes that scenario as what the pin is for, and at these sites nothing asked.
func shredFile(path string) error {
	// The five ShredCorpusFile production sites: a fixed name under the operator's staging path, reached with
	// no traversal on the way. There is no classification for a re-derived pathname to contradict here, which
	// is CONTRACT.md §12's own "what this gate does NOT observe" — obligations 11 and 12 of THIS unit are what
	// stand at these sites, and on the FINAL component they are exactly right.
	//
	// SO THE DIRECTORY IS ASKED ABOUT SEPARATELY — AND THE ANSWER IS KEPT. It is the one question the final
	// component's flags cannot carry, and it is asked BEFORE the open below rather than folded into it,
	// because the two are about different objects and answering them in one call is what left this open for
	// seven rotations.
	//
	// OBLIGATION 17 (gates/zeroize-staging/CONTRACT.md §16, OPEN-FINDINGS 24STAGE-P9) IS THE SECOND HALF OF
	// THAT SENTENCE, and it is what the eighth rotation got wrong: this used to ask the question, CLOSE the
	// descriptor, and then hand `shredTarget` a pathname to resolve from its first component again. The check
	// and the use were about the same NAME and only by assumption about the same OBJECT — measured, an
	// atomic directory swap landing between them destroyed an operator artefact outside the validated
	// directory 5/5 runs and the call returned `<nil>`. The pin is the answer being kept: every one of the
	// three calls below resolves the artefact's final component THROUGH the directory this refusal validated.
	pin, refusal := pinPointedAtDir(path)
	if refusal != nil {
		return refusal
	}
	defer pin.close()
	if pin == nil {
		// The directory the appliance was pointed at is ABSENT (fs.ErrNotExist above, not a permission
		// error), so the artefact under it is absent too — a file cannot live in a directory that is not
		// there. There is genuinely nothing to destroy, and this reports exactly that (nil), WITHOUT a
		// destroying open.
		//
		// OBLIGATION 18 (OPEN-FINDINGS 24STAGE-P10). The old code here handed shredTarget a bare
		// destructionTarget{name: path} and let it open the ABSOLUTE path — os.OpenFile re-resolves from the
		// first component and O_NOFOLLOW constrains only the FINAL one, so an INTERMEDIATE directory that
		// APPEARS as a symlink AFTER this absence check (the pin found nothing; a symlink is planted; the
		// open follows it) redirected the destruction to an operator artefact OUTSIDE the staging tree and
		// overwrote+unlinked it — while the real staging corpus, if any, was never reached. The measured harm
		// is not a leak but a MISSED shred wearing an absence: the destruction reports success against a
		// decoy and the mission's plaintext survives the zeroize. There is no pin to resolve through on this
		// arm (that is what "absent" means), so the only safe act is to open NOTHING: an absent directory
		// holds no mission plaintext, and whatever an adversary races into the path after the fact is not the
		// mission's to destroy. Returning here is NOT the "refuse" the comment below warned against — it is
		// the true "there is nothing to destroy", reached without a redirectable open.
		return nil
	}
	return shredTarget(destructionTarget{dir: pin, name: filepath.Base(path), display: path})
}

// pinPointedAtDir decides whether the DIRECTORY the appliance was pointed at is a directory the appliance was
// pointed at — or merely a NAME that currently resolves to one — and RETURNS THE DESCRIPTOR IT DECIDED THAT
// ABOUT. It returns the refusal when it cannot be shown to be the former, and (pin, nil) when the destruction
// may proceed. Obligations 15 and 17.
//
// IT RETURNS THE PIN BECAUSE A CHECK WHOSE OBJECT IS LET GO IS A CHECK ABOUT A NAME (obligation 17,
// OPEN-FINDINGS 24STAGE-P9). It was `pointedAtDirRefusal` and it returned only the error; the descriptor that
// makes the answer mean anything was already open and was discarded three lines later. A NIL PIN WITH A NIL
// REFUSAL is the absent-directory arm below, and it is not a degraded mode: there is no object to pin because
// there is no directory, and the oracle in shredTarget is what has the last word.
//
// WHAT IT DOES *NOT* DO IS RESOLVE THE WHOLE PATH, AND THAT IS THE LOAD-BEARING PART ON THIS PLATFORM. On
// macOS `/var` is a symlink to `private/var`, so every default $TMPDIR staging path — and every t.TempDir() in
// this product's own test tree — has a symlinked ANCESTOR. A fix that refused a symlink anywhere in the path
// would not harden the appliance, it would stop it destroying its own plaintext, which is the one thing this
// whole family of obligations exists to make it do; that is CONTRACT.md §9's refusal-used-as-an-excuse wearing
// a containment badge. Components ABOVE the directory the appliance was pointed at are the OPERATOR'S OWN
// CONFIGURATION and are resolved normally. What obligation 15 asks about is the last one.
//
// AN ABSENT DIRECTORY IS NOT A REFUSAL, and the reason is that this function is not the oracle. shredDBFiles
// hands four fixed paths per call and a missing file is silently skipped by design (an absent artefact is the
// outcome the destruction exists to produce). If the directory is not there then neither is the entry, and
// shredTarget's oracle — the one call that decides the verdict — is what says so. Refusing here would convert
// "there is nothing to destroy" into "the plaintext survived", which is the wrong direction to be wrong in for
// the second half of gates/zeroize-plaintext §3's iff.
func pinPointedAtDir(path string) (*pinnedDir, error) {
	dir := filepath.Dir(path)
	pin, err := pinDirectory(dir)
	if err == nil {
		return pin, nil
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil // not there, so the artefact is not there either; the oracle has the last word
	case openRefusedALink(err):
		return nil, fmt.Errorf("%s: it was NOT destroyed — the directory the appliance was pointed at (%s) is a "+
			"SYMLINK%s, and a name for a directory is not the directory. It was NOT followed (whatever is at the "+
			"far end is untouched), nothing was overwritten and nothing was unlinked, and THIS PATH IS NOT "+
			"REPORTED CLEAN.\n\nA pathname is re-resolved from its first component at every open, and O_NOFOLLOW "+
			"constrains only the FINAL one — so this fixed name points wherever that link now points, and an "+
			"artefact reached through it was admitted by nothing. If the mission's staging corpus was written "+
			"THROUGH this link its plaintext is wherever the link leads, where this zeroize will never reach it: "+
			"remove the link, or point the appliance at a directory the product owns",
			path, dir, readlinkForOperator(dir))
	case openFoundNoDirectory(err):
		return nil, fmt.Errorf("%s: it was NOT destroyed — the path the appliance was pointed at (%s) is not a "+
			"DIRECTORY, so the fixed name below it does not name an artefact this destruction can account for. "+
			"Nothing was overwritten and nothing was unlinked: point the appliance at a directory the product "+
			"owns", path, dir)
	default:
		return nil, fmt.Errorf("%s: it was NOT destroyed — the directory the appliance was pointed at (%s) could not "+
			"be examined, so it cannot be shown that this fixed name resolves inside it: %w.\n\n\"I could not "+
			"establish it\" is never \"it is gone\" — nothing was overwritten and nothing was unlinked",
			path, dir, err)
	}
}

// destructionTarget is WHERE the destruction names the object it is about to destroy, and it exists so that
// "the object a traversal CLASSIFIED" and "whatever this pathname resolves to now" cannot be confused for one
// another at the three sites below.
//
// A zero root and a nil want are the honest representation of "nothing classified this" — not a degraded mode.
type destructionTarget struct {
	// root is the directory the classifying traversal PINNED before it walked, or nil when no traversal
	// happened. When it is set, every name below is resolved through it one component at a time and any
	// component that leaves it is refused (measured: open, remove and stat all refuse, and the refusal is
	// NOT fs.ErrNotExist — an escape must never read as an absence).
	root *os.Root

	// dir is the DIRECTORY THE DESTRUCTION VALIDATED, held open, or nil when nothing validated one. It is
	// obligation 17 (OPEN-FINDINGS 24STAGE-P9) and it is the fixed-name sites' answer to the question root
	// answers for the traversal: the five ShredCorpusFile sites perform no walk, so there is no classifying
	// traversal to take a root from — but there IS a directory that was checked, and letting go of it is what
	// made the check a statement about a name.
	//
	// root and dir are never both set. They are two different claims: root is "a traversal pinned this and
	// classified what is under it", dir is "this destruction validated this directory one component up".
	dir *pinnedDir

	// name is what gets resolved: relative to root or dir when there is one, the absolute path otherwise.
	name string

	// display is the absolute path. It is what the OPERATOR reads, and it is what the volume query uses —
	// available space is a property of a filesystem, not of an object (see availableBytes).
	display string

	// want is the identity the traversal classified, or nil when nothing did. It is compared against the
	// fstat of the descriptor the overwrite will write, because reaching an object inside the pinned root is
	// not the same as reaching THE object: os.Root resolves in-root symlinks itself, so O_NOFOLLOW is a
	// no-op through it (measured), and a final component swapped for a link to another in-root artefact
	// would otherwise be overwritten happily.
	want *objectIdentity
}

// openForWrite, remove and entryPresent are the three sites 24STAGE-P7 lives at. They are three methods rather
// than three inline branches so that adding a fourth re-derivation is a visible act.
//
// EACH OF THEM NOW HAS THREE ARMS AND THE THIRD ONE IS 24STAGE-P9's. A pathname-resolved arm is the one that
// re-derives from the first component, and it is reached only when nothing pinned anything — which, after
// obligation 17, means only when the directory the appliance was pointed at is ABSENT.
func (t destructionTarget) openForWrite() (*os.File, error) {
	switch {
	case t.dir != nil:
		return t.dir.openForWrite(t.name)
	case t.root == nil:
		// #nosec G304 -- our own working path, and it is opened O_NOFOLLOW: see destructionOpenFlags.
		return os.OpenFile(t.name, os.O_WRONLY|destructionOpenFlags, 0)
	}
	return t.root.OpenFile(t.name, os.O_WRONLY|destructionOpenFlags, 0)
}

func (t destructionTarget) remove() error {
	switch {
	case t.dir != nil:
		return t.dir.remove(t.name)
	case t.root == nil:
		return os.Remove(t.name)
	}
	return t.root.Remove(t.name)
}

// entryPresent is the ORACLE (see below), and it asks about the DIRECTORY ENTRY — Lstat through the path, Lstat
// through the pinned root, fstatat with AT_SYMLINK_NOFOLLOW through the pinned directory. Never Stat: a
// dangling symlink left by a partial removal is not an absence. Measured: os.Root.Lstat does not follow a
// final symlink either.
//
// IT ANSWERS THE QUESTION ITS CALLER ASKS — "is the entry still there" — and it returns (false, err) for
// "I could not tell", which is never "it is gone". It used to be `lstat() (os.FileInfo, error)` and hand back
// a FileInfo nothing read; through a pinned directory there is no FileInfo to hand back without inventing one,
// and inventing one to preserve a signature would be a fact about the object that nobody established.
func (t destructionTarget) entryPresent() (bool, error) {
	switch {
	case t.dir != nil:
		return t.dir.entryPresent(t.name)
	case t.root == nil:
		return statToPresence(os.Lstat(t.name))
	}
	return statToPresence(t.root.Lstat(t.name))
}

// statToPresence maps an lstat outcome onto the oracle's three answers, so that the three arms above cannot
// disagree about what ENOENT means.
func statToPresence(_ os.FileInfo, err error) (bool, error) {
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, err
	}
}

// identityRefusal decides whether the object the overwrite is about to write IS the object the traversal
// classified, and returns the refusal when it cannot be shown to be. It is obligation 11
// (gates/zeroize-staging/CONTRACT.md §12, OPEN-FINDINGS 24STAGE-P7).
//
// It is asked of the fstat of the OPEN DESCRIPTOR, for descriptorRefusal's reason one paragraph down: there is
// then no window between the object being identified and the same object being written. And it is a pair, never
// an inode alone — an inode number is unique only within a filesystem (see objectIdentity).
//
// A nil want is not a weaker check, it is the absence of a claim: nothing classified this object, so there is
// no classification to contradict.
func (t destructionTarget) identityRefusal(fi os.FileInfo) error {
	if t.want == nil {
		return nil
	}
	got, ok := identityOf(fi)
	if !ok {
		return fmt.Errorf("%s: it was NOT destroyed — the destruction opened it and cannot read WHICH OBJECT it "+
			"opened, so it cannot be shown to be the object the traversal classified. \"I could not establish "+
			"it\" is never \"it is gone\"", t.display)
	}
	if got != *t.want {
		return fmt.Errorf("%s: it was NOT overwritten and NOT removed — the destruction opened this name and got "+
			"a DIFFERENT object (filesystem %d inode %d) from the one the traversal classified (filesystem %d "+
			"inode %d). Something moved under the sweep while it was running: a pathname is re-resolved from its "+
			"first component at every open, so a directory ANYWHERE above this artefact being replaced points the "+
			"same name at somewhere else entirely. Nothing was written at that name. Re-run the zeroize with "+
			"nothing else writing to the directory the appliance was pointed at",
			t.display, got.dev, got.ino, t.want.dev, t.want.ino)
	}
	return nil
}

func shredTarget(t destructionTarget) error {
	var causes []error

	f, err := t.openForWrite()
	switch {
	case err == nil:
		if fi, statErr := f.Stat(); statErr != nil {
			// OBLIGATION 12: a bound that must be decided about the object cannot be decided about an
			// object that cannot be examined. This RETURNS rather than joining causes — it used to fall
			// through to the unlink below, which is an artefact removed without being overwritten on the
			// strength of a question nobody could answer.
			_ = f.Close()
			return fmt.Errorf("%s: it was NOT destroyed — the destruction could not examine the object it "+
				"opened, so it cannot be established that these bytes are the mission's to overwrite: %w",
				t.display, statErr)
		} else if refusal := t.identityRefusal(fi); refusal != nil {
			// OBLIGATION 11, and it is FIRST because it is the narrowest claim: the other two ask what kind
			// of object this is, and this one asks whether it is the object at all. It does not repeal them
			// — a proof of identity is not a proof that the identified object is the mission's to destroy.
			_ = f.Close()
			return refusal
		} else if refusal := descriptorRefusal(t.display, fi); refusal != nil {
			_ = f.Close()
			return refusal
		} else if refusal := overwriteInfeasible(t.display, fi); refusal != nil {
			// OBLIGATION 8 (gates/zeroize-staging/CONTRACT.md §9): an artefact this destruction cannot
			// process is a REFUSAL THAT NAMES IT, and the one thing it may not be is a dead appliance.
			//
			// IT RETURNS BEFORE THE UNLINK, and that is the whole reason this branch is here rather than
			// in the causes list: an entry removed without its bytes being overwritten is 24STAGE-P2 —
			// the directory entry goes, the plaintext stays on the medium, and nothing is left to name.
			// Refusing means leaving it exactly where it is and SAYING SO.
			_ = f.Close()
			return refusal
		} else if fi.Size() > 0 {
			if oerr := overwriteInWindows(f, fi.Size()); oerr != nil {
				causes = append(causes, oerr)
			}
		}
		if cerr := f.Close(); cerr != nil {
			causes = append(causes, fmt.Errorf("closing it after the overwrite failed: %w", cerr))
		}
	case openRefusedALink(err):
		// OBLIGATION 11, and the kernel is the one that decided it: the open was declined because the final
		// component IS a symlink. Asked of the error rather than of a second lstat on purpose — an
		// lstat-then-open is two decisions about two different objects with a window in between.
		//
		// A DANGLING link takes this branch too (measured: ELOOP, not ENOENT), and that is the outcome to
		// want. This function cannot tell a dangling link from one leading out of the directory the
		// appliance was pointed at without following it, and the whole finding is that following it is what
		// it must not do.
		return fmt.Errorf("%s: is a SYMLINK%s — the destruction was pointed at a NAME, and a name is not the "+
			"plaintext it names. It was NOT followed (whatever is at the far end is untouched), NOT "+
			"overwritten and NOT unlinked, and this path is NOT reported clean: if the corpus was written "+
			"THROUGH this link, the mission's plaintext is on durable storage where the zeroize will never "+
			"reach it. Remove the link, or point the appliance at a directory the product owns",
			t.display, readlinkForOperator(t.display))
	case openFoundNothingWritable(err):
		// OBLIGATION 12 where the object never yields a descriptor at all: a named pipe with no reader, or
		// a device node with nothing behind it. Without O_NONBLOCK this branch does not exist because the
		// open NEVER RETURNS — measured, 8s and unbounded, at the exact name provision_ingest.go constructs.
		// It is refused rather than removed for the same reason as everything else here: nothing has been
		// overwritten, so nothing may be unlinked.
		return fmt.Errorf("%s: could not be opened for writing at all (%w) — it is not a regular file, so it "+
			"is not the mission's plaintext and this destruction may neither overwrite nor remove it. The "+
			"path cannot be certified free of mission plaintext while it is there: take it out of the "+
			"directory the appliance was pointed at", t.display, err)
	case errors.Is(err, fs.ErrNotExist):
		// Nothing here. Absent is the outcome this function exists to produce, so it is not a failure —
		// but it is not TAKEN ON TRUST either: the Lstat below is what decides.
		//
		// Through the pin this reading is SOUND rather than merely conventional, which is the part worth
		// keeping: an entry whose directory was swapped away reports an ESCAPE and not an absence (measured —
		// os.Root's refusal does not satisfy errors.Is(err, fs.ErrNotExist)), so it cannot land here. A
		// pathname-resolved open cannot tell those two apart, and reading the second as the first is exactly
		// how 24STAGE-P3's obligation 2 was violated one layer up.
	case t.root != nil:
		// OBLIGATION 11, and this branch exists only when something CLASSIFIED this object. The open failed
		// for a reason that is not absence, so the destruction could not reach the object it was told about —
		// whether because a component of the path no longer leads there, or because the object cannot be
		// opened at all. Either way it is refused, NAMED, and NOT unlinked.
		//
		// IT RETURNS BEFORE THE UNLINK, for the reason every other refusal here does: this name may now
		// resolve to something the traversal never admitted, and unlinking it would be a deletion the
		// destruction cannot account for. The path-based branch below keeps its own behaviour, because there
		// nothing was classified and the unlink is still the honest next attempt.
		return fmt.Errorf("%s: it was NOT overwritten and NOT removed — the destruction could not reach the "+
			"object the traversal classified: %w.\n\nA pathname is re-resolved from its first component at "+
			"every open, so this name is only the artefact that was admitted for as long as every directory "+
			"above it still leads there. The staging directory is NOT certified clean. Re-run the zeroize with "+
			"nothing else writing to the directory the appliance was pointed at", t.display, err)
	default:
		causes = append(causes, fmt.Errorf("could not open it to overwrite the plaintext: %w", err))
	}

	if rerr := t.remove(); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
		causes = append(causes, fmt.Errorf("could not unlink it: %w", rerr))
	}

	// Lstat, not Stat: what has to be gone is the DIRECTORY ENTRY, and a dangling symlink left by a
	// partial removal is not an absence (the same distinction gates/provision-dek row 6 turns on).
	//
	// AND THIS IS THE ORACLE, WHICH IS WHY IT GOES THROUGH THE PIN TOO. It is the line that decides the
	// verdict whatever the attempts above said, so it is the third and most consequential of the three
	// re-derivations 24STAGE-P7 names: a fix that closed only the open would leave THIS call reading a
	// foreign object and answering nil about it — "the mission's plaintext is gone" asserted on the strength
	// of a stat of somebody else's file.
	present, serr := t.entryPresent()
	switch {
	case serr != nil:
		return fmt.Errorf("%s: it cannot be confirmed gone: %w", t.display, errors.Join(append(causes, serr)...))
	case !present:
		return nil // observed absent: whatever the attempts above said, the plaintext is not there
	}
	return fmt.Errorf("%s IS STILL THERE after the shred: %w", t.display,
		errors.Join(append(causes, errors.New("the plaintext survived the destruction"))...))
}

// descriptorRefusal decides whether the OBJECT the overwrite is about to write is the mission's plaintext to
// destroy, and returns the refusal when it cannot be shown to be. It is obligation 12
// (gates/zeroize-plaintext/CONTRACT.md §6, OPEN-FINDINGS 24STAGE-P6).
//
// IT TAKES THE FileInfo OF THE OPEN DESCRIPTOR, NEVER A PATH, and the signature is the property: fi comes
// from f.Stat() — fstat(2) on the fd the overwrite will use — so there is no window between the object being
// EXAMINED and the same object being written. Deciding this on the path is the defect one layer up in a
// different disguise: every property containmentRefusal asks about an entry, it asks of an os.Lstat taken
// during a traversal, which is sound there only because the traversal is also what hands the path on.
//
// [RETRACTED 2026-07-30] The sentence above used to read "no window between the object being CLASSIFIED and
// the same object being written", and stated as a fact it does not establish — OPEN-FINDINGS 24STAGE-P7 (HIGH,
// prover pass 42). What an fstat proves is that the answers here describe THE DESCRIPTOR THIS CALL HOLDS. It
// says nothing about whether that descriptor is the object some earlier traversal classified, because the
// pathname in between was re-resolved from its first component: measured, an intermediate directory swapped
// after the scan handed this function a descriptor for the operator's own file — regular, one name, every
// question below answered perfectly. Obligation 11 (gates/zeroize-staging/CONTRACT.md §12) is what closes that,
// and it is identityRefusal plus the pinned root, not this function.
//
// WHY IT CANNOT BE REPLACED BY O_NOFOLLOW, and it is measured rather than argued (prover pass 41): a HARD
// LINK is not a symlink. There is nothing to follow, O_NOFOLLOW opens it happily, and the entry is a bona
// fide regular file with one perfectly ordinary path whose bytes simply also have a name outside anything
// this destruction was pointed at. Overwriting it lands crypto/rand on every one of those names.
//
// AND WHY O_NOFOLLOW CANNOT BE REPLACED BY THIS: an fstat on a descriptor obtained by FOLLOWING a link
// reports nlink=1 dev=16777230 regular=true, because IT DESCRIBES THE TARGET. The descriptor looks perfectly
// legitimate; the bound is decided about the wrong object. Both, or neither is worth having.
//
// The three refusals are one sentence in three forms, and it is containmentRefusal's: an artefact that
// cannot be SHOWN to be the mission's is left exactly where it is and named. Not overwritten and NOT
// unlinked — gates/zeroize-staging/CONTRACT.md §7 forecloses the alternative, because bytes left readable at
// a second name are, from inside the product, indistinguishable from the mission's own corpus.
func descriptorRefusal(path string, fi os.FileInfo) error {
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s: the destruction opened it and it is a %s, not a regular file — it is not the "+
			"mission's plaintext, so it was NOT overwritten and NOT removed. The path cannot be certified "+
			"free of mission plaintext while it is there: take it out of the directory the appliance was "+
			"pointed at", path, entryKindName(fi.Mode()))
	}
	names, ok := hardLinkCount(fi)
	if !ok {
		return fmt.Errorf("%s: is a regular file whose NUMBER OF NAMES cannot be read on this platform, so "+
			"it cannot be shown that overwriting it would destroy only the mission's copy — it was NOT "+
			"overwritten and NOT removed. \"I could not establish it\" is never \"it is gone\"", path)
	}
	if names > 1 {
		return fmt.Errorf("%s: is a regular file with %d names (hard links), so these bytes are reachable "+
			"from somewhere this destruction is not scoped to — it was NOT overwritten and NOT removed. "+
			"Overwriting it would land random bytes on every other name for it, wherever on the box those "+
			"are; unlinking only this name would leave the bytes readable at a name the product cannot tell "+
			"apart from the mission's own corpus. Remove the extra name, or point the appliance at a "+
			"directory the product owns", path, names)
	}
	return nil
}

// readlinkForOperator renders " to \"<target>\"" for a refusal's message, or "" when the target cannot be
// read. It is DESCRIPTION ONLY — obligation 11's decision was already made by the kernel declining the open,
// and nothing here may depend on this answer. A refusal that names a path the operator can go and look at is
// the difference between an instruction and a 500 (gates/zeroize-shred/CONTRACT.md Forbidden #4).
func readlinkForOperator(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf(" to %q", target)
}

// shredWindowBytes is how much of an artefact the overwrite holds in memory at once. It is a bound on the
// WORKING SET, not on the artefact: everything is still overwritten, one window at a time, and a 10 GB
// corpus costs the same megabyte as a 40-byte one.
//
// The constant itself is unobserved — obligation 5 bounds SCALING (peak allocation O(1) in fi.Size()), so
// any fixed window satisfies it, and the gate measures the difference between a 64 KiB artefact and a
// 512 MiB one rather than the number. 1 MiB is a syscall-efficiency choice and nothing more.
const shredWindowBytes = 1 << 20

// overwriteInWindows fills the file with random bytes through a FIXED buffer and flushes once at the end.
//
// It allocates min(size, shredWindowBytes) rather than a flat window, so the RAM-scratch work.db — the
// input this helper was originally written for, and usually tens of kilobytes — does not cost a megabyte
// to destroy. Peak allocation is bounded by the constant either way, which is the property.
//
// One error ends it, and the caller reports it: a partial overwrite followed by an unlink is worse than a
// reported failure, and the Lstat oracle downstream still has the last word on whether anything is left.
func overwriteInWindows(f *os.File, size int64) error {
	window := int64(shredWindowBytes)
	if size < window {
		window = size
	}
	buf := make([]byte, window)
	for off := int64(0); off < size; {
		n := size - off
		if n > int64(len(buf)) {
			n = int64(len(buf))
		}
		if _, rerr := io.ReadFull(rand.Reader, buf[:n]); rerr != nil {
			return fmt.Errorf("could not read random bytes for the overwrite (at offset %d of %d): %w", off, size, rerr)
		}
		if _, werr := f.WriteAt(buf[:n], off); werr != nil {
			return fmt.Errorf("the overwrite failed at offset %d of %d: %w", off, size, werr)
		}
		off += n
	}
	if serr := f.Sync(); serr != nil {
		return fmt.Errorf("the overwrite could not be flushed: %w", serr)
	}
	return nil
}

// overwriteInfeasible reports why this artefact's overwrite cannot be carried out on this volume, or nil
// when it can. It is obligation 8's "an artefact the destruction cannot process" made COMPUTABLE, and the
// contract's own sentence is the rule: A SIZE THE VOLUME CANNOT HOLD IS NOT A CORPUS; A SIZE IT CAN IS.
//
// The overwrite must write fi.Size() bytes over an artefact that currently occupies `allocated` of them,
// so the blocks it must NEWLY allocate are (size - allocated) — zero for every fully-allocated artefact,
// however large, and 4.5 PB for a file that has been truncated out to 1<<52 and occupies one block.
// A 10 GB corpus is therefore never refused, which is the anti-vacuity half that matters: refusing large
// artefacts would bring down provision_ingest.go, which shreds a prior run's COMPLETE ingested corpus at
// the start of every ingest, and a bound achieved by refusing to destroy is 24STAGE-P4's refusal used as
// an excuse (CONTRACT.md §9).
//
// WHY NOT A CONSTANT CEILING: any constant is either below a legitimate corpus (bricking the ingest path)
// or above nothing worth refusing. And why this matters at all once the overwrite is bounded in MEMORY:
// streaming an artefact whose apparent size the volume cannot hold fills the operator's disk and then
// fails, on the one irreversible path in the product, with no timeout anywhere on it. A refusal costs one
// statfs.
//
// A NUMBER THAT CANNOT BE READ IS NOT A REFUSAL HERE, and that is deliberate: this helper's ordinary input
// is the product's own working DB, and declining to destroy plaintext because a statfs failed is the wrong
// direction for the one function whose job is to make plaintext stop existing. The staging traversal — the
// path where the artefacts are OPERATOR-supplied — takes the other answer and refuses what it cannot
// establish (see stagingScan).
func overwriteInfeasible(path string, fi os.FileInfo) error {
	if !fi.Mode().IsRegular() || fi.Size() <= 0 {
		return nil
	}
	allocated, aok := allocatedBytes(fi)
	available, vok := availableBytes(path)
	if !aok || !vok {
		return nil
	}
	if need := fi.Size() - allocated; need > available {
		return fmt.Errorf("%s: the overwrite cannot be carried out and the artefact was NOT destroyed: it "+
			"claims %d bytes and occupies %d, so overwriting it would have to write %d bytes that this "+
			"volume cannot hold (%d available). It was left where it is and NOT unlinked — unlinking without "+
			"overwriting leaves the plaintext on the medium with nothing left to name it. If this is the "+
			"mission's corpus, make room and re-run; if it is a sparse file that is not the product's, take "+
			"it out of the path the appliance was pointed at",
			path, fi.Size(), allocated, need, available)
	}
	return nil
}

// ShredCorpusFile overwrites-then-removes a sqlite corpus DB and its plaintext sidecars. It is the
// exported form of shredDBFiles for a caller OUTSIDE this package that must destroy a plaintext corpus
// file it is done with — specifically the SEALED online-reopen path (Q2, 24PROV-P1): once the ingested
// plaintext staging corpus has been sealed into the mission's at-rest store, the staging plaintext must
// not survive on durable storage (docs/00 §3).
//
// Its error is never discarded: it names every path that was still there afterwards. It returns nil IF
// AND ONLY IF nothing remains at path or at any of its sidecars
// (gates/zeroize-plaintext/CONTRACT.md §3).
func ShredCorpusFile(path string) error { return shredDBFiles(path) }

// shredDBFiles shreds the sqlite DB file AND its plaintext sidecars. sqlite writes pages to a
// rollback journal (`-journal`) or WAL (`-wal`/`-shm`), so shredding only the main file leaves
// recoverable plaintext in the sidecar — the crypto-shred hole this closes. A file that is absent is
// silently skipped (shredFile handles a missing file); a file that could not be destroyed is NOT.
//
// EVERY path is attempted, including the ones after a failure, and only then is the report assembled —
// the same rule core/cryptoshred applies to the halves one layer up, for the same reason: a WAL that
// cannot be unlinked is not a reason to leave the -shm sitting beside it, and the refusal cannot name
// every survivor unless every path was tried.
func shredDBFiles(path string) error {
	var survivors []error
	for _, p := range dbWorkingSet(path) {
		if err := shredFile(p); err != nil {
			survivors = append(survivors, err)
		}
	}
	return errors.Join(survivors...)
}

// WorkingPlaintextGone reports whether ANYTHING remains at workPath or at any of its sqlite sidecars.
// It is an INDEPENDENT observation (gates/zeroize-plaintext/CONTRACT.md §3, Forbidden #2): it must not
// consult, cache or be derived from whatever the destruction returned, and it must be able to DISAGREE
// with it. That is why it re-reads the filesystem rather than being handed a result — "Scrub returned"
// is precisely the evidence 24ZERO-P3 is about no longer accepting.
//
// It reports (false, nil) for something still present, and a non-nil error when it cannot tell — which is
// never "it is gone". It never returns (true, err). This is the direction in which being wrong is
// unrecoverable: a confirm boundary that answers {"zeroized":true} because it could not look is worse
// than one that answers nothing.
func WorkingPlaintextGone(workPath string) (bool, error) {
	var unknown []error
	var present []string
	for _, p := range dbWorkingSet(workPath) {
		// os.Lstat for the same reason shredFile uses it: absence is a property of the directory entry.
		if _, err := os.Lstat(p); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			unknown = append(unknown, fmt.Errorf("%s: cannot tell whether the plaintext is still there: %w", p, err))
			continue
		}
		present = append(present, p)
	}
	if len(unknown) > 0 {
		return false, errors.Join(unknown...) // "I cannot tell" is never "it is gone"
	}
	if len(present) > 0 {
		return false, nil
	}
	return true, nil
}

// SealedDB backs a sqlite database with a file that is ENCRYPTED AT REST under the
// per-mission key (crypto-shred, architecture §6). sqlite must read plaintext to
// query, so while a mission is active the DB is a working plaintext file; Seal
// re-encrypts it to the sealed file and scrubs the working copy, so at rest ONLY
// ciphertext remains. Zeroize destroys the key, making the sealed file unrecoverable
// — the real mission data, not a stand-in, is what becomes ciphertext.
type SealedDB struct {
	sealedPath string
	workPath   string
	key        *MissionKey
	// closeDB closes the sqlite connection over the working file, set when a store is opened on it.
	// Scrub calls it FIRST: shredding while sqlite is still open lets the eventual close flush cached
	// plaintext pages back to disk, undoing the shred. Close the handle, then overwrite the files.
	closeDB func() error
	// recordMark reports the served store's record high-water mark, and whether it has one (24SPILL-P25,
	// gates/seal-checkpoint). Seal calls it to attest how far the record had got — IN MEMORY, because the
	// working DB it is about to encrypt is the artefact the attacker rewrote. See seal_checkpoint.go.
	//
	// It is a func and not a value for bindStore's reason one field up: an online corpus reopen replaces the
	// served *Store, and a value captured at open would go on describing a store that is no longer serving.
	recordMark func() (recordCheckpoint, bool)
	// checkpoint is what the sealed store this SealedDB was opened FROM attested, and whether it carried
	// anything at all. Set by OpenSealedDB at the decrypt; read by OpenSealed once the working store is up
	// and there is a record to compare it against.
	checkpoint        recordCheckpoint
	checkpointCarried bool
	// generation is the mission generation this SealedDB is CONTINUING FROM (24SPILL-P27,
	// gates/seal-generation): the value the sealed store carried, once it has been checked against the
	// commitment beside it, or 0 for a cold provision and for a store sealed before that commit. Seal
	// advances it and writes the advanced value into both artefacts.
	//
	// It is held HERE and not re-read from either file at Seal, for the same reason recordMark is taken from
	// memory: the two writes have to be one decision. A generation re-derived at Seal from the artefact on
	// disk would be a generation an attacker who edited that artefact chose.
	generation int64
	// corpusMark reports the served store's corpus attestation, and whether it has one (24SPILL-P28,
	// gates/seal-corpus). Seal calls it to attest what the corpus was when it was PROMOTED — IN MEMORY,
	// because the working DB it is about to encrypt is the artefact a scratch writer rewrote. See
	// seal_corpus.go.
	//
	// A func and not a value for recordMark's reason one field up: an online corpus reopen replaces the
	// served *Store, and a value captured at open would go on describing a corpus that is no longer there.
	corpusMark func() (corpusCheckpoint, bool)
	// corpusCheckpoint is what the sealed store this SealedDB was opened FROM attested about its corpus, and
	// whether it attested anything at all. Set by OpenSealedDB at the decrypt; read by OpenSealed once the
	// working store is up and there is a corpus to compare it against.
	corpusCheckpoint corpusCheckpoint
	corpusCarried    bool
	// imageFoldIn reports whether the served store's write-ahead log was folded into the file this Seal is
	// about to read, and what was done when it could not be (24SPILL-P37, gates/seal-image). Seal calls it
	// to decide WHICH BYTES TO SEAL and to compose the operator's sentence when the answer is bad.
	//
	// A func and not a value for recordMark's reason two fields up, and read at Seal rather than at Close
	// because Store.Close cannot report it: an error out of Store.Close skips the seal, the shred and the
	// teardown, which is 24SPILL-P36/-P37 §2 P3.
	imageFoldIn func() (walFoldIn, bool)
}

// bindStore registers the sqlite closer so an emergency Scrub closes the connection before shredding.
func (s *SealedDB) bindStore(closeDB func() error) { s.closeDB = closeDB }

// bindRecordMark registers the served store's high-water mark reader, which is what Seal attests
// (24SPILL-P25). It is separate from bindStore because the two are different claims — one is how to close
// the file, the other is what the record reached — and folding them into one call would make forgetting the
// second invisible at the call site.
func (s *SealedDB) bindRecordMark(mark func() (recordCheckpoint, bool)) { s.recordMark = mark }

// bindImageFoldIn registers the served store's account of whether its write-ahead log reached the file
// (24SPILL-P37). Separate from bindStore and bindRecordMark for bindRecordMark's own reason: it is a third
// distinct claim — how to close the file, what the record reached, and whether the file IS the database —
// and folding any of them together would make forgetting one invisible at the call site.
func (s *SealedDB) bindImageFoldIn(fold func() (walFoldIn, bool)) { s.imageFoldIn = fold }

// sealedCheckpoint reports what the store this SealedDB was opened from attested about its record, and
// whether it attested anything (a store sealed before 24SPILL-P25 carries nothing — see decodeSealEnvelope).
func (s *SealedDB) sealedCheckpoint() (recordCheckpoint, bool) {
	return s.checkpoint, s.checkpointCarried
}

// unreadableStoreRefusal is what OpenSealedDB returns when the sealed store IS PRESENT and does not open —
// 0 bytes, truncated, garbage, or a key that is not this mission's (OPEN-FINDINGS 24SPILL-P39,
// gates/seal-space/CONTRACT.md §2 P3).
//
// ⭐ THE STANDARD IT HAS TO REACH IS THE PRODUCT'S OWN ANSWER TO THE REMOVED CASE. absentStoreRefusal names
// the commitment beside the store, says WHAT THIS MEANS and gives a RECOVERY, because a mission that was
// sealed here is a fact the box can still establish once the ciphertext is gone. That fact is just as
// establishable when the ciphertext is present and unreadable — and the branch that handled it consulted
// nothing and accused the key. A worse state was answered worse.
//
// 🚨 IT IS NOT absentStoreRefusal AND IT MUST NEVER BECOME IT (CONTRACT §3.7). Routing an empty store into
// the absent branch would report the mission REMOVED when it is present and destroyed — 24SPILL-P24's
// conflation from the other side — and gates/seal-absence's seam ("I could not tell is not evidence") stays
// exactly where it is. This is an ADDITION on the arm where the artefact demonstrably exists.
//
// ⚠️ AND IT MUST NOT ACCUSE THE KEY WHEN THE KEY IS FINE, WITHOUT LOSING THE ACCUSATION WHEN IT IS NOT
// (docs/00 §3, CONTRACT §3.8). The discriminator is the commitment, and it is EVIDENCE rather than
// classification: the commitment is sealed under the SAME mission key, so a commitment that opens is a
// demonstration — in this run, on this box — that the key this process holds is the mission's, which leaves
// the store as the damaged half. A commitment that does not open under it either is the wrong-key case and
// says so. The wrong-key refusal keeps working; what stops happening is the two being answered by one
// sentence.
func unreadableStoreRefusal(sealedPath string, key *MissionKey, size int64, derr error) error {
	// The literal that gates/seal-absence's g-abs-b greps for, and the sentence that was right about the
	// wrong-key case all along. It is the FIRST clause of every answer below, so nothing that used to be
	// reported has stopped being reported.
	base := fmt.Errorf("cannot decrypt sealed store (wrong or destroyed key): %w", derr)
	commitment := commitmentPathFor(sealedPath)

	// what the artefact's SIZE is positive evidence of, when it is evidence of anything. A 0-byte sealed
	// store is not a ciphertext that failed to authenticate: it is a file a truncating write opened and
	// never filled, which is exactly what 24SPILL-P39 produced before the publish became whole-or-nothing.
	state := fmt.Sprintf("PRESENT at %d bytes and it did not open", size)
	if size == 0 {
		state = "PRESENT and EMPTY — 0 bytes, which is not a ciphertext this box ever wrote: a sealed store " +
			"is never zero-length, so this is a write that opened the file and did not finish"
	}

	// ⚠️ THE RESULT IS BOUND AS `attested` RATHER THAN UNDER OpenSealedDB'S OWN NAME FOR IT, AND THAT IS
	// MEASURED RATHER THAN STYLISTIC. gates/seal-generation's g-gen-a-the-comparison-is-deleted mutates that
	// binding in OpenSealedDB and then asserts, by grep of the whole FILE, that the old spelling is gone. A
	// second copy of it anywhere in seal_db.go — including inside a comment, which is how this was measured —
	// makes that mutant report "did not apply" over a tree it applied to perfectly. H-r10-1's COUNT COLLISION
	// class, and ⭐ IT IS THE OVER-APPLY SELF-CHECK THAT ROTS, NOT THE MUTATION (REVIEW-r74).
	attested, rerr := readSealCommitment(sealedPath, key)
	switch {
	case rerr != nil:
		return fmt.Errorf("%w\n"+
			"THE SEALED STORE %q IS %s, AND THE MISSION COMMITMENT AT %q DOES NOT OPEN UNDER THIS KEY EITHER: "+
			"%v\n"+
			"WHAT THIS MEANS: both artefacts of this mission refuse the same key, so the key this process is "+
			"holding is the common factor — this is the mission key of a different mission, a rotated key, or "+
			"a destroyed one. It is NOT evidence that the artefacts are damaged, and this refusal changes "+
			"nothing at this path.\n"+
			"RECOVERY: boot this path with the mission key it was sealed under. If that key is gone the "+
			"mission is unrecoverable by anyone, which is what crypto-shred zeroize means (docs/00 §3) — the "+
			"box is then re-missioned by removing %q and %q together, and only an operator may decide that.",
			base, sealedPath, state, commitment, rerr, sealedPath, commitment)

	case !attested.present:
		return fmt.Errorf("%w\n"+
			"THE SEALED STORE %q IS %s, AND THERE IS NO MISSION COMMITMENT AT %q.\n"+
			"WHAT THIS MEANS: nothing on this box says a mission was ever sealed at this path, so what is here "+
			"is either an artefact from before this appliance published commitments, or a file something else "+
			"put there. This refusal does not destroy it.\n"+
			"RECOVERY: if this is not a mission, remove %q and the box provisions cleanly at this path. If it "+
			"IS one, boot it with its own mission key — do not remove it, because with no commitment beside it "+
			"there would be nothing left to say it existed.",
			base, sealedPath, state, commitment, sealedPath)

	default:
		return fmt.Errorf("%w\n"+
			"THE SEALED STORE %q IS %s — AND THE MISSION COMMITMENT AT %q OPENED UNDER THIS SAME KEY, at "+
			"generation %d.\n"+
			"⭐ SO THE KEY IS NOT THE FAULT: this process just decrypted the artefact beside the store with it. "+
			"A mission WAS sealed at this path and the ciphertext holding it is the half that is damaged — a "+
			"failed or interrupted write, a full volume, or something that was not this appliance rewriting "+
			"the file.\n"+
			"WHAT THIS MEANS: the mission's corpus and its authenticated record are in that ciphertext and this "+
			"refusal does not recover them — nothing can; what it recovers is the TRUTH that they existed, at "+
			"generation %d, and that the key you hold is theirs (24SPILL-P39, docs/00 §3 \"the system reports "+
			"its own truth\").\n"+
			"RECOVERY: this is the state docs/02 L5.6's recovery shell exists for (Repair / Restart / Zeroize, "+
			"always alive, no terminal); L5.6 is Track B and not built, so today it is an operator action at "+
			"the box. If you hold a copy of %q from before the damage, restore it — the commitment at "+
			"generation %d tells you which seal it must be. To start a NEW mission at this path instead, "+
			"remove %q and %q together; removing only one is the state this refusal is reporting.",
			base, sealedPath, state, commitment, attested.gen, attested.gen, sealedPath, attested.gen,
			sealedPath, commitment)
	}
}

// OpenSealedDB prepares a working DB from an encrypted sealed file. If the sealed file
// exists it is decrypted to the working path (GCM auth fails for the wrong/destroyed
// key — so a zeroized mission cannot be reopened). If not, a fresh working DB is used.
//
// THE CIPHERTEXT READ IS BOUNDED, AND THIS IS THE READ THE FINDING IS ABOUT (OPEN-FINDINGS 24COST-P2,
// gates/bounded-read/CONTRACT.md §1 site 1). MEASURED by the prover over a size-tampered sealed store —
// 1 PiB apparent, one block allocated: `PANIC: makeslice: cap out of range`, out of THE SEAL TRIPWIRE'S OWN
// READ, on the BOOT PATH under superd/launchd KeepAlive. gates/L2.3 tampers with this artefact's CONTENT in
// seven arms and every one of them refuses correctly; no fixture had ever varied its apparent SIZE, because
// "is it a valid ciphertext" is scale-invariant exactly as 24STAGE-P5 recorded "is it gone" to be.
//
// THE BOUND IS THE VOLUME THE PLAINTEXT LANDS ON, not a constant, and the argument is readStagedCorpus's
// unchanged: the ciphertext is decrypted and written to workPath, which lives on a RAM disk this process
// already made, so free space there is memory the box has committed and proven it has. One statfs answers
// both questions. A constant would either brick a legitimate mission or refuse nothing worth refusing.
//
// When the bound cannot be established the open REFUSES rather than reading, and it does NOT fall through to
// the fresh-working-DB branch: "I could not read the free space" is not "there is no sealed mission", and
// answering it that way opens a mission over a store sealed under a DEK this process is about to stop being
// able to reach. That is 24PROV-P4's conflation, one artefact along.
func OpenSealedDB(sealedPath, workPath string, key *MissionKey) (*SealedDB, error) {
	s := &SealedDB{sealedPath: sealedPath, workPath: workPath, key: key}
	bound, ok := availableBytes(filepath.Dir(workPath))
	if !ok {
		return nil, fmt.Errorf("knowledge: sealed store %q: the free space on the mission's working volume "+
			"could not be read, so it cannot be shown that reading this store is something this box can carry "+
			"out, and it was NOT read. \"I could not establish it\" is not permission to allocate whatever size "+
			"the artefact claims, and it is not evidence that there is no mission here either", sealedPath)
	}
	ct, err := artefact.ReadWhole(sealedPath, bound)
	switch {
	case err == nil:
		pt, derr := Decrypt(key, ct)
		if derr != nil {
			// ⭐ AND A PRESENT-BUT-UNREADABLE ARTEFACT IS DIAGNOSED AT LEAST AS WELL AS A REMOVED ONE
			// (OPEN-FINDINGS 24SPILL-P39, gates/seal-space §2 P3). This return was the whole of the answer:
			// the box told the operator their KEY was wrong or destroyed, over the one artefact in the pair
			// that was fine, for a fault the DISK had — while the commitment lying beside it, which is
			// positive evidence that a mission WAS sealed at this path, was never consulted on this path at
			// all. Remove the same artefact instead and the operator gets absentStoreRefusal in full.
			return nil, unreadableStoreRefusal(sealedPath, key, int64(len(ct)), derr)
		}
		// THE CHECKPOINT RIDES IN THE PLAINTEXT, AHEAD OF THE DATABASE IMAGE (OPEN-FINDINGS 24SPILL-P25,
		// gates/seal-checkpoint). It is split off here and NOT written to the working path: what sqlite opens
		// is the database image exactly as the previous Seal read it. The comparison happens in OpenSealed,
		// once there is a record to compare it against — this function has no store.
		//
		// A malformed header is an ERROR and not a fall-through to "no checkpoint". That direction is the one
		// this package has already been wrong in once: an artefact that demonstrably exists and cannot be read
		// is never an absence (24SPILL-P24, missionWasSealedHere's own rule one file over).
		cp, gen, carried, dbImage, cerr := decodeSealEnvelope(pt)
		if cerr != nil {
			return nil, cerr
		}
		s.checkpoint, s.checkpointCarried = cp, carried

		// AND WHAT IT ATTESTED ABOUT THE GROUND TRUTH THAT RECORD POINTS AT (OPEN-FINDINGS 24SPILL-P28,
		// gates/seal-corpus). The corpus attestation rides in its OWN frame INSIDE the database image the
		// record's envelope carries — seal_corpus.go records why inside and not beside it — so it is split
		// off here, from the image that call just returned, and what remains is what sqlite opens.
		//
		// A malformed corpus frame is an ERROR and not a fall-through to "no attestation", for the reason the
		// header above is one: an artefact that demonstrably exists and cannot be read is never an absence
		// (24SPILL-P24). An image carrying NO corpus magic is a store sealed before this commit, and it opens.
		ccp, ccarried, image, ccerr := decodeCorpusEnvelope(dbImage)
		if ccerr != nil {
			return nil, ccerr
		}
		s.corpusCheckpoint, s.corpusCarried = ccp, ccarried
		dbImage = image

		// AND WHICH GENERATION OF THIS MISSION THIS CIPHERTEXT IS, CHECKED AGAINST THE ARTEFACT BESIDE IT
		// (OPEN-FINDINGS 24SPILL-P27, gates/seal-generation). One `cp` aside and one `cp` back put an older
		// ciphertext of this same mission at this path and the box served it, three authenticated rows short,
		// with every artefact at rest intact and valid. The header this function just decoded cannot see that
		// — it travelled inside the file that was replaced, so it agrees with the replacement.
		//
		// ⭐ EVIDENCE THAT TRAVELS INSIDE THE ARTEFACT IT CERTIFIES CANNOT DETECT THE REPLACEMENT OF THAT
		// ARTEFACT. What the comparison needs is the OTHER artefact, and checkSealGeneration is the whole
		// decision.
		//
		// IT IS ANSWERED HERE, AND BEFORE THE WORKING FILE IS WRITTEN, for two reasons. The generation is a
		// question about ARTEFACTS and needs no record, so unlike checkSealedRecord it can be answered before
		// anything is decrypted onto the scratch — a refusal at this point has landed no mission plaintext
		// anywhere. And its refusal leaves OpenSealed through the exit that already exists for this call, so
		// it adds no `return` to that function: gates/bounded-read's g-br-c and g-br-g self-check an EXACT
		// LINE COUNT of the teardown idiom there, and 24SPILL-P25's fifth exit already had to be spelled
		// around them (sealed_open.go's own comment records the two ROTTED reports it cost).
		reading, rerr := readSealCommitment(sealedPath, key)
		if rerr != nil {
			// AND THIS REFUSAL HAS A WAY BACK (24SPILL-P29, gates/seal-repair). The companion is there and
			// unusable — 96 random bytes over a 106-byte file is one `create` and removes nothing — while the
			// store beside it has just decrypted under this mission's key and told us which generation it is.
			// `gen` is that value, and it is the whole of what the repair needs, which is why the mark is taken
			// HERE and not by classifying the refusal's text at the boot seam.
			//
			// readSealCommitment's OTHER caller is deliberately not marked: missionWasSealedHere runs on the
			// ABSENT-store path, where the mission is already gone and republishing a commitment would recover
			// nothing while making a cold provision over a destroyed record look like a repair.
			return nil, repairable(fmt.Errorf("%w\n%s", rerr, generationRecoveryRoute(sealedPath)),
				sealedPath, gen)
		}
		if gerr := checkSealGeneration(sealedPath, gen, reading); gerr != nil {
			return nil, gerr
		}
		// The generation this mission continues from is the CHECKED value — the store's own, having been put
		// beside the commitment's — exactly as adoptRecordMark installs the checked record mark one file over.
		s.generation = gen

		if werr := os.WriteFile(workPath, dbImage, 0o600); werr != nil {
			return nil, werr
		}
	case errors.Is(err, fs.ErrNotExist):
		// errors.Is, NOT os.IsNotExist: the legacy predicate unwraps *PathError and nothing else, so it reads
		// ANY wrapped ENOENT as "not absent" and would send an absent sealed store down the default arm.
		// ReadWhole returns the open's *PathError unwrapped for exactly this reason, but a caller's
		// discriminator must not depend on that — the one that unwraps is the one to use.
		//
		// AND THE CIPHERTEXT'S ABSENCE IS ONLY HALF THE EVIDENCE (OPEN-FINDINGS 24SPILL-P24,
		// gates/seal-absence). This arm used to be the whole decision, and it decided "there is no mission
		// here" from the one fact an attacker needs no key, no DEK, no SQL and no decryption to arrange:
		// whether a file is present in a directory they can write. One unlink over a keyed mission with
		// three authenticated record rows returned openErr=<nil> rows=0 verifyErr=<nil> — the box came up
		// clean over a destroyed audit trail, and store.go's schema comment had discharged 24REC-P3's whole
		// DROP-recursion onto this very branch. The other half is the mission commitment published at every
		// successful Seal: a cold open needs POSITIVE evidence that nothing was ever sealed here, and
		// "I could not tell" is not that evidence either.
		sealedBefore, cerr := missionWasSealedHere(sealedPath, key)
		if cerr != nil {
			return nil, cerr
		}
		if sealedBefore {
			return nil, absentStoreRefusal(sealedPath)
		}
		_ = os.Remove(workPath) // no stale plaintext
	default:
		fi, statErr := os.Stat(sealedPath)
		if statErr != nil {
			return nil, absentStoreRefusal(sealedPath)
		}
		var cause error
		switch {
		case !fi.Mode().IsRegular():
			cause = fmt.Errorf("the path %q is occupied by a %s, not a regular file — the sealed store "+
				"cannot be read from this path in its current state", sealedPath, fi.Mode().Type())
		case fi.Size() > bound:
			cause = fmt.Errorf("the sealed store claims %d bytes and the scratch volume has %d bytes "+
				"available — it is too large to read on this host in its current state. The store has "+
				"NOT been diagnosed as absent or removed; if this is a sparse file, the ciphertext may "+
				"still be intact and may open on a host with a larger scratch", fi.Size(), bound)
		default:
			cause = fmt.Errorf("the sealed store (%d bytes) was present but could not be read (%T)", fi.Size(), err)
		}
		return nil, unreadableStoreRefusal(sealedPath, key, fi.Size(), cause)
	}
	return s, nil
}

// WorkPath is where the sqlite store opens (the decrypted working DB).
func (s *SealedDB) WorkPath() string { return s.workPath }

// retargetWork repoints the working-DB path this SealedDB seals at rest. An online corpus reopen
// (SealedStore.ReopenCorpus, Q2/24PROV-P3) builds the new served store on a FRESH working file so a failed
// reopen never tears down the old one; once that new file becomes the served store the deferred Seal must
// capture IT, not the now-shredded old path. Both paths live on the same RAM-backed scratch.
func (s *SealedDB) retargetWork(newPath string) { s.workPath = newPath }

// publishSealedCiphertext makes the mission's new ciphertext visible at sealedPath WHOLE OR NOT AT ALL
// (OPEN-FINDINGS 24SPILL-P39, gates/seal-space/CONTRACT.md §2 P1 and §3.1).
//
// 🚨 THIS CALL SITE WAS `os.WriteFile(s.sealedPath, ct, 0o600)`, WHICH IS `O_CREATE|O_WRONLY|O_TRUNC`: THE
// TRUNCATION HAPPENS FIRST AND UNCONDITIONALLY. The only copy of the mission that is not on a RAM disk was
// released before a byte of its replacement had landed, so on a volume with no room the write then failed
// and Seal returned from that line — past the shred, past the commitment, past errors.Join — leaving a
// 0-byte file where the mission was. SealedStore.Close's teardown, unconditional since 8693f157 and
// correctly so, then detached the scratch and took the working plaintext too. ⭐ BOTH COPIES, with no
// attacker, no attack surface, no key and no signal of any kind. Measured by prover pass 107 on the
// product's own route: artefact 385 215 B → 0 B, scratch gone with a 10 694 656 B work.db on it, and the
// next boot answering "wrong or destroyed key" about a key that was fine.
//
// TEMP + SYNC + RENAME IN THE SAME DIRECTORY, and rename rather than the os.Link core/dekblob.Create chose
// one artefact over: dekblob must NEVER replace an existing blob and this must ALWAYS replace the previous
// ciphertext, so the primitive that refuses in the kernel is the wrong one here. That argument is already
// written out at publishCommitmentPlaintext — the COMMITMENT beside this store has been published this way
// since 24SPILL-P24, for exactly this reason, and the mission itself was the one artefact left without it.
//
// ⚠️ IT IS A SECOND COPY OF THAT CONSTRUCTION AND NOT A SHARED HELPER, and that is a measured choice rather
// than a lazy one: gates/seal-absence's g-abs-a asserts `os.Rename(tmpName, path)` IN seal_commitment.go,
// so hoisting the commitment's publish into a shared home would rot an accepted mutant of a frozen unit
// (REPORT §"the fix I did not make"). The duplication is recorded there for the reviewer to rule on.
//
// ⚠️ AND IT COSTS THE DURABLE VOLUME 2× THE CIPHERTEXT AT ONE INSTANT (CONTRACT §3.2, §6.1). The old bytes
// are not released until the new ones exist, which IS the property; the price is that a durable volume
// without room for one further copy of the mission now REFUSES to seal — reporting, with the previous seal
// intact and reopenable — where it previously destroyed the mission and said nothing.
func publishSealedCiphertext(sealedPath string, ct []byte) error {
	dir := filepath.Dir(sealedPath)
	tmp, err := os.CreateTemp(dir, filepath.Base(sealedPath)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary beside %s: %w", sealedPath, err)
	}
	tmpName := tmp.Name()
	// On EVERY path including the successful one, where the rename has already consumed the name: a
	// leftover temp is a second copy of the whole mission's ciphertext at rest, under a name nothing reads,
	// nothing removes, and no zeroize reaches (provision.go removes the wrapped DEK and the sealed path).
	defer func() { _ = os.Remove(tmpName) }()

	// os.CreateTemp opens 0600 and rename preserves it. Set it explicitly anyway, for dekblob's reason:
	// this is the mission at rest and its mode must not depend on a stdlib default staying what it is.
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temporary for %s: %w", sealedPath, err)
	}
	if _, err := tmp.Write(ct); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing the new ciphertext for %s: %w", sealedPath, err)
	}
	// Sync before the rename publishes the name, not after: reversed, a power loss between them yields a
	// NAMED mission with no content — which is precisely the state 24SPILL-P39 produced by other means, and
	// which the next boot reads as a destroyed key.
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("syncing the new ciphertext for %s: %w", sealedPath, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary for %s: %w", sealedPath, err)
	}
	if err := os.Rename(tmpName, sealedPath); err != nil {
		return fmt.Errorf("publish %s: %w", sealedPath, err)
	}
	// The directory entry is what makes the new ciphertext findable after a power loss, and it is not
	// durable because the file's contents are (core/dekblob.Create's own note).
	if d, derr := os.Open(dir); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// Seal encrypts the working DB to the sealed file and scrubs the working plaintext, so
// only ciphertext is left at rest. Call after the sqlite connection is closed.
func (s *SealedDB) Seal() error {
	// ⭐ WHICH BYTES ARE *THE* DATABASE IS ASKED BEFORE THEY ARE READ (OPEN-FINDINGS 24SPILL-P37,
	// gates/seal-image). Store.Close has just folded this mission's write-ahead log into the main file and
	// said whether it managed to; when it could not, it left a complete recovered serialization beside it and
	// THAT is what is read here. This line used to be os.ReadFile(s.workPath) unconditionally, which is a
	// file, while sqlite's database is a file PLUS ITS WAL — and a second process merely HOLDING a connection
	// across the close silently made those two different things. See seal_image.go for the measurement,
	// including why the discriminator is `ckpt == log` and neither `busy` nor the -wal's existence.
	var fold walFoldIn
	if s.imageFoldIn != nil {
		fold, _ = s.imageFoldIn()
	}
	// ITS REPORT IS COMPOSED HERE AND JOINED AT THE BOTTOM, NEVER RETURNED EARLY, for this function's own
	// recorded reason: refusing here "would leave the mission's plaintext unsealed and unshredded on the
	// scratch, which is a worse answer" — and SealedStore.Close calls detachScratch AFTER this.
	ferr := fold.report(s.sealedPath)
	pt, err := os.ReadFile(fold.image(s.workPath)) // #nosec G304 -- our own working path
	if err != nil {
		return err
	}
	// ⭐ AND WHETHER THEY ARE *A* DATABASE IS ASKED OF THE BYTES THEMSELVES (OPEN-FINDINGS 24SPILL-P36).
	// `pt` is what Encrypt is about to be handed, so nothing a second process does to the scratch from here
	// changes what was certified — which is the whole difference between this and a parse of s.workPath, the
	// shape the builder's own dry pass measured being defeated by the same writer it was written against.
	// Its refusal is joined at the bottom too, and for the same reason ferr is.
	ierr := certifySealedImage(pt, s.workPath)
	// THE CHECKPOINT IS CAPTURED HERE, INSIDE THE SEAL, AND IT IS TAKEN FROM MEMORY (OPEN-FINDINGS
	// 24SPILL-P25, gates/seal-checkpoint/CONTRACT.md §3.3). This function is the whole finding: it used to be
	// `WriteFile(sealed, Encrypt(key, ReadFile(work)))` — it encrypts whatever is on the scratch and never
	// verifies it, so a separate process that dropped the record tables on the RAM scratch got its empty
	// state AUTHENTICALLY SEALED under the real mission key and the next boot came up clean over three
	// authenticated rows.
	//
	// WHAT IT MUST NOT DO IS ASK THE WORKING DB, and that is the trap this fix is one line away from at all
	// times: `pt` above IS the artefact the attacker rewrote, so a count taken from it records 0, agrees with
	// the 0 the reopen finds, and greens the gate having changed nothing.
	// ⭐ A CHECKPOINT DERIVED FROM THE ATTACKER'S OWN ARTEFACT IS NOT A CHECKPOINT.
	// The mark comes from Store.recordMark — advanced only by a committed Append, from the (count, tail) that
	// transaction derived and signed — which is the one state on this box a writer holding a path on the
	// scratch cannot reach.
	//
	// ITS ABSENCE IS REPORTED AND DOES NOT STOP THE SEAL, exactly as the commitment's failure below is. A
	// SealedDB whose served store never bound a mark is a wiring fault, not an attack; refusing here would
	// leave the mission's plaintext unsealed and unshredded on the scratch, which is a worse answer to a
	// wiring fault than sealing and saying so. The reopen then reads a store with no checkpoint, which is the
	// same reading a pre-24SPILL-P25 store gets.
	var mark recordCheckpoint
	var marked bool
	if s.recordMark != nil {
		mark, marked = s.recordMark()
	}
	// AND THE CORPUS IS ATTESTED HERE, FROM MEMORY, FOR EXACTLY THE SAME REASON (OPEN-FINDINGS 24SPILL-P28,
	// gates/seal-corpus/CONTRACT.md §3.1). `pt` above is the artefact a scratch writer rewrote; a digest of
	// the corpus taken from it attests the tamper, agrees at every reopen, and closes nothing. The value used
	// here was established at the PROMOTION — SealedStore.ReopenCorpus, the corpus's one in-process writer —
	// and has been held in this process's memory ever since.
	//
	// IT IS A FRAME OF ITS OWN, WRAPPED AROUND THE DATABASE IMAGE AND CARRIED INSIDE THE RECORD'S ENVELOPE,
	// so the two attestations stay two independent claims about two independent tables. The nesting direction
	// is load-bearing and seal_corpus.go records why: the other way round, decodeSealEnvelope's magic check
	// fails and the RECORD checkpoint is silently lost.
	//
	// ITS ABSENCE IS REPORTED AND DOES NOT STOP THE SEAL, exactly as the record mark's is: a served store that
	// bound no corpus mark is a wiring fault, not an attack, and refusing here would leave the mission's
	// plaintext unsealed and unshredded on the scratch.
	var corpus corpusCheckpoint
	var corpusMarked bool
	if s.corpusMark != nil {
		corpus, corpusMarked = s.corpusMark()
	}
	// ITS OWN VARIABLE, NOT merr BELOW. The two reports are about two different halves of the mission and a
	// seal can lose either without losing the other; assigning both to one variable would silently drop
	// whichever fired first, which is the ordinary way an operator is told half of what happened.
	var cmerr error
	if !corpusMarked {
		cmerr = fmt.Errorf("sealed at rest, but NO CORPUS ATTESTATION was made — this sealed store cannot tell "+
			"a later boot what corpus it was sealed over, so a rewrite of the mission's ground truth on the "+
			"working scratch would reopen and be CITED (24SPILL-P28). The served store bound no corpus mark "+
			"to %q", s.sealedPath)
	}
	if pt, err = encodeCorpusEnvelope(corpus, corpusMarked, pt); err != nil {
		return err
	}
	// THE GENERATION IS MINTED HERE, ONCE, AND THE SAME VALUE GOES INTO BOTH ARTEFACTS (OPEN-FINDINGS
	// 24SPILL-P27, gates/seal-generation). It advances from the value this SealedDB was opened at — which was
	// CHECKED against the commitment at OpenSealedDB — so a mission's generations are 1, 2, 3 … across its
	// seal cycles and a store that is behind its own commitment is an artefact from an earlier moment.
	//
	// ONE ADVANCE, TWO WRITES, NO RE-READ. Deriving the commitment's generation separately, or reading either
	// artefact back to compute the other's, would make the pair the next boot compares the product of two
	// decisions that can differ — and the whole fix is that they cannot.
	//
	// THE ENVELOPE IS WRITTEN EVEN WHEN THERE IS NO RECORD MARK, and that is a change from 24SPILL-P25's
	// shape. Sealing without a header at all would publish a store carrying no generation while the
	// commitment beside it carries one, which the next reopen reads — correctly — as an artefact from before
	// this commit standing under a current commitment, and refuses. A wiring fault that loses the record
	// checkpoint must not also brick the next boot; it is reported below and the generation still travels.
	next := s.generation + 1
	var merr error
	if !marked {
		merr = fmt.Errorf("sealed at rest, but NO RECORD CHECKPOINT was attested — this sealed store cannot "+
			"tell a later boot how far its record had got, so a destruction of the record on the working "+
			"scratch would reopen as a cold appliance (24SPILL-P25). The served store bound no high-water "+
			"mark to %q", s.sealedPath)
	}
	if pt, err = encodeSealEnvelope(mark, marked, next, pt); err != nil {
		return err
	}
	ct, err := Encrypt(s.key, pt)
	if err != nil {
		return err
	}
	// ⭐ THE PUBLISH IS WHOLE OR NOT AT ALL (OPEN-FINDINGS 24SPILL-P39, gates/seal-space §2 P1, §3.1). This
	// line was `os.WriteFile(s.sealedPath, ct, 0o600)`, and the truncation that call opens with is the whole
	// finding — see publishSealedCiphertext for what it cost and what replaced it.
	//
	// ITS FAILURE IS REPORTED AND JOINED, NOT RETURNED HERE, and that is CONTRACT §3.3: a Seal that returned
	// from this line skipped the shred, so the mission's plaintext survived on the scratch and only the
	// unconditional teardown one function out took it. The discriminator the rest of this function needs is
	// whether the ciphertext LANDED, and this is the only place that knows it.
	perr := publishSealedCiphertext(s.sealedPath, ct)
	if perr != nil {
		perr = fmt.Errorf("THE MISSION WAS NOT SEALED, AND THE PREVIOUS SEAL IS INTACT: the new ciphertext "+
			"could not be published at %q, so nothing was written over it and the mission as it stood at the "+
			"last successful seal is still there. What this session did since then is NOT in it — the working "+
			"copy is on a RAM scratch that this shutdown tears down, and a seal that could not write has not "+
			"sealed (24SPILL-P39): %w", s.sealedPath, perr)
	}
	// The advance is committed to memory only once the ciphertext carrying it has landed, so a Seal that
	// failed to write does not leave this process believing the mission moved on.
	if perr == nil {
		s.generation = next
	}
	// Overwrite-then-remove main DB + journal/WAL sidecars: no plaintext left. Its failure is REPORTED —
	// a Seal that wrote the ciphertext and left the plaintext beside it has not sealed anything
	// (docs/00 §3), and this call returning nothing was half of 24ZERO-P3.
	//
	// JOINED, not returned first: these are two independent things that can survive one seal, and an
	// operator who is told about the plaintext and not about the commitment has been told half of what
	// happened. errors.Join(nil, nil) is nil, so the clean path is unchanged.
	//
	// ⭐ AND IT RUNS BEFORE THE COMMITMENT BELOW RATHER THAN AFTER IT, WHICH IS A CHANGE, AND THE REASON IS
	// RECORDED BECAUSE IT IS NOT AN IMPROVEMENT TO THE PRODUCT (24SPILL-P39). The two are independent — the
	// commitment is about the ciphertext that has already landed and the shred is about the plaintext beside
	// it — so either order holds every property this function has. What the order buys is that the publish's
	// own refusal can be returned between them WITHOUT the commitment call being wrapped in a conditional,
	// and gates/seal-generation's g-gen-a-only-the-store-advances anchors on that call at its indentation.
	// Measured on this change: the conditional shape ROTS it. ⭐ IT IS THE OVER-APPLY SELF-CHECK THAT ROTS,
	// NOT THE MUTATION (REVIEW-r74), and seal_db.go's own applianceWorkingCopies comment settled the same
	// fork the same way — where a fix can hold the property without spending a reviewer's re-authoring, it
	// should (H-r46-1). Confidentiality-wise the direction is the safe one: the plaintext goes sooner.
	var serr error
	if err := shredDBFiles(s.workPath); err != nil {
		serr = fmt.Errorf("sealed at rest, but the working plaintext survived the seal: %w", err)
	}
	// ⭐ AND WHEN THE CIPHERTEXT DID NOT LAND, THE SEAL STOPS HERE — AFTER THE SHRED AND BEFORE THE
	// COMMITMENT (24SPILL-P39, CONTRACT §3.3). Publishing a commitment at a generation the store never
	// reached would put the commitment ONE AHEAD in the direction checkSealGeneration refuses, over a
	// mission whose previous seal is intact and reopenable; the old commitment already describes the old
	// ciphertext exactly, and that pair is what the next boot must find.
	//
	// ⭐ AND WHAT THE OPERATOR IS TOLD IS THAT — NOT THREE SENTENCES OPENING "sealed at rest". merr, cmerr
	// and ferr each report a thing that was not attested ABOUT A SEAL, and over a publish that did not
	// happen every one of them asserts, in its first three words, something false; docs/00 §3 is "the system
	// reports its own truth" and that has to survive the failure path, which is the only path an operator
	// reads it on. Nothing actionable is lost with them: what happens next is decided entirely by perr — the
	// mission as of the last successful seal is intact at that path and this session's work is not in it.
	// The shred and the certification are kept, because they are claims about what THIS shutdown did rather
	// than about an artefact that was never written.
	if perr != nil {
		return errors.Join(perr, serr, ierr)
	}
	// THE COMMITMENT, PUBLISHED HERE AND NOWHERE ELSE (OPEN-FINDINGS 24SPILL-P24, gates/seal-absence).
	// After the ciphertext lands, so the record that a mission was sealed at this path never outruns the
	// seal it attests; and at the SEAL rather than at the open, because the wrapped-DEK blob is published a
	// whole session earlier and a commitment written at open would refuse the next boot of every box
	// interrupted during its first mission — docs/00 §5 is "no terminal, ever". It is what stops the next
	// OpenSealedDB reading a REMOVED sealed store as a virgin path.
	//
	// Its failure is REPORTED, for this function's own recorded reason one artefact over: a seal whose
	// commitment did not publish has sealed the mission and lost the box's ability to notice if it is
	// later removed, and a Seal that returns nothing about that is 24ZERO-P3's shape again.
	//
	// AND IT CARRIES THE GENERATION THE CIPHERTEXT ABOVE WAS JUST WRITTEN WITH (24SPILL-P27). The ciphertext
	// is written first and this second, so a failure here leaves the store exactly ONE generation ahead of
	// its commitment. That asymmetry is deliberate and checkSealGeneration serves it rather than refusing on
	// it: the ordering is 24SPILL-P24's, chosen so a failed FIRST seal never leaves a commitment standing
	// over a store that does not exist, and turning a reported soft failure into a next-boot brick would be
	// gates/seal-generation/CONTRACT.md §2 P2's own failure.
	cerr := publishSealCommitment(s.sealedPath, s.key, next)
	if cerr != nil {
		cerr = fmt.Errorf("sealed at rest at generation %d, but the mission commitment was NOT published — a "+
			"later boot cannot tell this mission's removal from a virgin path (24SPILL-P24), and the "+
			"commitment beside this store now records an earlier generation than the store does "+
			"(24SPILL-P27): %w", next, cerr)
	}
	// ferr and ierr are 24SPILL-P37's and 24SPILL-P36's, and they arrive LAST rather than FIRST on purpose.
	// Every failure this function reports is a thing the operator has to be told AT THE TIME, and every one
	// of them is reported AFTER the mission has been made safe: the ciphertext has landed, the plaintext has
	// been shredded and the commitment has been published. ⭐ A SEAL THAT REFUSES BEFORE IT SHREDS HAS
	// ANSWERED AN AVAILABILITY FINDING BY OPENING A CONFIDENTIALITY ONE.
	return errors.Join(serr, cerr, merr, cmerr, ferr, ierr)
}

// Scrub SHREDS the working plaintext without sealing — used by emergency zeroize, where we destroy
// rather than persist. It CLOSES the sqlite connection first (so a later close can't flush cached
// plaintext back after the shred), then overwrites the main DB AND its journal/WAL sidecars before
// unlinking, so the crypto-shred of the key isn't undone by a recoverable plaintext temp file.
//
// Its error is never discarded and it names what survived (gates/zeroize-plaintext/CONTRACT.md §3). The
// CLOSE is part of that report and not a separate concern: shredding while sqlite still holds the handle
// lets the eventual close flush cached plaintext pages back over the shredded file, which is the whole
// reason the close is here — so a close that failed is a plaintext-survival condition, not a tidiness one.
func (s *SealedDB) Scrub() error {
	var problems []error
	if s.closeDB != nil {
		if err := s.closeDB(); err != nil {
			problems = append(problems, fmt.Errorf(
				"the sqlite connection over the working plaintext could not be closed before the shred "+
					"(a later close can flush cached plaintext pages back over it): %w", err))
		}
	}
	if err := shredDBFiles(s.workPath); err != nil {
		problems = append(problems, err)
	}
	return errors.Join(problems...)
}
