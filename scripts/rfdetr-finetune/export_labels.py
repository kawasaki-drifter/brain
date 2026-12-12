#!/usr/bin/env python3
"""Writes the JSON class-index-to-name sidecar cmd/rfdetr's --labels flag reads, for the
fine-tuned AU-AIR model (phase-7 brief item 4). Index 1..8 matches the ONNX "labels" output's
own convention (index 0 is the unused/background slot every RT-DETR-family export reserves,
exactly as the baseline COCO model's cocoLabels map already skips it) -- the SAME category_id
= AU-AIR class index + 1 mapping prepare_dataset.py used to build the COCO annotations the model
was trained against, so this file is this script's one assertion away from the dataset
annotations it is a mirror of, not independently re-derived.
"""
import json
import sys

CATEGORIES = ["Human", "Car", "Truck", "Van", "Motorbike", "Bicycle", "Bus", "Trailer"]

if __name__ == "__main__":
    out_path = sys.argv[1] if len(sys.argv) > 1 else "labels.json"
    labels = {str(i + 1): name for i, name in enumerate(CATEGORIES)}
    with open(out_path, "w") as f:
        json.dump(labels, f, indent=2)
    print(f"wrote {out_path}: {labels}")
