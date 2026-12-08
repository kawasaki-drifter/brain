//go:build unix

package artefact

import (
	"os"
	"syscall"
)

// hardLinkCount reports how many NAMES the artefact's bytes have, and whether that could be established at
// all — gates/STORE (G-STOREq), OPEN-FINDINGS 24SEC-8 (MED, prover pass 61).
//
// IT IS A COPY OF services/knowledge/staging_links_unix.go's FUNCTION OF THE SAME NAME, AND DELIBERATELY SO.
// L0 may not import L1 (docs/05 §1, and the depguard rule that enforces it), and the alternative — exporting
// it from knowledge and having core depend upward — is the layer inversion that rule exists to stop. read.go's
// kindName is already here on exactly this reasoning and says so; the name is kept identical so that a grep
// finds both homes and this paragraph.
//
// st.Nlink is uint16 on darwin and uint64 on linux, hence the conversion rather than a bare return: this
// package compiles for both, and the caller only ever compares against 1.
//
// THE ok RESULT IS NOT DECORATION, and it is the same sentence the sibling carries. A count that could not be
// read is the difference between "these bytes have one name" and "I do not know how many names these bytes
// have", and refuseASecondName turns on that distinction: *"I could not establish it" is never "it is fine"*.
//
// IT IS ASKED OF A FileInfo THE CALLER ALREADY HOLDS, WHICH IS THE WHOLE REASON THIS IS CHEAP AND SAFE.
// openDecided fstats the DESCRIPTOR and hands that FileInfo back so the bound is computed from the object
// rather than from a re-derived pathname (open.go, 24STAGE-P6/24STAGE-P9). st_nlink sits in the same struct
// stat as st_size, so this answer arrives from the same syscall on the same object with no second resolution
// of the name and therefore no window — which matters here more than usual, because the lstat-then-open
// window at this file's sibling derivation is an OPEN ROW (24SEC-11, prover pass 63, measured 5/5 with
// RENAME_SWAP). A fix for 24SEC-8 that re-derived the path to count its links would have shipped that row's
// defect inside the patch that closed this one.
func hardLinkCount(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	return uint64(st.Nlink), true
}
