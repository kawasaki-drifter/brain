# brain — data sources

*2026-12-10 · phase 5. Every non-synthetic dataset or file brain's build or demo touches: licence,
citation, where it lives, what it is used for. CLAUDE.md rule 5: synthetic, or openly licensed real
data that is credited and kept outside the repo — nothing here is committed to the repo.*

## AU-AIR

| | |
|---|---|
| Dataset | AU-AIR: a multi-modal UAV dataset for low altitude traffic surveillance |
| Licence | **CC BY**, per the dataset's own download page (bozcani.github.io/auairdataset, archived via
`raw.githubusercontent.com/bozcani/bozcani.github.io`): "You are free to use AU-AIR dataset and all
empirical data and metadata under the CC-BY licence, requesting appropriate credit if you do." Noted
discrepancy: `annotations.json`'s own embedded COCO-style `licenses` block names "Attribution-NonCommercial-ShareAlike"/"Attribution-NonCommercial" — boilerplate inherited from the COCO annotation-format template, not re-stated anywhere in the paper or the page's own download terms. The page's explicit, dated grant is treated as authoritative here (recorded so a later reader can re-check, not silently resolved). |
| Citation | I. Bozcan and E. Kayacan, "AU-AIR: A Multi-modal Unmanned Aerial Vehicle Dataset for Low Altitude Traffic Surveillance," IEEE International Conference on Robotics and Automation (ICRA), 2020. |
| Source | `bozcani.github.io/auairdataset` is dead (DNS redirects to a now-404ing custom domain) — the real
Google Drive links (Frames 2.2GB, Annotations 3.9MB) were recovered from the page's own last-known
source (`raw.githubusercontent.com/bozcani/bozcani.github.io/master/auairdataset.html`); both are
single files, not folders, despite the page's folder-shaped `open?id=` links. See
`ops/phase-5/BUILD-REPORT.md` "AU-AIR: finding the dataset" for the full recovery trail. |
| Stored at | `~/.brain/datasets/au-air/` (outside the repo; `annotations/annotations.json` 3.9MB, `images/` 2.3GB, 32,823 JPEGs + the generated `demo/` clip/KLV/ground-truth) |
| Used for | The demo's real drone footage: a 497-frame (99.4s at the source's fixed 5fps), near-nadir,
vehicle-dense window (session `frame_20190905142119_x`, frame indices 2556–3056), rebuilt as H.264
MPEG-TS with MISB ST 0601 KLV written from the dataset's own per-frame GPS/altitude/IMU telemetry,
run through RF-DETR, and used as the rebased demo scenario (`ops/phase-5/BUILD-REPORT.md` "AU-AIR
clip selection" and "Rebased demo scenario"). |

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
