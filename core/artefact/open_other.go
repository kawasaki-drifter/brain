//go:build !unix

package artefact

// entryTypeOpenFlags asks for nothing here, and the consequence is stated rather than discovered: this platform
// has no O_NONBLOCK, so BR-5 (gates/bounded-read/CONTRACT.md §4) is not enforced at the open and a whole-file
// read of a named pipe with no peer would block exactly as it did before OPEN-FINDINGS 24COST-P4.
//
// AND SINCE 24COST-P7 THE HOLE IS WIDER THAN IT WAS, WHICH IS WHY THIS FILE IS BEING RE-STATED RATHER THAN
// LEFT. BR-7 makes the class every OPEN — buffered, streaming, or for append — so what is unenforced here is
// no longer one function's read: it is `verifyBlob`'s Merkle hash and both boot-path append logs as well,
// each of which was MEASURED to block on a fifo on the platform this appliance actually ships on.
//
// Nothing backstops it — the entry-type refusal it exists to make reachable is BELOW the open, so on this
// platform that refusal keeps the property it was measured to have: present, correct, and unreachable for
// the one entry type it names.
//
// It costs nothing today for the same reason the destruction's seam records: this platform cannot provision a
// mission at all (`newRAMScratch` needs /dev/shm, services/knowledge/ramscratch_other.go), so no artefact in
// the class is read on it. It is a hole with a name, not a silence.
const entryTypeOpenFlags = 0

// noFollowOpenFlag asks for nothing here either, and the hole it leaves is the SECOND half of a fix rather
// than the whole of one — gates/STORE (G-STOREn), OPEN-FINDINGS 24SEC-3.
//
// On a platform with O_NOFOLLOW, a content-addressed blob planted as a SYMLINK is refused twice over: the
// presence half by `Available`'s os.Lstat, which is portable and does hold here, and the read half by this
// flag, which does not. So what is unenforced on this platform is precisely the CONTENT ORACLE — verifyBlob
// would open, read and hash whatever the link reaches and could print that file's sha256 into an
// operator-facing refusal, which is the half of 24SEC-3 that had teeth. Stating which half survives matters
// more than stating that a half does: a future reader must not take Available's refusal as evidence that
// the read is contained, because on this platform the two answers come from different places and only one
// of them is here.
//
// AND SINCE 24SEC-5 THE ENUMERATION ABOVE NAMES ONLY ONE OF TWO CALLERS, WHICH IS WHY THIS BLOCK IS BEING
// EXTENDED RATHER THAN LEFT. `ReadWholeNoFollow` (read.go, BR-9) is the second, and the store's MANIFEST
// derivation reads through it — so what is unenforced here is no longer only a blob's content oracle. On
// this platform a symlink at `manifests/<registry>/<namespace>/<name>/<version>` is followed exactly as it
// was before the fix: `Available` true, `Resolve` returning an out-of-root file's own sha256 as the
// artefact's IDENTITY, `Open` yielding its bytes, `VerifyArtefact` nil, plus the size, first-byte and
// existence oracles G-STOREo measures. That is the whole of `24SEC-5`, surviving here. **Nothing in
// `gates/STORE` observes this**: the gate runs on the platform the appliance ships on, so its green says
// nothing about this file — a hole with a name, stated so it is not read as coverage.
//
// It costs nothing today for the same two reasons as before, and they are the only thing holding it: no
// mission can be provisioned on this platform at all, and Ollama does not run on it either, so there is no
// store to point a link into. If either stops being true, this constant is a fix that was never applied
// here rather than a limit that was accepted.
//
// It costs nothing today for the same reason as the constant above, and for one more: OllamaStore reads a
// store the operator provisioned with Ollama, which this platform does not run either.
const noFollowOpenFlag = 0
