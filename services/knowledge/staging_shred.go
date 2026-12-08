package knowledge

// The crypto-shred's FOURTH half: the PROVISIONING STAGING DIRECTORY (OPEN-FINDINGS 24STAGE-P1 HIGH,
// 24STAGE-P2 MED; gates/zeroize-staging/CONTRACT.md, authored before this file existed).
//
// 24ZERO-P3 finished with a crypto-shred that is a complete and correct composition over THREE halves. The
// prover then asked a different question — is three all of them? `cmd/scd/provision_ingest.go` os.Renames
// the ingested corpus onto <staging>/corpus.db, which is mission plaintext on DURABLE storage. No half
// named it, nothing at boot swept it, and `cryptoshred.Shred` answered <nil> over a canary that was still
// readable at the staging path. THIS IS NOT A BROKEN HALF; IT IS A MISSING ONE — and the distinction is
// the whole finding, because every one of 24ZERO-P3's thirteen mutants perturbs a half that EXISTS, and a
// missing half is not a mutable line.
//
// It lives in services/knowledge (which everything can import) rather than in cmd/scd (which nothing can)
// for the reason CONTRACT.md §2 gives: the two-unit seam — cmd/scd owning the staging lifecycle and
// services/knowledge owning the shred — was compared by nothing, and that is the second reason the finding
// survived five reviewer rounds.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"brain/core/cryptoshred"
)

// treeOwnership is WHICH THREAT MODEL this destruction is running under, and it is the fix for OPEN-FINDINGS
// 24SPILL-P22 (HIGH) and 24SPILL-P23 (MED) (prover pass 94; gates/hostile-job/CONTRACT.md §3.5/§3.6/§5.5).
//
// WHY A DESTROYER NEEDS TO KNOW THIS AT ALL, because "one hardened destruction" was the right call and this is
// not a retreat from it. Every refusal in this file encodes a claim about WHO IS ALLOWED TO WRITE in the tree:
//
//   - `--provision-staging-dir` is a directory an OPERATOR fills and the product does not own exclusively. There,
//     "I could not look here" genuinely IS the operator's problem, and an entry the destruction cannot account
//     for may be the operator's own data — so it is refused, NAMED, and left exactly where it is. That is
//     24STAGE-P3/P4/P5's whole earnings and nothing below weakens it.
//
//   - the COMPUTE ROOT is a directory the APPLIANCE CREATED whose only writer is model-generated code running
//     under the Seatbelt profile. There, "I could not look here" is not a fact about the operator's filesystem;
//     it is a MOVE THE ADVERSARY MADE. One `os.chmod(d, 0)` inside its own scratch, and the census below cannot
//     complete — which refused every multi-named object in the whole tree (24SPILL-P22: 24SPILL-P19's two harms
//     back in full, plaintext readable on the durable volume and every /v1/operator/zeroize a standing 500) —
//     and one `mkfifo` or one symlink out was a permanent zeroize denial on its own (24SPILL-P23).
//
// The operator has NO TERMINAL (docs/00 §5), so "make the tree readable and try again" is not an action —
// answering it to bytes an adversary wrote hands the adversary a permanent-denial switch. The compute root is
// not a directory whose contents the product must respect; it is a directory the product OWNS and must be able
// to render clean UNCONDITIONALLY.
//
//	⭐ A PROOF'S PRECONDITION IS AS ATTACKER-CONTROLLED AS THE PROPOSITION IT DISCHARGES.
//	⭐ THE TELL IS A FAIL-SAFE WHOSE TRIGGER IS AN ABSENCE (could-not-look) RATHER THAN A PRESENCE.
//
// IT IS A VALUE THE CALLER PASSES, NEVER A FLAG DERIVED FROM THE TREE, and that is the load-bearing half.
// 24TRIP-P6 is the two-policy-lists-that-drift defect this project has already paid for, and a tree-global
// boolean is worse than a list: `censusComplete` was exactly such a boolean and an adversary armed it with one
// syscall. So the power belongs to the CALL SITE — ShredOwnedRoot vs ShredStagingDir, ComputeHalf vs
// StagingHalf — where it is a line of source a reviewer can read and a mutant can move, and there is nothing
// under the root that can flip it.
//
//	⭐ A FIX THAT WIDENS A DESTROYER'S REACH MUST NAME THE TREE IT WIDENED IT FOR.
//
// WHAT THE OWNED ROOT DOES *NOT* GAIN, because the cheapest wrong fix is "path B swallows all refusals": the
// filesystem bound stands (a mount point under the root is still refused and not descended), a symlink is still
// NEVER followed (only the link ENTRY is removed, from inside), and containmentRefusal still refuses a regular
// file whose other name this traversal cannot account for — a job that hard-links an OPERATOR file into its
// scratch and writes mission plaintext through that name is 24STAGE-P4 from the inside, and unlinking only the
// inside name would leave those bytes readable. Path B removes LITTER and restores MODES; it does not stop
// proving things.
type treeOwnership uint8

const (
	// operatorSupplied is `--provision-staging-dir`: a tree the OPERATOR fills, that the product may not own.
	// Everything this file did before 24SPILL-P22 is what this value means, and every gate in
	// gates/zeroize-staging is an assertion about it.
	operatorSupplied treeOwnership = iota

	// applianceOwned is the COMPUTE ROOT: created by this appliance, written only by sandboxed
	// model-generated code, and destroyable with no precondition that writer can deny.
	applianceOwned
)

// stagingScan is the CLASSIFIED extension of the provisioning staging directory, and the classification IS
// the fix for OPEN-FINDINGS 24STAGE-P3 (HIGH, prover pass 38; gates/zeroize-staging/CONTRACT.md §6).
//
// WHAT WENT WRONG, because it is worth keeping in the file rather than only in the review: the traversal's
// only question used to be info.IsDir(), so every non-directory entry was taken to BE the plaintext it
// appeared to be. A symlink is neither. Measured: a --provision-staging-dir whose final component is a
// symlink gave Destroy()=<nil> having unlinked THE LINK, then Gone()=(true,<nil>) because the re-walk got
// ErrNotExist and read it as an absence — cryptoshred.Shred returned nil, /v1/operator/zeroize answered
// 200 {"zeroized":true}, and <target>/corpus.db was readable with the mission's paragraphs in it.
//
// AND THE SHARED TRAVERSAL IS NOT THE BUG, WHICH IS THE PART THAT MATTERS. The doc comment below used to
// sell one traversal shared by the destruction and the observation as the safety property — "an artefact
// can never be shredded but not looked for, or looked for but not shredded" — and CONTRACT.md §6 is right
// that this bought the property at the cost of the independence §3 demands of Gone: two observers cannot
// disagree about a class of entry they both misclassify. But the answer is not to duplicate the walk into
// two subtly different ones; it is that a SHARED classification must be a CORRECT one. So the traversal
// stays single and this type is what it returns — the entries split by KIND, so that "what may be
// destroyed", "what may be pruned" and "what must be refused" are three different fields and no caller has
// to re-derive the distinction from a mode bit.
type stagingScan struct {
	// root is the PINNED directory this scan classified through, and it is the fix for OPEN-FINDINGS
	// 24STAGE-P7 (HIGH, prover pass 42; CONTRACT.md §12 obligation 11). It is held from BEFORE the walk
	// until the destruction is finished, and every destroying operation goes through it rather than through
	// the pathname the walk assembled. See scanStagingDir and destructionTarget.
	//
	// It is nil when there was nothing to scan (an absent staging dir, or one that could not be resolved).
	// Whoever obtains a stagingScan MUST call release.
	root *os.Root

	// plaintext is every REGULAR file under the resolved root: the mission's bytes, and the ONLY class
	// shredFile is ever pointed at. Each carries the IDENTITY the traversal classified, because a
	// re-derived pathname is not a proof that the object being written is the object that was admitted.
	plaintext []classifiedEntry

	// prunable is every entry that is not a file but whose removal destroys nothing outside the root and
	// hides nothing: a symlink whose target is INSIDE the staging dir (the walk reaches that target on its
	// own entry and shreds it there), or a dangling one (there is nothing behind it at all). Only the
	// directory ENTRY is removed — os.Remove on a symlink never touches its target.
	prunable []classifiedEntry

	// surplusNames is every entry that is a SECOND (or third...) NAME for bytes this scan is already going to
	// shred at another entry in plaintext. It carries prunable's sentence exactly — "the walk reaches those
	// bytes on their own entry and shreds them there" — and it is a separate field for one reason only: THE
	// ORDER. See ShredStagingDir.
	//
	// It is the fix for OPEN-FINDINGS 24SPILL-P19 (HIGH, prover pass 93; gates/hostile-job/CONTRACT.md §3),
	// and it exists rather than a relaxation of the destruction's own bound because the bound is RIGHT: an
	// overwrite may only ever land on bytes with exactly one name, and descriptorRefusal proves that on the
	// fstat of the descriptor it is about to write (obligation 12, unchanged by this fix). What was wrong was
	// upstream — the traversal treated a surplus name as an unreachable BOUND when it is a removable ENTRY,
	// on the one condition containmentRefusal now establishes: that every name the object has is inside this
	// root.
	surplusNames []classifiedEntry

	// litter is every entry that carries NO BYTES THIS DESTRUCTION COULD OVERWRITE and that only an
	// APPLIANCE-OWNED root may contain: a fifo, a socket, a device node, a symlink leading out of the root or
	// one whose target cannot be resolved. In an operatorSupplied tree each of these is a refusal (see
	// refusals, and it stays that way); in an applianceOwned tree each of them is THE JOB'S LITTER, and its
	// removal is what lets the census complete and the box keep its one capture response.
	//
	// It is the fix for OPEN-FINDINGS 24SPILL-P23 (MED, prover pass 94; gates/hostile-job/CONTRACT.md §3.6),
	// and it is a SEPARATE FIELD FROM prunable although one function removes both, because the two carry
	// different justifications and a reader must not inherit the wrong one. prunable's sentence is "the walk
	// reaches those bytes on their own entry and shreds them there"; this one's is "there are no bytes here,
	// and in a tree the appliance owns an entry with no bytes is not evidence to preserve."
	//
	//	⭐ A FIX AT ONE SITE IS A HYPOTHESIS ABOUT A CLASS. 24SPILL-P19 fixed the hard link; the class is
	//	   any job-authored entry the destroyer will neither overwrite NOR remove.
	//
	// NOTHING HERE IS EVER OPENED AND NO LINK IS EVER FOLLOWED: pruneClassified removes a DIRECTORY ENTRY
	// through the pin. A symlink out of the root has its link removed from inside and whatever is at the far
	// end is untouched — the filesystem bound 24STAGE-P3/P4 established, held under the new behaviour
	// (G-HJ-g).
	litter []classifiedEntry

	// refusals is every entry the destruction may not reach and the observation may not guess about: a
	// symlink pointing OUT of the staging dir, a link whose target cannot be resolved, a device node, a
	// socket, a fifo. These are not artefacts to destroy; they are reasons the directory cannot be
	// certified clean, and they are reported rather than skipped.
	//
	// IN AN applianceOwned ROOT the four entry kinds named above are litter instead (see litter). What stays
	// a refusal in BOTH trees is everything that is a claim the destruction could not establish: a mount
	// point under the root, an identity or a link count that could not be read, a regular file whose other
	// names this traversal cannot account for. Path B removes litter; it does not stop proving things.
	refusals []error

	// unknown is every place the traversal could not look. "I could not look" is never "it is gone".
	unknown []error
}

// release closes the pinned root. It is a method rather than a bare Close so that a scan with nothing in it
// is releasable too — nothing was there, which is the question being asked, and a caller should not have to
// know which of the four early returns in scanStagingDir it got.
func (sc *stagingScan) release() {
	if sc.root != nil {
		_ = sc.root.Close()
		sc.root = nil
	}
}

// objectIdentity is WHICH OBJECT on the box an entry is, and it is the pair rather than either half: an inode
// number is unique only within a filesystem. It is obligation 11 (CONTRACT.md §12, OPEN-FINDINGS 24STAGE-P7)
// made comparable.
//
// It is deliberately a comparable value type with no methods and no pointer, so that a mismatch is `!=` at the
// one site that decides it and there is nowhere for a partial comparison to hide — the shape of defect §12's
// change log calls the sixth rotation of one diagnosis.
type objectIdentity struct {
	dev uint64
	ino uint64
}

// identityOf reads an entry's identity from the os.FileInfo a traversal or an fstat produced, and reports
// whether it could be established at all.
//
// The ok result is the same sentence hardLinkCount, deviceOf and inodeOf all carry, for the third time: "I do
// not know which object this is" is never "it is gone", so an entry whose identity cannot be read is refused
// rather than destroyed. On a platform where it cannot be read that means the appliance cannot complete a
// zeroize, which is obligation 12's `ok` result doing what it was written to do (CONTRACT.md §7, frozen as a
// consequence).
func identityOf(fi os.FileInfo) (objectIdentity, bool) {
	dev, devOK := deviceOf(fi)
	ino, inoOK := inodeOf(fi)
	if !devOK || !inoOK {
		return objectIdentity{}, false
	}
	return objectIdentity{dev: dev, ino: ino}, true
}

// classifiedEntry is one entry the traversal ADMITTED, and it carries the three things the destruction needs
// that a pathname is not.
//
// WHY THERE ARE TWO NAMES IN HERE and it is the whole of 24STAGE-P7: `path` is what the operator reads and
// `rel` is what the destruction resolves, THROUGH THE PINNED ROOT. They must never be interchanged. The scan
// assembled `path` by walking pathnames, and every intermediate directory component in it is re-resolved by
// the kernel at open(2) time — O_NOFOLLOW constrains only the FINAL component — so a separate process that
// swaps one of those components between the classification and the open redirects the destruction at a file
// the traversal never saw. MEASURED (prover pass 42) with all six earlier rotations of the containment fix
// green: a 69 MB operator file outside the root overwritten with crypto/rand, observed in flight, then
// unlinked, with cryptoshred.Shred returning <nil>.
type classifiedEntry struct {
	// path is the ABSOLUTE pathname, and it is for the operator's message and for the volume query
	// (availableBytes is a question about a filesystem, not about an object). NOTHING is destroyed through it.
	path string

	// rel is the entry's name RELATIVE to the pinned root, which is the only name the destruction resolves.
	rel string

	// id is what the traversal classified. The destruction compares its own fstat against it and refuses on
	// any mismatch, because reaching an object inside the root is not the same as reaching THE object.
	id objectIdentity

	// names is HOW MANY NAMES FOR THESE BYTES THE TRAVERSAL FOUND INSIDE THE ROOT, and it is the fix for
	// OPEN-FINDINGS 24SPILL-P19 (HIGH, prover pass 93; gates/hostile-job/CONTRACT.md §3). It is a COUNT the
	// traversal established, never a permission a caller granted — see multiNamed and descriptorRefusal.
	//
	// Zero means nothing counted them. Every other value is a claim the destruction re-proves against the
	// fstat of the descriptor it is about to write.
	names uint64
}

// entryKindName names an entry's type in a word an operator can act on. os.FileMode.Type() renders a
// regular file as "----------" and a fifo as "p---------" — a mode string pretending to be a noun — and
// 24STAGE-P3 obligation 4 requires an unsweepable path to be a LEGIBLE refusal, not merely a non-silent one.
func entryKindName(m os.FileMode) string {
	switch {
	case m&os.ModeSymlink != 0:
		return "symlink"
	case m&os.ModeDir != 0:
		return "directory"
	case m&os.ModeNamedPipe != 0:
		return "named pipe (fifo)"
	case m&os.ModeSocket != 0:
		return "socket"
	case m&os.ModeCharDevice != 0:
		return "character device"
	case m&os.ModeDevice != 0:
		return "block device"
	case m&os.ModeIrregular != 0:
		return "irregular file"
	default:
		return "regular file"
	}
}

// withinDir reports whether target is root itself or lies beneath it. BOTH sides are already
// EvalSymlinks-resolved by every caller, which is the only thing that makes a lexical comparison sound
// here — an unresolved lexical containment check is the mistake this project has now made twice with greps
// and once with mount points.
func withinDir(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false // different volumes, or unrelatable: not within, and never assumed to be
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// resolveStagingRoot turns the configured --provision-staging-dir into the real directory the traversal
// will walk, and into the BOUND the destruction may not cross. It returns ("", nil) when there is nothing
// there, and an error — never a destruction — when the path cannot be swept safely.
//
// It resolves the path even when it is an ordinary directory, and that is deliberate on two counts. The
// staging path itself may BE a symlink, which is 24STAGE-P3's measured defect; and on macOS an ordinary
// /var/folders/... path ALREADY has a symlinked ancestor (/var -> /private/var), so a bound that was not
// resolved would read every link inside the directory as pointing out of it and the destruction would
// refuse to do its job over a perfectly normal staging dir. Measured, not assumed — that is what
// G-STG-h's anti-vacuity half turns on.
//
// OBLIGATION 4 (CONTRACT.md §6): a staging path the product cannot sweep safely is a CONFIGURATION
// REFUSAL, and never a silent deletion of the operator's path. Nothing in here removes anything.
func resolveStagingRoot(dir string) (string, error) {
	if _, err := os.Lstat(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil // nothing is there, which is the question being asked
		}
		return "", fmt.Errorf("staging dir %q: cannot tell what is in it: %w", dir, err)
	}

	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// A dangling staging path: a link with no directory behind it, so there is no mission plaintext
			// behind it either. The configuration is broken and provisioning will say so when it tries to
			// WRITE there; this function's question is only whether the mission's bytes are present, and
			// refusing here would make the boot sweep fatal over a path that holds nothing.
			return "", nil
		}
		return "", fmt.Errorf("staging dir %q cannot be resolved, so it cannot be swept safely — it has NOT "+
			"been destroyed; fix --provision-staging-dir: %w", dir, err)
	}

	fi, err := os.Lstat(root)
	if err != nil {
		return "", fmt.Errorf("staging dir %q (resolved to %q): cannot tell what is in it: %w", dir, root, err)
	}
	if !fi.IsDir() {
		return "", fmt.Errorf("staging dir %q (resolved to %q) is not a directory but a %s — it cannot be "+
			"swept, and it has NOT been destroyed; fix --provision-staging-dir", dir, root, entryKindName(fi.Mode()))
	}
	return root, nil
}

// classifyLink decides what a symlink under the staging dir IS. It is the narrowest and most consequential
// function in this file, because both directions of being wrong have been measured on this box.
//
// THE OWNERSHIP CHANGES ONE THING AND IT IS NOT WHETHER THE LINK IS FOLLOWED (OPEN-FINDINGS 24SPILL-P23,
// gates/hostile-job/CONTRACT.md §3.6 / §5.5, G-HJ-g). A link leading OUT of an APPLIANCE-OWNED root is still
// never followed — nothing at the far end is read, written or removed — but the LINK ITSELF is a directory
// entry a sandboxed job created inside a tree the appliance owns, holding no bytes, and leaving it there was a
// PERMANENT ZEROIZE DENIAL (stagingPlaintextGone answers (false, err) for any refusal, forever). So in that
// tree it is removed from inside instead of refused. In an operatorSupplied tree it stays a refusal, because
// there the link may be the operator's own path to their own data and its existence is a fact they must be
// told rather than a mess the product may tidy.
func (sc *stagingScan) classifyLink(root string, e classifiedEntry, own treeOwnership) {
	p := e.path
	target, err := filepath.EvalSymlinks(p)
	switch {
	case err == nil && withinDir(root, target):
		// The target is under the staging dir, so the walk reaches it on its own entry and shreds it
		// there. Removing this entry therefore destroys nothing that is not already being destroyed, and
		// it is what lets Gone reach `true` at all.
		sc.prunable = append(sc.prunable, e)
	case errors.Is(err, fs.ErrNotExist):
		// Dangling. There is nothing behind it, so the entry is all there is.
		sc.prunable = append(sc.prunable, e)
	case err != nil:
		if own == applianceOwned {
			// It cannot be told apart from a link leading out, so it is treated as one — and in this tree that
			// means the ENTRY goes and the far end is never touched. The unresolvable target is exactly why
			// this is safe: nothing was followed to decide it.
			sc.litter = append(sc.litter, e)
			break
		}
		sc.refusals = append(sc.refusals, fmt.Errorf("%s: is a symlink whose target cannot be resolved, so "+
			"it cannot be told apart from one leading out of the staging directory; it was NOT followed and "+
			"NOT destroyed: %w", p, err))
	case own == applianceOwned:
		// OBLIGATION 3 STILL HOLDS AND IS WHY THIS IS A REMOVE AND NOT A SHRED: shredFile would open O_WRONLY
		// and open(2) follows a link, so the bytes at `target` — outside the root — would be overwritten. They
		// are not this destruction's to touch and they are not touched. What IS this destruction's is the
		// directory entry a sandboxed job made inside the tree the appliance owns, and leaving it there was
		// 24SPILL-P23: a standing HTTP 500 on every future zeroize with no plaintext at stake and no terminal
		// to clear it with (docs/00 §5). G-HJ-g asserts both halves at once — the tree clears AND the canary
		// outside is byte-identical.
		sc.litter = append(sc.litter, e)
	default:
		// OBLIGATION 3, and it is the whole of G-STG-h. shredFile opens O_WRONLY and open(2) FOLLOWS a
		// link, so following this would overwrite a file outside the directory this function is scoped to
		// with random bytes and report nil — measured verbatim: 83 bytes of the operator's notes.
		//
		// It is refused rather than merely skipped, and that is the other half. If the ingestion program
		// wrote the corpus THROUGH this link, mission plaintext is sitting on durable storage at a path the
		// zeroize cannot reach, and answering nil over it would be 24STAGE-P1 exactly — {"zeroized":true}
		// with the mission readable. docs/00 §3: "one zeroize renders the whole workspace unrecoverable."
		sc.refusals = append(sc.refusals, fmt.Errorf("%s: is a symlink to %q, which is OUTSIDE the staging "+
			"directory %q — it was NOT followed (whatever is at the far end is untouched) and NOT destroyed. "+
			"The staging directory cannot be certified free of mission plaintext while a path out of it "+
			"exists: remove the link, or point --provision-staging-dir at a directory the product owns",
			p, target, root))
	}
}

// containmentRefusal decides whether a REGULAR file's bytes can be shown to lie inside the staging root, and
// returns the refusal when they cannot. It is the fix for OPEN-FINDINGS 24STAGE-P4 (HIGH, prover pass 39;
// gates/zeroize-staging/CONTRACT.md §7 obligation 5).
//
// WHAT §6's FIX GOT WRONG, and it is worth keeping in the file because it is the THIRD rotation of one
// diagnosis: obligation 3 says the destruction is bounded by dir, and this file answered PATH — withinDir,
// applied only to symlink TARGETS. A HARD LINK is not path-contained and has no target to resolve. os.Link
// instead of os.Symlink, one character in the plant, and the entry is a bona fide regular file, so
// IsRegular() is not wrong about it — IT IS RIGHT. Measured: ShredStagingDir returned <nil>, the operator's
// file OUTSIDE the staging dir was overwritten with random bytes, Gone was (true,<nil>), and
// /v1/operator/zeroize answered 200 {"zeroized":true} over it, on every zeroize AND at every boot.
//
// A LINK COUNT GREATER THAN ONE MEANS ANOTHER NAME FOR THESE BYTES EXISTS, and nothing here can prove that
// name lies inside the root — so the entry takes the treatment obligation 4 already chose for a link leading
// out: refused, NAMED, not destroyed, with the ordinary artefacts beside it still destroyed. §7 records the
// one alternative this forecloses (unlink the extra name without overwriting and report clean) and why: the
// bytes it would leave readable are, from inside the product, indistinguishable from the mission's own corpus.
//
// A count that could not be READ is refused on the same sentence, not waved through. See hardLinkCount —
// that arm is at the one place the count is taken, in scanStagingDir, because this function is asked only
// about entries whose count IS known.
//
// WHAT THE SENTENCE ABOVE GOT WRONG, and it is the SEVENTH rotation of one diagnosis: OPEN-FINDINGS
// 24SPILL-P19 (HIGH, prover pass 93; gates/hostile-job/CONTRACT.md §3). This paragraph used to read "a hard
// link whose other name is also INSIDE the staging dir is refused too, and §7 leaves that case deliberately
// ungated … because it is the unresolved question of whether the product owns --provision-staging-dir
// exclusively." Every word of that was true of --provision-staging-dir. TRACKB-SEAL Session 1 then reused
// this destruction VERBATIM for the COMPUTE ROOT (ComputeHalf), whose only writer is MODEL-GENERATED CODE —
// and there the question is not unresolved. The refusal moved; the threat model did not; nothing re-asked.
//
//	⭐ WHEN A DESTROYER IS REUSED IN A NEW TREE, RE-ASK WHO IS ALLOWED TO WRITE THERE.
//
// MEASURED (prover pass 93, and reproduced independently by G-HJ-a before this fix): a job whose `os.link`
// SUCCEEDS under the real Seatbelt profile gives its own output a second name inside its own run root, and
// BOTH names are then refused by all three destroyers — the per-run cleanup, the boot sweep and the zeroize's
// compute half — with the mission-derived plaintext verbatim on the durable volume after each, and every
// subsequent /v1/operator/zeroize a standing HTTP 500 whose own remedy text names two actions neither of
// which exists (docs/00 §5: no terminal, ever).
//
// THE FIX IS A CENSUS, NOT AN OWNERSHIP FLAG, and the distinction is the whole of it. A destruction bounded
// by a directory is bounded by the INODES that directory names — that sentence is already this file's, from
// §7 and §10. So: if the traversal found AS MANY NAMES FOR THESE BYTES INSIDE THE ROOT AS THE OBJECT HAS,
// then every name is inside the root, and overwriting them reaches nothing this destruction is not scoped
// to. That is a PROOF about the object, established by the one traversal that already walks the whole tree,
// and it needs no list of "roots the product owns" — a second policy list that could drift from the first is
// 24TRIP-P6's defect, which this project has already paid for.
//
// AND THE REFUSAL IS NOT DELETED, WHICH IS THE OTHER HALF. The cheapest green for 24SPILL-P19 is to drop the
// names > 1 arm entirely; 24STAGE-P4 (HIGH, pass 39) is what that costs — the operator's file OUTSIDE the
// staging dir overwritten with random bytes, Gone=(true,<nil>), 200 {"zeroized":true} over it. A name this
// traversal cannot account for is still a name it cannot show to be inside the root, and it still refuses.
// G-HJ-a and G-HJ-b assert the two sides, one each.
//
// BUT THE RULE IS ENFORCED AT TWO SITES AND DELETING THIS ONE IS NOT DELETING THE RULE, which this comment
// used to get wrong and which is worth the lines because it decides whether a future deletion here is caught.
// The second site is descriptorRefusal (seal_db.go), which re-proves the name count on the FSTAT of the
// descriptor the overwrite is about to write — after the open, on the object rather than on the walk's
// bookkeeping. MEASURED, this arm deleted at THIS SITE ONLY, path A given an operator tree holding a hard
// link to a file outside it: Destroy() refused in descriptorRefusal's words ("is a regular file with 2 names
// (hard links), so these bytes are reachable from somewhere this destruction is not scoped to"), Gone()=false,
// and the outside file was 58 B with its bytes intact. 24STAGE-P4 needs BOTH deletions, and that is what the
// recorded mutant does (gates/hostile-job/mutants/g-hj-b-the-multi-name-refusal-is-deleted.sh, two sites;
// CONTRACT.md §6 — the one-site version of it left G-HJ-b GREEN).
//
//	⭐ A RULE ENFORCED AT TWO SITES NEEDS A MUTANT THAT DELETES BOTH — AND UNTIL ONE IS WRITTEN, NOTHING IN
//	   THE EXAM KNOWS THERE ARE TWO.
//
// 24SPILL-P19's fix did NOT relax the descriptor's copy. It made it unreachable for the case it legalised, by
// removing the surplus names FIRST (stagingScan.surplusNames, "THE ORDER"), so a discharged object genuinely
// has one name by the time anything writes to it.
//
// THE CENSUS MUST BE COMPLETE OR IT IS NOT A PROOF. censusComplete is false when the walk could not look
// somewhere (sc.unknown) or could not read some entry's identity, and then this function refuses exactly as
// it did before — "I could not establish it" is never "it is gone", for the fourth time in this file.
func containmentRefusal(root string, e classifiedEntry, foundInRoot uint64, censusComplete bool) error {
	if e.names <= 1 {
		return nil
	}
	if censusComplete && foundInRoot == e.names {
		// Every name this object has is inside the root this destruction is scoped to. See above.
		return nil
	}
	// The two ways the census fails to discharge the refusal have DIFFERENT remedies, so they must not print
	// the same sentence: names elsewhere is the operator removing a name, an incomplete census is the
	// operator making the tree readable. The counts are stated either way, because an operator with no
	// terminal (docs/00 §5) reads this in a 500 body and nothing else.
	tally := fmt.Sprintf("this destruction accounted for %d of them inside %q", foundInRoot, root)
	if !censusComplete {
		tally = fmt.Sprintf("this destruction found %d of them inside %q AND COULD NOT COMPLETE ITS CENSUS OF "+
			"THAT DIRECTORY (see the other refusals reported with this one), so even a matching count would "+
			"not show where the rest are", foundInRoot, root)
	}
	return fmt.Errorf("%s: is a regular file with %d names (hard links) and %s — these bytes are reachable "+
		"from somewhere this destruction is not scoped to and that directory cannot be shown to contain them, "+
		"so the file was NOT overwritten and NOT destroyed. Overwriting it would land random bytes on every "+
		"other name for it, wherever on the box those are; unlinking only this name would leave the bytes "+
		"readable at a name the product cannot tell apart from the mission's own corpus. Remove the extra "+
		"name, or point --provision-staging-dir at a directory the product owns",
		e.path, e.names, tally)
}

// filesystemRefusal decides whether an entry's bytes can be shown to lie on the SAME FILESYSTEM as the
// resolved staging root, and returns the refusal when they cannot. It is the fix for OPEN-FINDINGS
// 24STAGE-P5's fifth axis (gates/zeroize-staging/CONTRACT.md §10 obligation 10), found by measurement
// rather than by inspection.
//
// WHAT §7's FIX GOT WRONG, and it is the FIFTH rotation of one diagnosis: containment was described by
// PATH, then by PATH and NAME-COUNT, and never by FILESYSTEM. **A DIRECTORY TREE IS NOT A FILESYSTEM.**
// An operator who mounts a volume — a DMG, a network share, a Time Machine disk, an external drive —
// anywhere under the path they gave the appliance gets a mount point that is an ORDINARY DIRECTORY, so
// filepath.Walk descends into it; the files on it are regular files (§6's IsRegular is RIGHT about them)
// with exactly one name (§7's link count is right too); and withinDir is lexical, so it agrees. Every
// bound this file had said CONTAINED. Measured, unprivileged, no sudo, with §7's fix in place:
// ShredStagingDir returned <nil>, Gone was (true,<nil>), and the operator's file on the other volume was
// UNLINKED — a whole volume as the blast radius, on every zeroize and at every boot.
//
// THE OTHER DIRECTION IS WHY THE COMPARISON IS AGAINST THE RESOLVED ROOT and why nothing here compares
// paths: macOS firmlinks and APFS volume groups mean two paths can differ without an operator mount, and
// /var -> /private/var already cost this contract one round. resolveStagingRoot has already
// EvalSymlinks'd the root, and a device comparison done wrong refuses EVERY staging dir on the box —
// which is the worse version of 24STAGE-P1, not a cautious one. Measured on this host: a t.TempDir, /tmp
// and the repo working directory are one device.
//
// A device that could not be READ is refused on the same sentence as a link count that could not be read:
// "I could not establish it" is never "it is gone". This is the OPPOSITE reading from shredFile's
// overwriteInfeasible, deliberately and for the reason recorded there — the artefacts here are
// OPERATOR-supplied and the question is whether this directory can be certified clean.
func filesystemRefusal(root, p string, info os.FileInfo, rootDev uint64) error {
	dev, ok := deviceOf(info)
	if !ok {
		return fmt.Errorf("%s: is a %s whose FILESYSTEM cannot be read on this platform, so it cannot be shown "+
			"to lie on the same filesystem as the staging directory %q — it was NOT overwritten and NOT "+
			"destroyed, and the directory cannot be certified free of mission plaintext while it is there",
			p, entryKindName(info.Mode()), root)
	}
	if dev != rootDev {
		return fmt.Errorf("%s: is a %s on a DIFFERENT FILESYSTEM (device %d) from the staging directory %q "+
			"(device %d) — something is mounted under the path this appliance was pointed at. It was NOT "+
			"overwritten, NOT removed and NOT descended into: a directory tree is not a filesystem, and these "+
			"bytes cannot be shown to be the mission's. Unmount it, or point --provision-staging-dir at a "+
			"directory the product owns", p, entryKindName(info.Mode()), dev, root, rootDev)
	}
	return nil
}

// admittable turns a pathname the walk visited into a classifiedEntry the destruction can act on, or returns
// the refusal saying why it cannot. It is obligation 11's half of the classification (CONTRACT.md §12).
//
// Two things have to hold, and NEITHER of them is a property of the entry's contents:
//
//   - the entry must have a name relative to the pinned root. filepath.Rel failing means the walk handed back
//     a path that is not under the directory it was asked to walk, which there is no honest reading of;
//   - its IDENTITY must be readable, because that is what the destruction will prove it reached. See
//     objectIdentity.
//
// Both failures are REFUSALS rather than skips, and the difference matters at exactly one place: sc.refusals
// makes stagingPlaintextGone answer (false, err), so an entry that could not be admitted can never be read as
// an absence. Skipping it would leave mission plaintext under a directory reported clean.
func admittable(root, p string, info os.FileInfo) (classifiedEntry, error) {
	rel, rerr := filepath.Rel(root, p)
	if rerr != nil {
		return classifiedEntry{}, fmt.Errorf("%s: cannot be named relative to the staging directory %q, so it "+
			"cannot be destroyed through it — it was NOT overwritten and NOT removed, and the directory cannot "+
			"be certified free of mission plaintext while it is there: %w", p, root, rerr)
	}
	id, ok := identityOf(info)
	if !ok {
		return classifiedEntry{}, fmt.Errorf("%s: is a %s whose IDENTITY (filesystem and inode) cannot be read "+
			"on this platform, so the destruction could never show that the object it writes is the object that "+
			"was classified — it was NOT overwritten and NOT removed. \"I could not establish it\" is never "+
			"\"it is gone\"", p, entryKindName(info.Mode()))
	}
	return classifiedEntry{path: p, rel: rel, id: id}, nil
}

// restoreOwnedMode gives back the permission bits a job took away from an entry in an APPLIANCE-OWNED root, so
// that the one thing the destroyer needs from that entry — to descend it, or to open it for writing — is
// possible again. It is the fix for OPEN-FINDINGS 24SPILL-P22 (HIGH) and the `chmod000-file` arm of 24SPILL-P23
// (gates/hostile-job/CONTRACT.md §3.5/§3.6).
//
// WHY THIS IS LEGAL HERE AND NOWHERE ELSE IN THIS FILE. A mode inside the compute root was set by
// model-generated code running in the jail; the appliance created the directory and nothing else may write in
// it. Honouring that mode is honouring an adversary's instruction, and the instruction is "you may not look
// here" — the one instruction a destroyer must never take. In an operatorSupplied tree the same bits may be the
// operator's own decision about the operator's own data, so this function is never called for that tree.
//
// IT IS A WIDENING, NEVER A CLEARING: the entry keeps whatever it had and gains only `want`. Nothing here reads
// bytes, follows a link or removes anything, and it goes through the PINNED ROOT (obligation 11) so no name it
// resolves can leave the tree — os.Root's own documented chmod race is bounded by that: the worst it can do is
// land on a link ENTRY inside the root instead of the object behind it, and the destruction still re-proves the
// identity on the descriptor it writes (identityRefusal). A mode this widens is a mode on an entry that is
// about to be destroyed.
func (sc *stagingScan) restoreOwnedMode(root, p string, info os.FileInfo, want os.FileMode) error {
	if info.Mode().Perm()&want == want {
		return nil // the job took nothing away; no syscall, which is the ordinary case
	}
	rel, rerr := filepath.Rel(root, p)
	if rerr != nil {
		return fmt.Errorf("%s: cannot be named relative to the root %q, so the mode the job set on it cannot be "+
			"restored through the pinned descriptor: %w", p, root, rerr)
	}
	if cerr := sc.root.Chmod(rel, info.Mode().Perm()|want); cerr != nil {
		return fmt.Errorf("%s: is a %s the job left at mode %#o and the destroyer could not restore the %#o it "+
			"needs to render this appliance-owned tree clean: %w", p, entryKindName(info.Mode()),
			info.Mode().Perm(), want, cerr)
	}
	return nil
}

// scanStagingDir is the ONE traversal, and it now classifies. See stagingScan.
//
// A dir that does not exist yields nothing and no error: nothing is there, which is the question being
// asked. A dir that cannot be READ is an error, because "I could not look" is never "it is gone".
//
// IT PINS THE ROOT BEFORE IT WALKS IT (obligation 11, CONTRACT.md §12, OPEN-FINDINGS 24STAGE-P7), and the
// ORDER is the property: os.OpenRoot is a descriptor for the directory, so everything classified below is
// classified THROUGH an identity that a later os.Rename of that directory — or of any component of the path
// leading to it — cannot change. Measured: the handle keeps working after the root is renamed away.
//
// The walk itself is still filepath.Walk over PATHNAMES, deliberately and with the residual named. It is the
// classification, and every entry-type obligation in this file (3, 4, 10) depends on its os.Lstat semantics —
// Walk does not follow symlinks, which is what makes classifyLink the only place link-following is decided.
// A concurrent mutator can therefore still fool the walk into classifying an object outside the root; what it
// CANNOT do is cause a destruction there, because the identity the walk captured is of the object it was
// fooled by and that object is not reachable through the pinned root. The destruction refuses instead.
//
// EVERY CALLER MUST release THE RESULT. There are two, and both defer it.
//
// `own` IS THE THREAT MODEL AND IT COMES FROM THE CALLER (OPEN-FINDINGS 24SPILL-P22/P23; see treeOwnership).
// Nothing under `dir` can influence it, which is the entire difference between it and the `censusComplete`
// boolean it rescues: that one was computed from the tree an adversary writes in.
func scanStagingDir(dir string, own treeOwnership) stagingScan {
	var sc stagingScan
	if dir == "" {
		return sc
	}

	root, rerr := resolveStagingRoot(dir)
	if rerr != nil {
		sc.unknown = append(sc.unknown, rerr)
		return sc
	}
	if root == "" {
		return sc
	}

	// THE PIN, and it is taken before a single entry is classified. A root that cannot be opened as a
	// directory is not a bound, so nothing under it is destroyed — the same answer obligations 5 and 10 give
	// to a link count and a device that cannot be read, and the same reason: "I could not establish it" is
	// never "it is gone".
	pinned, perr := os.OpenRoot(root)
	if perr != nil {
		sc.unknown = append(sc.unknown, fmt.Errorf("staging dir %q (resolved to %q) could not be opened as a "+
			"directory to destroy through, so nothing under it can be shown to be the object it was classified "+
			"as and NOTHING was destroyed: %w", dir, root, perr))
		return sc
	}
	sc.root = pinned

	// The BOUND for obligation 10, read once — and read off the PINNED DESCRIPTOR rather than off a second
	// os.Lstat of the pathname, because a bound re-derived from a name is the defect of §12 in the one place
	// this file establishes its own bound. A root whose own filesystem cannot be established is not a bound at
	// all, so nothing under it may be destroyed.
	rootInfo, rierr := sc.root.Stat(".")
	if rierr != nil {
		sc.unknown = append(sc.unknown, fmt.Errorf("staging dir %q (resolved to %q): cannot tell what it is: %w",
			dir, root, rierr))
		return sc
	}
	rootDev, rootDevOK := deviceOf(rootInfo)
	if !rootDevOK {
		sc.unknown = append(sc.unknown, fmt.Errorf("staging dir %q (resolved to %q): its FILESYSTEM cannot be "+
			"read on this platform, so nothing under it can be shown to belong to it and nothing was "+
			"destroyed", dir, root))
		return sc
	}

	// THE CENSUS OF NAMES (OPEN-FINDINGS 24SPILL-P19, containmentRefusal). regulars holds every regular file
	// the walk ADMITTED, in walk order, and nameCensus tallies how many names each OBJECT was found under
	// inside this root. Neither can be decided during the walk: whether an object's other name is inside the
	// root is a question about the WHOLE tree, and the walk has not finished seeing it yet.
	//
	// censusGap is the honest half. A count the traversal could not read, or an identity it could not read,
	// means a name may exist inside this root that nothing tallied — and a census with a hole in it proves
	// nothing. It is tracked separately from sc.unknown because the two are different failures with the same
	// consequence: sc.unknown is "I could not look there", this is "I looked and could not tell what I saw".
	var regulars []classifiedEntry
	nameCensus := map[objectIdentity]uint64{}
	censusGap := false

	// restored is every path this traversal has ALREADY tried to make descendable again, and it is what makes
	// the retry below a single attempt rather than a loop: a directory that cannot be fixed is visited with an
	// error twice and reported once. (OPEN-FINDINGS 24SPILL-P22.)
	restored := map[string]bool{}

	// filepath.Walk, not one ReadDir: a subdirectory is as durable as the top level, and an artefact moved
	// into one is exactly the rename-instead-of-destroy that a name list cannot catch. Walk does not follow
	// symlinks, which is what makes the classification below the only place link-following is decided.
	//
	// IT IS A NAMED VARIABLE BECAUSE IT RE-ENTERS ITSELF, and that is 24SPILL-P22's fix in one line: a
	// directory an appliance-owned tree's own writer made undescendable is made descendable again and WALKED,
	// rather than becoming the tree-global "I could not look" that refused every multi-named object in it.
	var visit filepath.WalkFunc
	visit = func(p string, info os.FileInfo, err error) error {
		if err != nil {
			// A directory we cannot descend into may hold mission plaintext. Recorded, never skipped
			// silently — this is the branch where an absence would be inferred from a failure to look.
			//
			// AND IN AN APPLIANCE-OWNED ROOT IT IS FIRST AN ADVERSARY MOVE TO DEFEAT (OPEN-FINDINGS
			// 24SPILL-P22, gates/hostile-job/CONTRACT.md §3.5). filepath.Walk calls this function with the
			// readdir error, so the mode is already known to have blocked the descent; the destroyer owns this
			// tree, so it restores the descendability and WALKS THE SUBTREE — the bytes behind the wall are
			// classified and destroyed like any others, and sc.unknown stays empty, so censusComplete below is
			// no longer a switch the tree's writer can throw.
			//
			// ONLY A FAILURE THAT SURVIVES THE RESTORE IS "I COULD NOT LOOK", which is what keeps this a
			// fail-safe: a real EIO, a device fault, or a mode this destroyer could not change is still
			// sc.unknown, still refuses every multi-named object, and still makes Gone answer (false, err).
			if own == applianceOwned && info != nil && info.IsDir() && !restored[p] {
				restored[p] = true
				if cerr := sc.restoreOwnedMode(root, p, info, 0o700); cerr != nil {
					sc.unknown = append(sc.unknown, fmt.Errorf("%s: cannot be examined for mission plaintext and "+
						"the mode standing in the way could not be restored: %w", p, errors.Join(err, cerr)))
					return nil
				}
				if werr := filepath.Walk(p, visit); werr != nil {
					sc.unknown = append(sc.unknown, fmt.Errorf("%s: was made descendable again but still could "+
						"not be walked for mission plaintext: %w", p, werr))
				}
				return nil
			}
			sc.unknown = append(sc.unknown, fmt.Errorf("%s: cannot be examined for mission plaintext: %w", p, err))
			return nil
		}
		if info == nil {
			return nil
		}

		// OBLIGATION 10, and it is asked of EVERY entry rather than only of the regular files. A symlink on
		// a mounted volume is removed by the prune loop, and os.Remove on it writes to that volume's
		// directory; a mount POINT is where the tree stops being one filesystem, so it is refused and NOT
		// descended into — walking it would drag a network share or a Time Machine volume into a boot sweep
		// that runs unauthenticated at every boot. The root itself is the bound and cannot be outside it.
		if p != root {
			if refusal := filesystemRefusal(root, p, info, rootDev); refusal != nil {
				sc.refusals = append(sc.refusals, refusal)
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}

		if info.IsDir() {
			// THE OTHER HALF OF 24SPILL-P22, and it is the mode the ERROR BRANCH ABOVE CANNOT SEE. `chmod(d, 0)`
			// blocks the descent, which is loud; `chmod(d, 0o500)` blocks nothing the walk does and blocks every
			// UNLINK inside it, which is the same permanent denial arriving quietly — an entry cannot be removed
			// from a directory the destroyer cannot write. So in an appliance-owned tree every directory the
			// walk admits is made workable here, before any child of it is classified.
			//
			// A FAILURE IS DELIBERATELY NOT REPORTED HERE, and the reason is that reporting it would be a fact
			// about the future: if the restore did not help, every entry it blocks refuses AT ITS OWN SITE and
			// names itself (shredTarget's refusal, or this branch's error arm on the next walk), and if it did
			// help there is nothing to report. A pre-emptive refusal would make Destroy() return an error over a
			// tree it went on to destroy completely — 24ZERO-P2's shape, pointing the other way.
			if own == applianceOwned {
				_ = sc.restoreOwnedMode(root, p, info, 0o700)
			}
			return nil
		}

		// OBLIGATION 11's half of the classification, and it is asked of every entry that is about to be
		// ADMITTED to either set. `rel` is the only name the destruction will resolve and `id` is what it
		// must prove it reached; an entry missing either cannot be destroyed through the pin, so it takes
		// the treatment obligations 4, 5, 8 and 10 already chose — refused, NAMED, and left where it is.
		entry, refusal := admittable(root, p, info)
		if refusal != nil {
			sc.refusals = append(sc.refusals, refusal)
			if info.Mode().IsRegular() {
				// A regular file whose identity is unreadable is a name for SOME object that this census
				// cannot attribute — so the census has a hole in it and may not discharge anything below.
				censusGap = true
			}
			return nil
		}

		switch {
		case info.Mode().IsRegular():
			// IsRegular, not !IsDir. That one word is 24STAGE-P3.
			//
			// ...and being right about the KIND is not being right about the BOUND, which is 24STAGE-P4: a
			// second name for these bytes puts them outside this destruction's scope while the entry itself
			// stays a perfectly ordinary regular file.
			//
			// THE BOUND IS DECIDED AFTER THE WALK AND NOT HERE, and that is 24SPILL-P19 (containmentRefusal).
			// "Are all of this object's names inside this root" is a question about the whole tree; asked
			// here, mid-walk, the only answer available is "I have not seen another one YET", which is what
			// made the refusal unconditional. So the count is READ here — on the os.Lstat the walk already
			// did, and read once — and the entry is held for the tally below. sc.plaintext is still the only
			// set shredFile is ever pointed at, and it is still filled from this one traversal, so the
			// destruction and the observation still inherit the same bound.
			names, ok := hardLinkCount(info)
			if !ok {
				sc.refusals = append(sc.refusals, fmt.Errorf("%s: is a regular file whose NUMBER OF NAMES "+
					"cannot be read on this platform, so it cannot be shown to lie inside the staging "+
					"directory %q — it was NOT overwritten and NOT destroyed, and the directory cannot be "+
					"certified free of mission plaintext while it is there", p, root))
				// ...and no other entry sharing these bytes may be discharged by the census either: this
				// name was never tallied, so every tally that could include it is short by an unknown amount.
				censusGap = true
				break
			}
			entry.names = names
			nameCensus[entry.id]++
			regulars = append(regulars, entry)
			// THE `chmod000-file` ARM OF 24SPILL-P23 (gates/hostile-job/CONTRACT.md §3.6). A regular file the
			// job left at mode 0 DOES hold bytes, so it is not litter and it is not removed — removing it
			// without an overwrite is 24STAGE-P2, the directory entry gone and the plaintext still on the
			// medium. In a tree the appliance owns it is instead made WRITABLE again and destroyed properly,
			// here rather than in the destruction loop because this is the one place the mode was read.
			//
			// The failure is not reported here for the reason the directory branch above gives: shredTarget
			// refuses and NAMES the file if the restore did not help, and that refusal is the honest one — it
			// is about the descriptor, taken at the moment of the write.
			if own == applianceOwned {
				_ = sc.restoreOwnedMode(root, p, info, 0o200)
			}
		case info.Mode()&os.ModeSymlink != 0:
			sc.classifyLink(root, entry, own)
		case own == applianceOwned:
			// A device node, a socket or a fifo IN A TREE THE APPLIANCE OWNS is the job's litter: there are no
			// bytes here to overwrite, so there is nothing to preserve, and leaving it was a permanent denial
			// of the box's one capture response (OPEN-FINDINGS 24SPILL-P23, CONTRACT.md §3.6). It is REMOVED,
			// and the fifo's own hazard is why the removal is the only safe treatment: shredFile's
			// os.OpenFile(p, O_WRONLY, 0) BLOCKS FOREVER on a named pipe with no reader, and pruneClassified
			// opens nothing at all.
			sc.litter = append(sc.litter, entry)
		default:
			// A device node, a socket or a fifo. None of them is the mission's plaintext, and a fifo is
			// actively hostile to the destruction: shredFile's os.OpenFile(p, O_WRONLY, 0) BLOCKS FOREVER
			// on a named pipe with no reader, which would hang the one irreversible act in the product
			// with no timeout anywhere on the path. Reported, because "there is something here I did not
			// handle" is not "it is gone".
			sc.refusals = append(sc.refusals, fmt.Errorf("%s: is a %s, not a file — it was NOT opened and "+
				"NOT destroyed, and the staging directory cannot be certified clean while it is there",
				p, entryKindName(info.Mode())))
		}
		return nil
	}

	werr := filepath.Walk(root, visit)
	if werr != nil {
		sc.unknown = append(sc.unknown, fmt.Errorf("walking staging dir %q: %w", root, werr))
	}

	// THE CENSUS IS CLOSED HERE, and only now can containmentRefusal be asked (OPEN-FINDINGS 24SPILL-P19).
	//
	// censusComplete is the precondition of the whole proof: every place under this root was looked at, and
	// every entry that was looked at could be named and identified. sc.unknown is "I could not look" — the
	// walk error above, an undescendable directory, an unresolvable root — and censusGap is "I looked and
	// could not tell what I saw". Either one and a matching tally means nothing, because the name that would
	// have broken the match is precisely the one that was not counted.
	//
	// AND THAT PRECONDITION WAS ARMED BY THE TREE'S OWN WRITER, WHICH IS OPEN-FINDINGS 24SPILL-P22 (HIGH,
	// prover pass 94; gates/hostile-job/CONTRACT.md §3.5). Every sentence above is still true, and it was
	// still the wrong shape for an appliance-owned root: `censusComplete` is one tree-global boolean and
	// model-generated code armed it with a single `os.chmod(d, 0)` inside its own scratch, which refused EVERY
	// multi-named object in the whole tree — 24SPILL-P19's two harms in full, from a directory that holds
	// nothing.
	//
	//	⭐ A PROOF'S PRECONDITION IS AS ATTACKER-CONTROLLED AS THE PROPOSITION IT DISCHARGES.
	//
	// The fix is NOT here and deliberately not: this line is the honest reading of what the walk found, and
	// weakening it would be the cheapest green (an incomplete census discharging a refusal is 24STAGE-P4
	// waiting). What changed is UPSTREAM, in the walk — in an applianceOwned tree a mode the job set is
	// restored and the subtree walked, so "the job chmod'd a dir" is no longer something sc.unknown can
	// contain. Only a failure that survives that restore reaches this line, and it should refuse.
	//
	// THE ORDER IS THE WALK'S, deliberately: the entries are decided in the sequence they were found, so the
	// destruction below writes in the same order it did before this change and a reader comparing two runs is
	// comparing the same list. A map's iteration order is not a thing an operator should have to read a 500
	// body through.
	// AND ONE NAME PER OBJECT IS THE ONE THAT GETS SHREDDED. The others are surplus DIRECTORY ENTRIES for
	// bytes that are about to be overwritten at the retained name, so they are removed rather than written
	// through — see surplusNames, and ShredStagingDir for why the order is not free. The retained one is the
	// FIRST the walk found, so which name an operator reads in a refusal does not change between two runs
	// over the same tree.
	censusComplete := len(sc.unknown) == 0 && !censusGap
	shreddingAt := map[objectIdentity]bool{}
	for _, e := range regulars {
		if refusal := containmentRefusal(root, e, nameCensus[e.id], censusComplete); refusal != nil {
			sc.refusals = append(sc.refusals, refusal)
			continue // NOT plaintext this destruction may touch. See containmentRefusal.
		}
		if shreddingAt[e.id] {
			sc.surplusNames = append(sc.surplusNames, e)
			continue
		}
		shreddingAt[e.id] = true
		sc.plaintext = append(sc.plaintext, e)
	}
	return sc
}

// shredClassified destroys ONE entry the traversal admitted, through the pin and against the identity.
//
// It is the whole of what obligation 11 changes about the destruction loop, and the argument list is the
// property: shredFile is handed a name to resolve INSIDE sc.root, the absolute path for the operator's message
// and the volume query, and the identity it must prove it reached. Nothing about "the object the traversal
// classified" is re-derived from a pathname. See destructionTarget.
func shredClassified(root *os.Root, e classifiedEntry) error {
	return shredTarget(destructionTarget{root: root, name: e.rel, display: e.path, want: &e.id})
}

// pruneClassified removes ONE entry the traversal admitted whose BYTES are not this call's business: a link
// entry (prunable), or a surplus NAME for bytes being shredded at another entry (surplusNames, OPEN-FINDINGS
// 24SPILL-P19). One function for both because it is one act with one justification — the walk reaches those
// bytes on their own entry and destroys them there, so removing this entry destroys nothing that is not
// already being destroyed, and NOTHING here opens anything for writing.
//
// THE BOUND HERE IS THE PIN, AND THE IDENTITY CHECK IS NOT CLAIMED TO BE ATOMIC WITH THE REMOVAL — said out
// loud because an overclaim in a comment is how 24STAGE-P7 survived a round (CONTRACT.md §12: a declined
// fixture recorded as a closed property). root.Lstat and root.Remove are two calls, and something may move
// between them. What CANNOT happen either way is a removal outside the staging directory, because both resolve
// through the same pinned descriptor one component at a time; and what is at stake here is a DIRECTORY ENTRY
// rather than bytes, which is why §12 records this loop as "smaller, real, and not gated".
//
// The comparison is worth making anyway: it is what turns "something moved under the sweep" from a silent
// removal of an entry nobody classified into a named refusal the operator can act on.
func pruneClassified(root *os.Root, e classifiedEntry) error {
	fi, serr := root.Lstat(e.rel)
	switch {
	case errors.Is(serr, fs.ErrNotExist):
		// The entry is already gone, which is the outcome this loop exists to produce. Not a failure — and
		// NOT inferred from a path that merely stopped resolving, because Lstat here is relative to the pin:
		// an entry whose directory was swapped away reports an ESCAPE, not an absence (measured).
		return nil
	case serr != nil:
		return fmt.Errorf("%s: the entry was NOT removed — it cannot be reached through the staging directory "+
			"it was classified in, so whatever that name resolves to now is not the entry the traversal "+
			"admitted, and removing it would be a deletion this destruction cannot account for: %w", e.path, serr)
	}
	got, ok := identityOf(fi)
	if !ok {
		return fmt.Errorf("%s: the entry was NOT removed — its IDENTITY cannot be read, so it cannot be shown "+
			"to be the entry the traversal classified", e.path)
	}
	if got != e.id {
		return fmt.Errorf("%s: the entry was NOT removed — the name now resolves to a DIFFERENT object "+
			"(filesystem %d inode %d) from the one the traversal classified (filesystem %d inode %d). "+
			"Something moved under the sweep while it was running; nothing was deleted at that name and the "+
			"staging directory is NOT certified clean. Re-run the zeroize with nothing else writing to "+
			"--provision-staging-dir", e.path, got.dev, got.ino, e.id.dev, e.id.ino)
	}
	if err := root.Remove(e.rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s: the entry could not be removed: %w", e.path, err)
	}
	return nil
}

// shredTree destroys every mission-plaintext artefact under the provisioning staging directory: the
// promoted corpus (<staging>/corpus.db, os.Rename'd there by provision_ingest.go), any partially-written
// temp corpus the separate ingestion program left behind, and EVERY sqlite sidecar of each — the measured
// survivor of the bare `_ = os.Remove(tmpPath)` was corpus.db.staging-wal, 1330792 bytes, canary_hits=476,
// mode -rw-r--r--, with the mission's paragraphs recoverable by `strings`.
//
// IT IS THE ONE CORE BEHIND TWO NAMED ENTRY POINTS (ShredStagingDir and ShredOwnedRoot, OPEN-FINDINGS
// 24SPILL-P22/P23) and it is unexported so that there is nowhere to call it from without saying which tree is
// being destroyed. See treeOwnership for why the threat model is the CALLER'S to state and not this file's to
// infer, and gates/hostile-job/CONTRACT.md §5.5 for the bound: one core parameterised at two named entry
// points, never two destroyers that can drift (24TRIP-P6).
//
// Destruction is shredFile's — overwrite, then unlink — not a bare os.Remove, which names no sidecar,
// performs no overwrite, and leaves the bytes on the medium until something else happens to write over
// them. That is 24STAGE-P2 in one character.
//
// ITS ERROR IS NEVER DISCARDED: it names every path that was still there afterwards, and it returns nil IF
// AND ONLY IF nothing carrying mission content remains anywhere under dir. A dir that does not exist is
// nil; a dir that cannot be read is an error.
//
// EVERY artefact is attempted, including the ones after a failure — the same rule shredDBFiles applies to
// the sidecars and core/cryptoshred applies to the halves, for the same reason: an artefact that cannot be
// unlinked is not a reason to leave the one beside it readable, and the refusal cannot name every survivor
// unless every path was tried. Half a shred reported honestly beats no shred reported honestly.
//
// IT IS BOUNDED BY dir (24STAGE-P3 obligation 3, CONTRACT.md §6). Only REGULAR files are ever handed to
// shredFile, because shredFile opens O_WRONLY and open(2) follows a symlink — so a link inside the staging
// dir used to have its target overwritten with random bytes wherever on the box that target lived, and the
// whole call reported nil. A destruction that is too STRONG destroys the operator's own data and claims
// success; on an appliance whose one irreversible act is this one, that is not the smaller failure. See
// stagingScan and classifyLink for what happens to everything that is not a file.
func shredTree(dir string, own treeOwnership) error {
	// Scan BEFORE destroying: removing entries from a directory that filepath.Walk is mid-read of is a
	// race with the readdir buffer, and the traversal is also the thing this function must not get wrong.
	//
	// AND THE GAP BETWEEN THE TWO IS THE SIXTH AXIS (obligation 11, CONTRACT.md §12, OPEN-FINDINGS
	// 24STAGE-P7). Every property this file establishes is a property of an OBJECT, asked ONCE, and the
	// answer EXPIRES: a bound established at time t about the object at a path is not a bound on the object
	// that path names at t+1, and this whole phase is that gap — widened at will by planting more artefacts.
	// What closes it is that nothing below is destroyed through a PATHNAME. sc.root is a descriptor taken
	// before the walk and every destruction resolves a name through it, one component at a time, refusing any
	// component that leaves it; and each entry's classified identity is re-proved on the descriptor the
	// overwrite will actually write. See classifiedEntry and destructionTarget.
	sc := scanStagingDir(dir, own)
	defer sc.release()

	var survivors []error
	// THE SURPLUS NAMES FIRST, AND THE ORDER IS THE WHOLE OF WHY THIS LOOP IS SEPARATE (OPEN-FINDINGS
	// 24SPILL-P19). These are additional directory entries for bytes the next loop is about to overwrite at
	// their retained name, and the overwrite REFUSES a descriptor with more than one name — correctly, and
	// that refusal is not touched by this fix (descriptorRefusal, obligation 12). So the surplus entries have
	// to be gone before the shred, or the shred refuses the very object this loop exists to let it reach.
	//
	// NOTHING IS LOST IF THIS FAILS PART-WAY, and that is why the order is safe in the other direction too: a
	// removed surplus name destroys no bytes (they are still named, and still about to be overwritten), and a
	// surplus name that could NOT be removed leaves the retained descriptor showing more than one name, so
	// the shred below refuses and NAMES it. The failure mode is a refusal, never a silent unlink of the last
	// name — which is the alternative gates/zeroize-staging §7 forecloses.
	for _, e := range sc.surplusNames {
		if err := pruneClassified(sc.root, e); err != nil {
			survivors = append(survivors, err)
		}
	}
	for _, e := range sc.plaintext {
		if err := shredClassified(sc.root, e); err != nil {
			survivors = append(survivors, err)
		}
	}
	// The link entries LAST, so their targets under dir have already been shredded on their own walk
	// entries. A REMOVE, never shredFile: there are no bytes here to overwrite, and an open(2) would follow
	// the link back out of the bound this loop exists to respect.
	for _, e := range sc.prunable {
		if err := pruneClassified(sc.root, e); err != nil {
			survivors = append(survivors, err)
		}
	}
	// THE JOB'S LITTER, AND IT IS EMPTY UNLESS THIS IS AN APPLIANCE-OWNED ROOT (OPEN-FINDINGS 24SPILL-P23,
	// gates/hostile-job/CONTRACT.md §3.6; see stagingScan.litter). A fifo, a socket, a device node, a symlink
	// leading out — entries with no bytes to overwrite, which the destroyer would neither overwrite nor remove,
	// each one of them a PERMANENT HTTP 500 on /v1/operator/zeroize for the life of the box. THE SAME
	// pruneClassified AS EVERY OTHER ENTRY REMOVAL: through the pin, against the classified identity, opening
	// nothing and following no link, so the symlink's target outside the root is never reached (G-HJ-g).
	//
	// IT IS THE LAST LOOP because an entry that holds no bytes cannot block any of the three above, and a
	// reader looking for the order that MATTERS should find it at the surplus names.
	for _, e := range sc.litter {
		if err := pruneClassified(sc.root, e); err != nil {
			survivors = append(survivors, err)
		}
	}
	survivors = append(survivors, sc.refusals...)
	survivors = append(survivors, sc.unknown...)
	return errors.Join(survivors...)
}

// ShredStagingDir is PATH A: the destruction of a tree an OPERATOR fills and the product does not own
// exclusively — `--provision-staging-dir`, which is what its name has always said. It is every behaviour this
// file had before OPEN-FINDINGS 24SPILL-P22/P23, unchanged and deliberately so: here "I could not look" IS the
// operator's problem, an entry the destruction cannot account for may be the operator's own data, and a refusal
// that names it is the fail-safe answer. gates/zeroize-staging is the authority on this path and every arm of
// it stays green.
//
// THERE IS EXACTLY ONE NAME PER PATH, and that is a bound rather than a tidiness (docs/04 #11/#12, and
// gates/antipattern's A03 ledger enforces it): a second exported name for this same threat model would be a
// destination a future caller could reach without stating which tree it means, which is the whole thing
// treeOwnership exists to make unstatable-by-accident.
//
// NOTHING ROUTES A TREE THROUGH THE OTHER PATH BY ACCIDENT, which is the point of there being two named
// functions instead of one function with a flag: pointing this tree at ShredOwnedRoot is a regression that is
// one identifier wide, and a reviewer can see it in a diff — G-HJ-f goes RED for it (CONTRACT.md §6).
//
// AND THE REGRESSION IS NARROWER THAN THIS COMMENT USED TO CLAIM, which matters because the wrong bound sends
// the next reader looking for the wrong damage. It said pointing this tree at ShredOwnedRoot "restores
// 24STAGE-P4 (the operator's file OUTSIDE the tree overwritten with random bytes)". That was an OVERCLAIM, and
// the mutant is what found it: G-HJ-f's first fixture asserted exactly that and stayed GREEN under g-hj-f —
// the gate passing under the very mutation it exists to catch (gates/hostile-job/CONTRACT.md §5.6).
// containmentRefusal and the no-follow rule protect an out-of-bound target in BOTH threat models; path A and
// path B reach outside this root identically, which is to say not at all. MEASURED here, path B given an
// operator tree holding a hard link to a file outside it: the refusal fires and the outside file is 50 B with
// its bytes intact.
//
// THE REAL BOUND IS THE MODE. In an operator-supplied tree the destroyer must not silently RESTORE a
// permission the OPERATOR set and descend to destroy what is behind it: a mode-0 directory here is a fact the
// operator is TOLD about, not a wall the product quietly removes. MEASURED on one fixture through both paths —
// a mode-0 dir with a file behind it — PATH A: Destroy err="cannot be examined for mission plaintext:
// permission denied", mode still ----------, the file behind it SURVIVES. PATH B: Destroy err=<nil>, mode
// restored to -rwx------, the file behind it DESTROYED. That difference needs nothing out-of-bound in the
// fixture at all, and it is what G-HJ-f asserts today.
func ShredStagingDir(dir string) error { return shredTree(dir, operatorSupplied) }

// ShredOwnedRoot is PATH B: the destruction of a tree THIS APPLIANCE CREATED whose only writer is sandboxed
// model-generated code — the compute root (ComputeHalf, the per-run cleanup in cmd/scd/compute.go, and the boot
// sweep of the same root). It is the fix for OPEN-FINDINGS 24SPILL-P22 (HIGH) and 24SPILL-P23 (MED).
//
// WHAT IT ADDS OVER PATH A, and it is exactly two things (see treeOwnership, restoreOwnedMode, stagingScan.litter):
//
//  1. A MODE THE JOB SET CANNOT BLIND THE DESTRUCTION. A directory the walk cannot descend is made descendable
//     again and walked; a file the job left unwritable is made writable and OVERWRITTEN, not removed. Only a
//     failure that survives the restore is "I could not look", and that still refuses.
//  2. AN ENTRY WITH NO BYTES IS REMOVED, NOT REFUSED. A fifo, a socket, a device node, a symlink out — the
//     job's litter in a tree the appliance owns, and its removal is what lets the census complete.
//
// WHAT IT DOES NOT ADD, because "path B swallows all refusals" is the cheapest wrong ship: no link is ever
// followed (only the link ENTRY is removed, from inside — its target outside is byte-identical, G-HJ-g), the
// filesystem bound stands (a mount point under the root is refused and not descended), the identity of every
// object is still re-proved on the descriptor the overwrite writes, and a regular file whose other names this
// traversal cannot account for is still REFUSED — a job that hard-links an operator file into its scratch and
// writes through that name is 24STAGE-P4 from the inside, and unlinking only the inside name would leave those
// bytes readable. Gone can still disagree, and it still does (property 3, TODO-24SPILL-P22-P23 §2).
//
// IT IS LEGAL ONLY FOR A TREE WHOSE SOLE WRITER IS THE JAIL. Pointing it at an operator-supplied directory is
// the regression G-HJ-f exists to catch, and there is no way to reach it except by naming it at a call site.
func ShredOwnedRoot(dir string) error { return shredTree(dir, applianceOwned) }

// stagingPlaintextGone reports whether ANYTHING remains under dir. It is the fourth half's INDEPENDENT
// observation (gates/zeroize-staging/CONTRACT.md §3): it must not consult, cache or be derived from
// whatever the destruction returned, and it must be able to DISAGREE with it — which is why it re-walks the
// filesystem rather than being handed a result. "Destroy returned nil" is precisely the evidence
// 24ZERO-P2/P3 exist to stop accepting, and it is what the pass-37 measurement caught: Shred returned
// <nil>, Survived was empty, and the canary was still readable.
//
// It reports (false, nil) for something still present, and a non-nil error when it cannot tell — which is
// never "it is gone". It never returns (true, err). This is the direction in which being wrong is
// unrecoverable: a confirm boundary that answers {"zeroized":true} because it could not look is worse than
// one that answers nothing.
//
// 24STAGE-P3 obligation 2 — A VANISHED LINK IS NOT A VANISHED CORPUS. The measured defect was here as much
// as in the destruction: the staging path was a symlink, the destruction unlinked it, and this function's
// re-walk then got ErrNotExist over the path and returned (true, nil) — an absence inferred from the
// disappearance of a NAME rather than of the mission's bytes. It cannot happen now for a structural reason
// rather than a careful one: resolveStagingRoot never treats the configured path as an artefact, so there
// is nothing for the destruction to unlink out from under this observation.
//
// IT TAKES THE SAME `own` THE DESTRUCTION TOOK, from the same call site, and that is not a leak of the
// destruction's result into the observation — it is the same FACT ABOUT THE TREE stated to both. §3 forbids
// this function from consulting what Destroy returned; it says nothing about the two of them being told which
// tree they are looking at, and they must be told the same thing or the half is two halves. What it changes
// here is what an entry MEANS: in an applianceOwned root a fifo is litter this observation counts as STILL
// PRESENT (false, nil) rather than a refusal it cannot see past (false, err) — the answer is "not gone" either
// way, which is why the destruction is the only thing that can make it true.
//
// AND THE RE-WALK MAY RESTORE A MODE IN AN APPLIANCE-OWNED ROOT, which strictly INCREASES what this function
// can find: a chmod-0 directory used to make it answer (false, err) while the bytes behind that directory went
// unexamined — it could not see them, so it could not report them. Now it looks. An observation that cannot be
// blinded is the whole of 24SPILL-P22, one level down from the destruction (and the specification test for the
// TRACKB-SEAL S1 standing detector: a sweep whose trigger is an ABSENCE is the defect it exists to catch).
func stagingPlaintextGone(dir string, own treeOwnership) (bool, error) {
	sc := scanStagingDir(dir, own)
	defer sc.release()
	if len(sc.unknown) > 0 {
		return false, errors.Join(sc.unknown...) // "I cannot tell" is never "it is gone"
	}
	if len(sc.refusals) > 0 {
		// This is the DISAGREEMENT CONTRACT.md §3 requires Gone to be capable of, on the axis §6 says it
		// must now be tested: the destruction may have returned nil over everything it could REACH, and
		// reachability is precisely what is in question. A path leading out of the staging dir is somewhere
		// this observation is not allowed to look and not allowed to guess about.
		return false, errors.Join(sc.refusals...)
	}
	// sc.litter is in this list for the same reason every other set is: it is an ENTRY THAT IS STILL THERE.
	// (false, nil) rather than (false, err) because in an appliance-owned root there is nothing here this
	// observation could not look at — the destruction simply has not removed it yet, which is a report about
	// the tree and not a report about a limit of the observer.
	if len(sc.plaintext) > 0 || len(sc.prunable) > 0 || len(sc.surplusNames) > 0 || len(sc.litter) > 0 {
		return false, nil
	}
	return true, nil
}

// StagingHalf returns the provisioning staging directory as the crypto-shred's FOURTH half, alongside the
// Secure-Enclave wrapping key, the wrapped-DEK blob (24ZERO-P2) and the mission's working plaintext
// (24ZERO-P3, SealedStore.ShredHalf).
//
// WHY IT IS A HALF AT ALL. The promoted staging corpus is mission plaintext on DURABLE storage, and it has
// no destroyer anywhere else in the product on the paths that matter: all six of ReopenCorpus's fail-closed
// exits sit upstream of the only ShredCorpusFile call, so an operator who gets a 500 keeps a decrypted
// corpus on the disk; process death between the promote and the reopen leaves it with no destroyer at all;
// and docs/00 §3 says "one zeroize renders the whole workspace unrecoverable". A zeroize that does not
// reach it makes that sentence false.
//
// The reopen's own destroy-on-every-exit obligation (ReopenCorpus) closes the window BETWEEN the promote
// and the reopen; this half is what makes the ZEROIZE whole. Both, or the finding is only half closed —
// CONTRACT.md §2, recorded there so the decision stays contestable.
func StagingHalf(dir string) cryptoshred.Half {
	// PATH A, AND THE DESTROY AND GONE BELOW ARE WHERE THAT IS DECIDED (OPEN-FINDINGS 24SPILL-P22/P23,
	// gates/hostile-job/CONTRACT.md §5.5). This is the OPERATOR's tree: it keeps every refusal, and the
	// owned-root power to restore modes and remove litter must never reach it — routing those two lines
	// through ShredOwnedRoot is the mutation G-HJ-f goes RED for. What it costs is a mode-0 directory the
	// OPERATOR set being quietly made descendable and whatever is behind it destroyed, MEASURED on one
	// fixture through both paths (see ShredStagingDir) — NOT, as this comment used to say, "24STAGE-P4
	// restored": neither path reaches outside this root, and the mutant on the fixture that claimed
	// otherwise left the gate GREEN (CONTRACT.md §5.6). They name the same tree as each other, because a
	// Destroy and a Gone that disagreed about which tree this is would be two halves.
	return cryptoshred.Half{
		// Verbatim and operator-facing: this is what an operator reads in the 500 body when this half
		// survives, and it is the only thing telling them WHICH copy of their mission is still on the box.
		// "provisioned staging corpus" and "working plaintext" have different remedies.
		Name:    "provisioned staging corpus",
		Destroy: func() error { return ShredStagingDir(dir) },
		Gone:    func() (bool, error) { return stagingPlaintextGone(dir, operatorSupplied) },
	}
}

// ComputeHalf is StagingHalf for the COMPUTE working root — the fifth half of the zeroize composition.
//
// TRACKB-SEAL Session 1, the compute member of the 24SPILL family (CENSUS-TRACKB-SEAL-S1.md §4). What lives
// under this root is `job.py` — the model-generated analysis code — the job's writable scratch, and the
// read-only corpus mount a future provisioning export will fill. All three are mission-derived: they are the
// output of a program whose input is the operator's question and corpus, which is `core/opaque`'s own
// definition of the class, and the same definition round b50 used to withhold the ingest pipeline's output
// whole rather than scrub it.
//
// WHY IT IS A HALF AT ALL, which is the same argument StagingHalf makes and worth not compressing. Before
// this, the compute root was `$TMPDIR` and its only destroyer was `os.RemoveAll` behind a `defer`: an
// UNLINK rather than an overwrite, unreached on any abnormal exit, and named by NO zeroize half — so
// `/v1/operator/zeroize` answered `{"zeroized":true}` with `Survived=[]` over the operator's generated code
// sitting readable on the same durable device as the sealed store. MEASURED on that device, not inferred.
// docs/00 §3 says "one zeroize renders the whole workspace unrecoverable"; a zeroize that does not reach
// this makes that sentence false, which is verbatim why the fourth half exists.
//
// IT REUSES THE STAGING DESTRUCTION RATHER THAN GROWING A SECOND ONE, and that is the load-bearing choice.
// `ShredStagingDir` is not "the staging dir's function" — it is this product's ONE hardened destruction of a
// DIRECTORY of mission plaintext, carrying the whole 24STAGE family's earnings: descriptor-pinned
// traversal, symlink and entry-type classification, the filesystem bound, the cost bound that turns an
// unprocessable artefact into a refusal instead of a dead appliance (24STAGE-P5), and an INDEPENDENT `Gone`
// that is allowed to disagree with it. A second destruction written for this root would be a second opinion
// about what "gone" means, and the two would drift on the axis nobody re-tested.
//
// The Name is distinct because the REMEDY is distinct: an operator reading "compute working plaintext" in a
// 500 body must not go looking for a staging corpus.
// CodeMirrorHalf is ComputeHalf's own argument, one writer over: the code root under a run dir
// (<run-dir>/code) holds every CODE-verb session's Mirror — a per-session copy of the operator's folder
// that the model's own edits land in (services/codeagent.Mirror.WriteFile) — which is mission-adjacent by
// the identical core/opaque definition ComputeHalf's own doc comment uses for the compute root, and until
// `24CODE-P3` item 3 no half named it: `main()`'s boot sweep swept only the staging corpus and the compute
// root, and the zeroize composition appended only those two plus the sealed store, so a crashed session's
// mirror survived every subsequent boot and a completed zeroize answered `{"zeroized":true}` over a
// session's model-generated edits still readable on the same durable device.
//
// REUSES ShredOwnedRoot/stagingPlaintextGone with the SAME owner (applianceOwned), not StagingHalf's
// operatorSupplied one — ComputeHalf's own argument applies here unchanged: the mirror's only writer
// (beyond the appliance's own initial copy) is model-generated edits driven through the jail's tool set
// (services/codeagent.Mirror.WriteFile/Remove), never the operator directly, so a mode or an entry it left
// is an adversary move to defeat, not the operator's data to preserve.
func CodeMirrorHalf(dir string) cryptoshred.Half {
	return cryptoshred.Half{
		// Distinct Name for the same reason ComputeHalf's own is: the remedy differs, and an operator
		// reading a 500 body must know which root survived.
		Name:    "code session mirror",
		Destroy: func() error { return ShredOwnedRoot(dir) },
		Gone:    func() (bool, error) { return stagingPlaintextGone(dir, applianceOwned) },
	}
}

func ComputeHalf(dir string) cryptoshred.Half {
	// PATH B, AND THE DESTROY AND GONE BELOW ARE WHERE THAT IS DECIDED (OPEN-FINDINGS 24SPILL-P22 HIGH /
	// 24SPILL-P23 MED, gates/hostile-job/CONTRACT.md §3.5/§3.6). The paragraph above — "it reuses the staging
	// destruction rather than growing a second one" — is still the whole argument and it is still true: ONE
	// core, one set of earnings, one Gone that may disagree. What was missing is the sentence that follows it,
	// and nothing re-asked for five rounds: THE TWO TREES HAVE DIFFERENT WRITERS. This root's only writer is
	// model-generated code in the jail, so a mode it set and an entry it left are ADVERSARY MOVES TO DEFEAT,
	// not the operator's data to preserve — and a destroyer that answered "make the tree readable and try
	// again" to bytes an adversary wrote had handed that adversary a permanent-denial switch on the box's one
	// capture response, with no terminal to clear it with (docs/00 §5).
	//
	//	⭐ WHEN A DESTROYER IS REUSED IN A NEW TREE, RE-ASK WHO IS ALLOWED TO WRITE THERE.
	//
	// The power is named at this call site and nowhere else. Nothing under the root can flip it, which is
	// exactly what `censusComplete` — a boolean computed from the tree the adversary writes in — could not say.
	return cryptoshred.Half{
		Name:    "compute working plaintext",
		Destroy: func() error { return ShredOwnedRoot(dir) },
		Gone:    func() (bool, error) { return stagingPlaintextGone(dir, applianceOwned) },
	}
}
