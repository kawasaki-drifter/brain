# TAK-ML review — what it is, what it lacks, and how takBrain uses it

*2026-10-12/14. Read at `raytheonbbn/tak-ml` head `e950cb3` (9 Jan 2026), GPL-3.0. Evidence for `00` §5 and
`01` §5. Paths below are in that repository.*

## What it is

TAK-ML packages narrow ML models for ATAK and for an optional server, and manages them.

- **Model wrapper**: a zip of `takml_config.yaml` (`friendlyName`, `modelType`, `version`, `modelName`,
  `labelsName`, `processingConfig`, and for remote models `url`, `api`, `apiKey`) plus the model file, labels
  and processing config. Schema: `takml-server/takml_config_schema.yaml`. Example:
  `example-tak-ml-models/visdrone-object-detection/`.
- **Model types** (`ModelTypeConstants.java`): `OBJECT_DETECTION`, `IMAGE_CLASSIFICATION`,
  `GENERIC_RECOGNITION`, `LINEAR_REGRESSION`, `SEGMENTATION`. No text or language type.
- **Execution** (`takml-atak/takml-android`, 6.3k lines Java): `Takml` → `TakmlExecutor` → an `MXPlugin`
  (`instantiate`, `execute(byte[])`, `execute(List<InferInput>)`), run in-process or as an Android service.
  Mx plugins on device: ExecuTorch, ONNX, PyTorch (TorchScript), TFLite, Weka. Remote models go to a KServe
  v2 endpoint with `api: kserve | kserve_takml_server`.
- **Results**: `Recognition` (label, confidence, box), `Regression`, `Segmentation`, `RawTensorOutput`.
- **Server** (`takml-server`, Spring Boot, JDK 21, Postgres; tested on Linux and macOS): a KServe v2
  inference API (`POST /v2/models/{m}/versions/{v}/infer`, readiness/liveness, metadata), model management
  on TAK Server Enterprise Sync (`/model_management/*`: add, edit, search, download by hash, remove), model
  **feedback** (`/model_feedback/*`: callsign, input, output, `isCorrect`, error type
  `FALSE_POSITIVE|FALSE_NEGATIVE|INCORRECT_LABEL|MISSING_LABEL|OTHER`, confidence and rating 1–n, comment),
  and **metrics** (`/metrics/*`: per-inference start, duration, confidence, device metadata incl. GPU). Auth:
  mutual TLS with TAK certs or an API key header. Server-side Mx plugins: ONNX and PyTorch only.
- **Web UI** (React): models table, usage-by-hour and performance-by-device charts, feedback accuracy and
  top reporters.
- **Sensor framework**: "public release coming soon"; only the legacy 1.0 tree has a sensor server.
- **Hooks**: an optional Watchtower MDM policy check before inference (`hooks/MobileManagementManager`).

## What it lacks (the gaps takBrain fills)

1. **Provenance.** No origin, licence, lineage, signature, training-data or eval field anywhere in the
   wrapper or the server index; identity is a content hash plus the uploader's callsign.
2. **Reasoning over its own evidence.** Feedback and metrics are stored and charted, never analysed.
3. **A language path.** No text model type; no way to ask a question of a detection.
4. **Interpretation.** A `Recognition` is a label and a number; nothing relates it to orders, previous
   contacts or the net.

## Two things worth knowing before integrating

- `AuthenticationFilter.java` logs the configured API key at ERROR level on startup and each presented key
  at INFO (`init()` and the API-key branch). A unit running TAK-ML Server with API keys should know its logs
  carry them.
- The server's model repository is TAK Server Enterprise Sync under a configured mission name
  (`takfs.mission_name`); it is not standalone. A TAK-ML Server needs a TAK Server.

## How takBrain uses it (decisions proposed in `01` §5)

| Use | Mechanism | Licence position |
|---|---|---|
| Run operators' detection models at the rear | Read the wrapper format; run the model under takBrain's own `detect` capability (ONNX Runtime / CoreML). | Format compatibility only; no TAK-ML code in takBrain. |
| Pull wrappers from a unit's TAK-ML Server; call its KServe API on loopback | Separate process, HTTP boundary. | GPL-3.0 stays with TAK-ML's process. |
| Report on model performance | Read feedback/metrics exports as documents; COMPUTE over them. | Read-only. |
| Give every wrapper provenance | MBOM row at import with origin/licence/eval as recorded or empty. | takBrain's own data. |

Not adopted: running takBrain *as* a TAK-ML remote model (a KServe server answering ATAK). That reverses
receive-only (`00` §3) and the ATAK result types have no field for a grounding class or a citation.

*I am not a lawyer; the licence positions above are the cautious reading, not advice.*
