//go:build !unix

package artefact

import "os"

// hardLinkCount cannot be answered on this platform, and it says so rather than guessing 1 — gates/STORE
// (G-STOREq), OPEN-FINDINGS 24SEC-8.
//
// os.FileInfo carries no portable link count, so the answer lives behind a build tag exactly as
// entryTypeOpenFlags and noFollowOpenFlag do. What is different here is the CONSEQUENCE, and it is the
// opposite of theirs: those two constants degrade to 0 and leave their obligation UNENFORCED on this
// platform, which open_other.go states at length as a hole with a name. This one degrades to "I do not know",
// and refuseASecondName treats that as a REFUSAL — so on this platform the store's manifest read fails
// closed for every artefact, always.
//
// THAT IS THE FAIL-SAFE DIRECTION AND IT IS CHOSEN, NOT INHERITED. *"I could not establish it" is never "it
// is fine"* is the rule derivedDir states for its own Lstat and the rule
// services/knowledge/staging_links_other.go takes for the identical helper — there, descriptorRefusal refuses
// EVERY artefact before a byte is written, on this same sentence, on the one irreversible path in the
// product. A read has less to lose than a destruction, but the thing being decided is the same thing: whether
// the bytes about to be treated as this appliance's own artefact are only this appliance's.
//
// WHAT IT COSTS TODAY, stated rather than assumed: nothing measurable, and for a narrower reason than the
// constants above give. ReadWholeNoFollow has exactly ONE caller — services/inference/ollama_store.go's
// manifest read — and that caller reads a store the operator provisioned with Ollama, which this platform
// does not run (open_other.go's own last sentence). ReadWhole is untouched, so the boot path — the loadout,
// the operator pubkey, the mission key — is not affected in either direction. If Ollama ever runs here, this
// is a platform on which the store reads nothing, which is a loud failure and not a silent one.
//
// NOTHING IN gates/STORE OBSERVES THIS EITHER WAY: the gate runs on the platform the appliance ships on, so
// its green says nothing about this file. Stated so it is not read as coverage.
func hardLinkCount(os.FileInfo) (uint64, bool) { return 0, false }
