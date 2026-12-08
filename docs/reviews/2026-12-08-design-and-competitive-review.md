# Design and competitive review — 2026-12-08

The full review is the shared doc "brain — design and competitive review"
(https://claude.ai/artifact/R5FWhoM2pXjUVpC2CQ3N21). This file records its conclusions in the repo.

- **Position.** Laptop-scale HQ analyst that fuses CoT, voice and video and cites every line. The primes (Maven
  Smart System, Lattice) fuse at theatre scale; video point tools (Jagwire, Knogin, Safe Pro) push detections
  into TAK; agentic ATAK plugins (CUST/OS, TAK Copilot) assist the operator on the phone. None reviewed does
  cross-modal fusion with evidence for a small team.
- **Adopt.** Detections as map objects; MISB ST 0601 KLV geo-registration; local speech-to-text; audit trail;
  track persistence.
- **Avoid.** VLM captioning of every frame (detector + tracker always, VLM on events); heavy models on the
  phone; acting on the net; summaries without evidence.
- **Lead on.** Cross-modal joins with the reason given; reports where every line is cited or UNKNOWN;
  speakers bound to callsigns (Mumble user ↔ ATAK callsign ↔ CoT UID).
- **Demo.** 15-minute synthetic patrol to a bridge: radio report of two vehicles, drone detection of the same,
  fused insight, Ask with an UNKNOWN, one-click SITREP with clickable evidence.
- **Build plan.** Seven gated phases; minimum demo after phase 4 (video lane).
