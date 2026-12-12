#!/usr/bin/env python3
"""Phase 7 brief item 4: precision/recall per class on the held-out (test-split) flights,
before and after fine-tuning, plus fps. ONE script computes both so the methodology (IoU
threshold, matching algorithm, image set) cannot silently drift between the two numbers.

"Before": the stock COCO-pretrained RFDETRNano (what cmd/rfdetr runs against AU-AIR today,
measured in the phase-7 brief as precision 0.33 / recall 0.28 — that figure was taken over the
phase-5 demo clip's 497 frames only; this script re-measures it over the FULL held-out test
split, several thousand frames across two whole flights, for a like-for-like comparison against
the fine-tuned model's own held-out numbers). COCO has no category for 2 of AU-AIR's 8 classes
(Van, Trailer) at all, so the "before" row for those two classes is mechanically 0/0 recall, not
a measurement artefact — documented, not hidden.

"After": the fine-tuned checkpoint, loaded from its native AU-AIR-class head (8 classes, no
COCO mapping needed).

Usage:
  python evaluate.py before   # stock pretrained weights
  python evaluate.py after <checkpoint.pth>
"""
import json
import os
import sys
import time
from collections import defaultdict

from PIL import Image

TEST_DIR = os.path.expanduser("~/.brain/datasets/au-air-rfdetr/test")
CATEGORIES = ["Human", "Car", "Truck", "Van", "Motorbike", "Bicycle", "Bus", "Trailer"]

# COCO class_id (0-indexed, rfdetr.assets.coco_classes.COCO_CLASS_NAMES) -> AU-AIR category
# name, for the "before" (stock, COCO-pretrained) row only.
COCO_TO_AUAIR = {0: "Human", 1: "Bicycle", 2: "Car", 3: "Motorbike", 5: "Bus", 7: "Truck"}

IOU_THRESHOLD = 0.5


def iou(a, b):
    ax1, ay1, ax2, ay2 = a
    bx1, by1, bx2, by2 = b
    ix1, iy1 = max(ax1, bx1), max(ay1, by1)
    ix2, iy2 = min(ax2, bx2), min(ay2, by2)
    iw, ih = max(0.0, ix2 - ix1), max(0.0, iy2 - iy1)
    inter = iw * ih
    if inter <= 0:
        return 0.0
    area_a = max(0.0, ax2 - ax1) * max(0.0, ay2 - ay1)
    area_b = max(0.0, bx2 - bx1) * max(0.0, by2 - by1)
    union = area_a + area_b - inter
    return inter / union if union > 0 else 0.0


def load_ground_truth():
    with open(os.path.join(TEST_DIR, "_annotations.coco.json")) as f:
        coco = json.load(f)
    images = {im["id"]: im for im in coco["images"]}
    by_image = defaultdict(list)
    for ann in coco["annotations"]:
        cat_name = CATEGORIES[ann["category_id"] - 1]
        x, y, w, h = ann["bbox"]
        by_image[ann["image_id"]].append((cat_name, (x, y, x + w, y + h)))
    return images, by_image


def run(mode, checkpoint=None):
    images, gt_by_image = load_ground_truth()

    if mode == "before":
        from rfdetr import RFDETRNano
        model = RFDETRNano()
        def predict(img):
            det = model.predict(img, threshold=0.5)
            out = []
            for box, cls, conf in zip(det.xyxy, det.class_id, det.confidence):
                name = COCO_TO_AUAIR.get(int(cls))
                if name is not None:
                    out.append((name, tuple(box)))
            return out
    elif mode == "after":
        from rfdetr import RFDETRNano
        model = RFDETRNano(pretrain_weights=checkpoint)
        def predict(img):
            det = model.predict(img, threshold=0.5)
            out = []
            for box, cls, conf in zip(det.xyxy, det.class_id, det.confidence):
                idx = int(cls)
                if 0 <= idx < len(CATEGORIES):
                    out.append((CATEGORIES[idx], tuple(box)))
            return out
    else:
        raise SystemExit(f"unknown mode {mode!r}")

    tp = defaultdict(int)
    fp = defaultdict(int)
    fn = defaultdict(int)

    n = 0
    t_start = time.time()
    for img_id, im in images.items():
        path = os.path.join(TEST_DIR, im["file_name"])
        img = Image.open(path)
        preds = predict(img)
        gts = gt_by_image.get(img_id, [])

        matched = [False] * len(gts)
        # Greedy highest-confidence-first matching per class (preds already carry no score here;
        # iterate in prediction order, which supervision.Detections returns sorted by confidence
        # descending — the same assumption cmd/auairgen's own bench loop makes).
        for cls, box in preds:
            best, best_iou = -1, 0.0
            for gi, (gcls, gbox) in enumerate(gts):
                if matched[gi] or gcls != cls:
                    continue
                v = iou(box, gbox)
                if v > best_iou:
                    best_iou, best = v, gi
            if best >= 0 and best_iou >= IOU_THRESHOLD:
                matched[best] = True
                tp[cls] += 1
            else:
                fp[cls] += 1
        for gi, (gcls, _) in enumerate(gts):
            if not matched[gi]:
                fn[gcls] += 1

        n += 1
        if n % 500 == 0:
            print(f"  ...{n}/{len(images)} frames", file=sys.stderr)

    elapsed = time.time() - t_start
    fps = n / elapsed if elapsed > 0 else 0.0

    print(f"\n=== {mode} ({checkpoint or 'stock pretrained'}) — {n} frames, {elapsed:.1f}s, {fps:.2f} fps ===")
    print(f"{'class':10s} {'tp':>6s} {'fp':>6s} {'fn':>6s} {'precision':>10s} {'recall':>8s}")
    overall_tp = overall_fp = overall_fn = 0
    for c in CATEGORIES:
        c_tp, c_fp, c_fn = tp[c], fp[c], fn[c]
        overall_tp += c_tp; overall_fp += c_fp; overall_fn += c_fn
        p = c_tp / (c_tp + c_fp) if (c_tp + c_fp) > 0 else 0.0
        r = c_tp / (c_tp + c_fn) if (c_tp + c_fn) > 0 else 0.0
        print(f"{c:10s} {c_tp:6d} {c_fp:6d} {c_fn:6d} {p:10.3f} {r:8.3f}")
    p = overall_tp / (overall_tp + overall_fp) if (overall_tp + overall_fp) > 0 else 0.0
    r = overall_tp / (overall_tp + overall_fn) if (overall_tp + overall_fn) > 0 else 0.0
    print(f"{'OVERALL':10s} {overall_tp:6d} {overall_fp:6d} {overall_fn:6d} {p:10.3f} {r:8.3f}")
    print(f"fps: {fps:.2f}")

    return {"mode": mode, "frames": n, "elapsed_s": elapsed, "fps": fps,
            "per_class": {c: {"tp": tp[c], "fp": fp[c], "fn": fn[c]} for c in CATEGORIES},
            "overall": {"tp": overall_tp, "fp": overall_fp, "fn": overall_fn, "precision": p, "recall": r}}


if __name__ == "__main__":
    mode = sys.argv[1]
    ckpt = sys.argv[2] if len(sys.argv) > 2 else None
    result = run(mode, ckpt)
    out_path = os.path.expanduser(f"~/.brain/datasets/au-air-rfdetr/eval-{mode}.json")
    with open(out_path, "w") as f:
        json.dump(result, f, indent=2)
    print(f"\nwrote {out_path}")
