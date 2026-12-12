#!/usr/bin/env python3
"""Phase 7 brief item 4: split AU-AIR by FLIGHT, never by frame, into a Roboflow-shaped COCO
dataset tree (train/valid/test, each with _annotations.coco.json) that rfdetr's training API
reads directly. Source stays read-only under ~/.brain/datasets/au-air/ (CLAUDE.md rule 5); the
output tree is written under ~/.brain/datasets/au-air-rfdetr/ (also outside the repo — only this
script is committed).

AU-AIR's own filenames encode the flight: "frame_<YYYYMMDDHHMMSS>_x[x]_<frame-index>.jpg" — the
"frame_<timestamp>_x" or "frame_<timestamp>_xx" prefix (12 distinct values across the whole
dataset) is one continuous recording session. Splitting by frame index within a session (what a
naive random 80/20 split would do) would put near-duplicate consecutive frames from the SAME
flight on both sides of train/test, which is exactly what the brief's "split by flight, never by
frame (no frames from a test flight in training)" forbids — a classic held-out-flight leak.

Split (fixed here, not re-derived at train time, so the SAME split is used for both the
pre-finetune and post-finetune evaluation — see evaluate.py):
  - test  (final held-out report, never read during training): the two largest-after-held-out
    sessions, chosen to include the exact session the phase-5 demo clip was cut from
    (frame_20190905142119_x) so the reported held-out numbers cover the demo's own footage.
  - valid (training-time loss monitoring only, not reported as the "held-out" figure): two
    smaller sessions.
  - train: the remaining 8 sessions.
"""
import json
import os
import re
import shutil
import sys
from collections import defaultdict

AU_AIR_ROOT = os.path.expanduser("~/.brain/datasets/au-air")
OUT_ROOT = os.path.expanduser("~/.brain/datasets/au-air-rfdetr")

# AU-AIR's own 8 category names (annotations.json "categories", index-ordered 0..7). COCO
# category ids here are 1-indexed (COCO convention; id 0 is commonly reserved) so AU-AIR class i
# becomes COCO category_id i+1.
CATEGORIES = ["Human", "Car", "Truck", "Van", "Motorbike", "Bicycle", "Bus", "Trailer"]

TEST_FLIGHTS = {"frame_20190905142119_x", "frame_20190906150731_xx"}
VALID_FLIGHTS = {"frame_20190905111947_x", "frame_20190905112522_xx"}
# everything else present in the dataset is TRAIN.

FLIGHT_RE = re.compile(r"^(frame_\d+_x+)_\d+\.jpg$")


def flight_of(image_name: str) -> str:
    m = FLIGHT_RE.match(image_name)
    if not m:
        raise ValueError(f"unrecognised AU-AIR filename shape: {image_name!r}")
    return m.group(1)


def main():
    with open(os.path.join(AU_AIR_ROOT, "annotations", "annotations.json")) as f:
        data = json.load(f)

    by_split = defaultdict(list)
    flight_counts = defaultdict(lambda: defaultdict(int))
    for ann in data["annotations"]:
        flight = flight_of(ann["image_name"])
        if flight in TEST_FLIGHTS:
            split = "test"
        elif flight in VALID_FLIGHTS:
            split = "valid"
        else:
            split = "train"
        by_split[split].append(ann)
        flight_counts[split][flight] += 1

    print("flight -> split assignment:")
    for split in ("train", "valid", "test"):
        for flight, n in sorted(flight_counts[split].items()):
            print(f"  {split:5s}  {flight:28s}  {n} frames")
        print(f"  {split:5s}  TOTAL  {len(by_split[split])} frames")

    os.makedirs(OUT_ROOT, exist_ok=True)
    for split in ("train", "valid", "test"):
        split_dir = os.path.join(OUT_ROOT, split)
        os.makedirs(split_dir, exist_ok=True)

        images, annotations = [], []
        img_id_by_name = {}
        ann_id = 1
        for ann in by_split[split]:
            name = ann["image_name"]
            if name not in img_id_by_name:
                img_id = len(images) + 1
                img_id_by_name[name] = img_id
                images.append({
                    "id": img_id, "file_name": name,
                    "width": int(ann["image_width:"]), "height": int(ann["image_height"]),
                })
                src = os.path.join(AU_AIR_ROOT, "images", name)
                dst = os.path.join(split_dir, name)
                if not os.path.exists(dst):
                    os.symlink(src, dst)
            img_id = img_id_by_name[name]
            for b in ann["bbox"]:
                annotations.append({
                    "id": ann_id, "image_id": img_id, "category_id": int(b["class"]) + 1,
                    "bbox": [float(b["left"]), float(b["top"]), float(b["width"]), float(b["height"])],
                    "area": float(b["width"]) * float(b["height"]), "iscrowd": 0,
                })
                ann_id += 1

        coco = {
            "info": {"description": "AU-AIR (CC-BY), flight-split for brain phase 7 fine-tuning",
                      "licenses_note": "CC BY, per docs/DATA-SOURCES.md"},
            "licenses": [],
            "categories": [{"id": i + 1, "name": c, "supercategory": "none"} for i, c in enumerate(CATEGORIES)],
            "images": images,
            "annotations": annotations,
        }
        with open(os.path.join(split_dir, "_annotations.coco.json"), "w") as f:
            json.dump(coco, f)
        print(f"wrote {split}: {len(images)} images, {len(annotations)} boxes -> {split_dir}")


if __name__ == "__main__":
    main()
