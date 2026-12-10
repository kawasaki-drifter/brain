# brain — data sources

*2026-12-10 · phase 5. Every non-synthetic dataset or file brain's build or demo touches: licence,
citation, where it lives, what it is used for. CLAUDE.md rule 5: synthetic, or openly licensed real
data that is credited and kept outside the repo — nothing here is committed to the repo.*

## AU-AIR

| | |
|---|---|
| Dataset | AU-AIR: a multi-modal UAV dataset for low altitude traffic surveillance |
| Licence | CC BY 4.0 (Creative Commons Attribution) |
| Citation | I. Bozcan and E. Kayacan, "AU-AIR: A Multi-modal Unmanned Aerial Vehicle Dataset for Low Altitude Traffic Surveillance," IEEE International Conference on Robotics and Automation (ICRA), 2020. |
| Source | https://bozcani.github.io/auairdataset |
| Stored at | `~/.brain/datasets/au-air/` (outside the repo; ≈2.2 GB) |
| Used for | The demo's real drone footage: one 60–120s near-nadir stretch with several vehicles, rebuilt as
H.264 MPEG-TS with MISB ST 0601 KLV written from the dataset's own per-frame GPS/altitude/IMU
telemetry, run through RF-DETR, and used as the rebased demo scenario (§ "AU-AIR clip" in
`ops/phase-5/BUILD-REPORT.md`). |

## ffmpeg KLV samples

| | |
|---|---|
| Files | `Day Flight.mpg`, `Night Flight IR.mpg` |
| Licence | None stated by the publisher. Local test use only — never committed to the repo, never used in
the demo (CLAUDE.md rule 5 and the phase-5 brief, Part A item 3). |
| Source | https://samples.ffmpeg.org/MPEG2/mpegts-klv/ |
| Stored at | `~/.brain/datasets/klv-samples/` (outside the repo) |
| Used for | Feeding brain's KLV decoder (`internal/door/video/klv.go`) real-world MISB ST 0601 packets
to see what it accepts and rejects, and why — a decoder stress test, not demo content. |
