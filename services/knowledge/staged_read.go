package knowledge

// The read side of the promoted staging corpus, and it exists because the WRITE side already had this
// bound and the read side three metres away did not (OPEN-FINDINGS 24COST-P1,
// gates/zeroize-staging/CONTRACT.md §13). `os.ReadFile` sizes its buffer from the artefact's APPARENT
// size, so an artefact that costs its author one block cost the appliance its address space: 1 PiB
// apparent / 8 KiB allocated at the staging path produced `makeslice: cap out of range` out of
// ReopenCorpus, which is not one of the seven exits its contract enumerates.

import (
	"fmt"

	"brain/core/artefact"
)

// readStagedCorpus reads the operator-supplied staging corpus into memory with the read BOUNDED BEFORE IT
// IS ATTEMPTED (obligation 12). corpusDir is the directory the corpus will be WRITTEN ONTO — the mission's
// RAM-backed scratch — because that is what makes the bound a question about this box rather than a number
// somebody chose.
//
// THE READ ITSELF IS NO LONGER HERE, AND THAT IS OPEN-FINDINGS 24COST-P2 (`gates/bounded-read`, BR-3). This
// function was written correctly and it was written ONCE, and the identical lever then fired unchanged at
// eight sibling reads the fix did not visit — two of them on the boot path, one of them the seal tripwire's
// own read. A fix landed at one call site is a hypothesis about a class. So the mechanism moved to
// core/artefact.ReadWhole, which is the ONE HOME BR-3 freezes, and what stays here is the only part that is
// genuinely local: WHAT THE BOUND IS for an artefact of this kind.
//
// It is also why obligation 16 (§15, the read consumes no more than the bound it was admitted under) is not
// implemented in this file. Written here it would cover this one read and leave the other nine with the
// decision bounded and the read unbounded — which is 24COST-P1's own defect committed a second time inside
// the round that exists to close it.
//
// The refusal keeps the *"read ingested corpus"* wording the caller has always used for it, because a missing
// or unreadable staging path is the same refusal it was before any of this existed.
func readStagedCorpus(path, corpusDir string) ([]byte, error) {
	bound, berr := readBound(path, corpusDir)
	if berr != nil {
		return nil, fmt.Errorf("knowledge: reopen: %w", berr)
	}
	corpus, rerr := artefact.ReadWhole(path, bound)
	if rerr != nil {
		// The bound's PROVENANCE travels with the refusal, because a number on its own tells the operator
		// nothing about what to do next. The generic refusal says what was claimed and what was allowed; this
		// wrap says where the allowance came from and what the remedy is.
		return nil, fmt.Errorf("knowledge: reopen: read ingested corpus: %w\n\nThe bound is %d bytes — the free "+
			"space on the mission's RAM-backed scratch, which is where a reopened corpus is written, so an "+
			"artefact larger than that was never servable however the read behaved. If this is the mission's "+
			"corpus, give the mission a larger scratch and re-ingest", rerr, bound)
	}
	return corpus, nil
}

// readBound reports how large a staging corpus this box may be asked to read, or why that cannot be
// established. It is obligation 12 (gates/zeroize-staging/CONTRACT.md §13) made COMPUTABLE, and it is
// deliberately the same shape as overwriteInfeasible one path over: A SIZE THIS BOX CANNOT HOLD IS NOT A
// CORPUS; A SIZE IT CAN IS.
//
// THE BOUND IS THE VOLUME THE CORPUS MUST LAND ON, and that is not a proxy for the memory question — it is
// the stronger form of it. ReopenCorpus reads the artefact into memory and then os.WriteFile's it onto the
// mission's scratch, which is a RAM DISK THIS PROCESS ALREADY MADE. So free space there is memory the box
// has already committed and proven it has: an artefact that fits on the scratch fits in this box's memory,
// and an artefact that does not was never servable no matter how the read behaved. One statfs answers both.
//
// WHY THAT MATTERS FOR THE REGIME NOBODY CAN TEST: §13 records that the executed finding used an apparent
// size above Go's maxAlloc (a recoverable panic) while the MORE SEVERE arm — an apparent size between
// available memory and maxAlloc — throws `runtime: out of memory`, which no recover() catches and which
// would kill the daemon before the deferred shred runs at all. A scratch is orders of magnitude below that
// window on any box that can run this appliance, so this bound refuses the throw regime too, and it does so
// without the gate having to enter it. That is the whole argument for freezing a mechanism here.
//
// WHY NOT A CONSTANT CEILING: §9's answer, unchanged. Any constant is either below a legitimate corpus —
// bricking POST /v1/provision/ingest, which is 24STAGE-P4's refusal-used-as-an-excuse (CONTRACT.md §9) —
// or above nothing worth refusing. G-STG-s is the arm that holds this honest.
//
// A NUMBER THAT CANNOT BE READ IS A REFUSAL HERE, and that is the OPPOSITE of overwriteInfeasible's answer
// to the same question. The direction follows the input, exactly as that helper's own comment says: its
// ordinary input is the product's own working DB and declining to destroy plaintext because a statfs failed
// is the wrong way to be wrong. THIS artefact is OPERATOR-SUPPLIED at a path the whole 24STAGE family
// graded HIGH five times, and the cost of being wrong here is an unbounded allocation from a number the
// artefact chose — so it takes stagingScan's answer and refuses what it cannot establish.
//
// THE ENTRY-TYPE REFUSAL IS NOT HERE ANY MORE, and that is not a relaxation: *"a size bound cannot bind a
// FIFO"* is true of every artefact in the class, not of corpora, so it moved into core/artefact.ReadWhole with
// the rest of the mechanism (BR-3). It is asked of the OPEN DESCRIPTOR there, one decision earlier than it was
// asked here.
func readBound(path, corpusDir string) (int64, error) {
	available, ok := availableBytes(corpusDir)
	if !ok {
		return 0, fmt.Errorf("%s: the free space on the mission's working volume could not be read, so it "+
			"cannot be shown that reading this corpus is something this box can carry out. It was NOT read — "+
			"for an operator-supplied artefact, \"I could not establish it\" is not permission to allocate "+
			"whatever size it claims", path)
	}
	return available, nil
}
