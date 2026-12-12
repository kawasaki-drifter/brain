# Phase 6 brief — BUILDER, round 7 (premise check + NLI support)

*Written 2026-12-12 by the adjudicator after round-6 review (`ops/phase-6/REVIEW.md`, commit 08c2518, VERDICT:
FAIL). Operator ruling, 2026-12-12 13:35: "Go ahead" on (1) a deterministic question-premise check and (2) the
small NLI entailment model replacing the lexical-support guard. **The NLI model only checks claims; it never
writes them.** Work on `phase-6`. Foreground only, no background agents or tasks; commit after every step and
append to BUILD-REPORT.md as you go (the driver refuses the reviewer on a dirty tree). Record the ruling in
`docs/00-PRODUCT.md` §7 and amend `docs/01-ARCHITECTURE.md` §2.4.*

## Fix 1 — question-premise check, before the analyst is called (round-6 finding 1, Q4)

Extract the question's presupposed content (the predicates and entities it assumes: "Why did X fire on Y?"
presupposes X fired on Y). If the store contains no observation supporting a presupposition (deterministic first;
the NLI model may be used to test store text against the premise), return without calling the analyst:
`UNKNOWN — nothing in the store supports that <premise>`. Port superConductor's `questionPremiseMismatch` logic from
the imported `api/grounding` where it fits. Questions with no presupposition (what/where/how many) pass through.

## Fix 2 — NLI support replaces lexical support (round-6 finding 2, 40% wrongful refusals)

1. Use the imported `services/entail` with an NLI cross-encoder. Fetch an Apache-2.0 / MIT licensed NLI model
   (e.g. the DeBERTa-v3 NLI cross-encoder family) and tokenizer **from its public source into
   `~/.brain/models/nli/`**, export/convert to ONNX if needed, record licence and SHA-256 in
   `docs/DATA-SOURCES.md` (model section) and pin it through the loadout path (fails closed). **Never copy model
   files or binaries from superConductor's install or state.** The entail helper command may be ported from
   superConductor's `cmd/scd-entail` source (read-only reference) into brain's own `cmd/brain-entail`.
2. Each claim must be **entailed** by the concatenated text of its cited evidence (threshold configured; record the
   value and why). Keep the relevance, absence and contentless guards; remove the lexical-support guard (or keep it
   only as a diagnostic, never as a veto).
3. Measure claim-check latency; it must keep Ask ≤ 20 s and SITREP ≤ 60 s.

## Proof

- G-ANA-12 (builder's set, ≥ 29 cases): 0 wrongly answered, ≤ 10 % wrongly refused.
- Add the round-6 reviewer's specimens R7–R10 (wrongly refused) and Q4 to the set; all must now be right.
- Write **10 more unseen-style paraphrase and false-premise questions** of your own into a separate held-out file,
  run once, report honestly (not tuned against).
- Mutants: premise check disabled → Q4 wrong (RED); NLI veto disabled → an unsupported claim gets through (RED);
  NLI digest check skipped → refused at load (RED); plus A1–A7, R1, R2, serialise-SITREP.
- `make gate-phase6-stable` green at HEAD in a clean worktree.

## Done means

BUILD-REPORT.md "Round 7" section: NLI model, licence, digest, threshold, latency; question-set and held-out
results; Q1–Q5 over live HTTP verbatim. Commit. Stop.
