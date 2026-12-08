# brain

A rear-node AI client for a TAK network. It sits on an ATAK network as a receive-only client, takes the
operators' feeds (CoT, mission packages, video, voice), runs TAK-ML models over them, and uses language
models to write reports and surface what is worth a look while the op is in flight.

It is the second product on the superConductor core. superConductor is the air-gapped, lineage-strict
evidentiary appliance; brain is the networked, operationally-tiered tactical one. They share L0–L3 and
the governance spine and differ by constitution, not by mode bit. `docs/00-PRODUCT.md` says what it is;
`docs/01-ARCHITECTURE.md` says exactly where it departs from superConductor and why.

Status: phase 1 (core imported, specs). Renamed from takBrain 2026-12-08. Core provenance: `docs/CORE-IMPORT.md`.
