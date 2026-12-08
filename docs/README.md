# brain — the documents

Same rules as `superConductor/docs/README.md`: each file owns one thing, none restates another, every change
lands in that file's change log with its date and reason, and nothing outside this directory is a source of
truth.

| | Owns | Read it when |
|---|---|---|
| **`00-PRODUCT.md`** | What brain is, what it is not, who it is for, and the rulings that shaped it. | Always first. |
| **`01-ARCHITECTURE.md`** | The shared core it inherits, and every place it departs from superConductor. | Before designing anything. |
| **`reviews/`** | Dated reviews of third-party material (TAK-ML first). Evidence, not spec. | When a decision cites one. |

Not yet written, in the order they will be needed: `02-DELIVERABLES.md` (after the feasibility spike names the
hardware budget), `03-METHOD.md` (expected to point at superConductor's unchanged), `05-REPO.md` (after the
shared-core module split is decided).
