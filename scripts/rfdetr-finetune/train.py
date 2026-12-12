#!/usr/bin/env python3
"""Phase 7 brief item 4: fine-tune RF-DETR-nano (Apache-2.0) on AU-AIR (CC-BY) only, on
Apple-silicon MPS, in checkpointed chunks — each run of this script trains a bounded number of
additional epochs and exits; the next run resumes from the last checkpoint
(TrainConfig.resume) rather than one long unattended process, so the brief's process rule
("long jobs run in the foreground with an explicit timeout, in chunks, checkpointing to disk")
is a property of how this script is invoked, not something the training stack is trusted to
honor unsupervised.

Usage:
  python train.py <epochs_this_chunk> [resume_checkpoint.pth]
"""
import os
import sys

DATASET_DIR = os.environ.get("RFDETR_DATASET_DIR", os.path.expanduser("~/.brain/datasets/au-air-rfdetr"))
OUTPUT_DIR = os.path.expanduser("~/.brain/datasets/au-air-rfdetr/runs/nano-finetune")


def main():
    epochs = int(sys.argv[1])
    resume = sys.argv[2] if len(sys.argv) > 2 else None

    from rfdetr import RFDETRNano

    model = RFDETRNano()
    kwargs = dict(
        dataset_dir=DATASET_DIR,
        output_dir=OUTPUT_DIR,
        epochs=epochs,
        device="mps",
        batch_size=8,
        grad_accum_steps=2,  # effective batch 16
        checkpoint_interval=1,  # checkpoint every epoch -- this IS the "chunk" boundary
        num_workers=int(os.environ.get("RFDETR_NUM_WORKERS", "4")),
        # multi_scale (PER_BATCH by default) varies the input (H, W) every batch; on MPS, as on
        # XLA/TPU, every distinct shape triggers its own kernel/graph compilation, which turned a
        # single epoch into an open-ended stall on this machine (measured: >20 minutes with no
        # progress on epoch 1/1). Fixed resolution keeps one compiled shape for the whole run.
        multi_scale=False,
        progress_bar=None,
    )
    if resume:
        kwargs["resume"] = resume
    model.train(**kwargs)


if __name__ == "__main__":
    main()
