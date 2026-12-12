#!/bin/sh
# make demo (phase-7 brief item 5): brings up the whole live demo scenario from cold, in the
# foreground, with an explicit end: by the time this script returns, the CoT replay and the
# voice net have both finished playing into the store (video keeps looping — see below), so the
# rehearsed questions in ops/DEMO.md are answerable immediately.
#
# CoT arrives over the mesh SA MULTICAST door, not the TLS streaming client: the streaming
# client is off by default (docs/00-PRODUCT.md §7, 2026-12-10 ruling — "a never-sending client
# [is] cycled every ~60s"; multicast and Kafka are brain's real CoT sources). This also means
# the demo needs no OpenTAKServer container and no TLS client certs at all.
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

BRAIN_BIN="$HOME/.brain/bin"
mkdir -p "$BRAIN_BIN" "$HOME/.brain/store" ops/phase-7/logs

echo "demo-up: preflight — checking fixtures and models are present..."
missing=0
for f in \
	"$HOME/.brain/datasets/au-air/demo/clip.ts" \
	"$HOME/.brain/datasets/au-air/demo/poses.json" \
	"$HOME/.brain/models/ggml-large-v3-turbo.bin" \
	"$HOME/.brain/models/libonnxruntime.1.29.0.dylib" \
	testdata/voice/script.json testdata/voice/roster.json; do
	if [ ! -e "$f" ]; then
		echo "demo-up: MISSING $f" >&2
		missing=1
	fi
done
if [ "$missing" = 1 ]; then
	echo "demo-up: one or more fixtures/models are missing — see ops/DEMO.md 'Preflight'." >&2
	exit 1
fi

echo "demo-up: building binaries..."
go build -o "$BRAIN_BIN/braind" ./cmd/braind
go build -o "$BRAIN_BIN/rfdetr" ./cmd/rfdetr
go build -o "$BRAIN_BIN/replay" ./cmd/replay
go build -o "$BRAIN_BIN/videopub" ./cmd/videopub
go build -o "$BRAIN_BIN/voicepub" ./cmd/voicepub

echo "demo-up: bringing up containers..."
./scripts/video-testbed-up.sh
./scripts/mumble-testbed-up.sh

ASR_SHA256=$(shasum -a 256 "$HOME/.brain/models/ggml-large-v3-turbo.bin" | awk '{print $1}')
ORTLIB_SHA256=$(shasum -a 256 "$HOME/.brain/models/libonnxruntime.1.29.0.dylib" | awk '{print $1}')
DET_SHA256=$(shasum -a 256 "$HOME/.brain/models/rfdetr-nano-auair-finetuned.onnx" | awk '{print $1}')

DEMO_CONFIG="$HOME/.brain/demo-config.json"
cat > "$DEMO_CONFIG" <<EOF
{
  "mission_id": "demo",
  "listen_addr": "127.0.0.1:8765",
  "dev_software_key": true,
  "store_path": "$HOME/.brain/store/demo.sealed",
  "tak": {
    "multicast_group": "239.2.3.1",
    "multicast_port": 6969
  },
  "mumble": {
    "server_addr": "127.0.0.1:64738",
    "insecure_skip_tls_verify": true,
    "username": "brain-listener",
    "channels": ["Root"],
    "net": "demo",
    "roster_path": "$ROOT/testdata/voice/roster.json",
    "asr_model_path": "$HOME/.brain/models/ggml-large-v3-turbo.bin",
    "asr_model_sha256": "$ASR_SHA256"
  },
  "video": {
    "streams": [
      {
        "name": "au-air",
        "rtsp_url": "rtsp://127.0.0.1:8554/au-air",
        "klv_listen_addr": "127.0.0.1:9999",
        "width": 1920,
        "height": 1080,
        "fps": 0.5,
        "detect_rate": 1,
        "ground_elev_m": 0.0
      }
    ],
    "rfdetr_bin_path": "$BRAIN_BIN/rfdetr",
    "detector_model_path": "$HOME/.brain/models/rfdetr-nano-auair-finetuned.onnx",
    "detector_model_sha256": "$DET_SHA256",
    "detector_ort_lib_path": "$HOME/.brain/models/libonnxruntime.1.29.0.dylib",
    "detector_ort_lib_sha256": "$ORTLIB_SHA256",
    "detector_labels_path": "$HOME/.brain/models/rfdetr-nano-auair-finetuned-labels.json"
  },
  "fuse": {
    "scan_interval_seconds": 5.0,
    "max_join_distance_m": 150,
    "max_join_time_gap_s": 120,
    "net_silent_minutes": 10,
    "feed_stale_seconds": 30,
    "vlm_model": "qwen2.5vl:7b",
    "areas": [{"name": "bridge", "center_lat": 51.0, "center_lon": -1.80, "radius_m": 100}]
  },
  "analyst": {
    "model": "qwen3:30b-a3b-instruct-2507-q4_K_M",
    "mission_id": "demo"
  }
}
EOF
echo "demo-up: wrote $DEMO_CONFIG"

rm -f "$HOME/.brain/store/demo.sealed"

echo "demo-up: starting the AU-AIR video loop (publishes until torn down)..."
# -klv-rate 1: the clip loops forever, and its native ~5 pkt/s KLV telemetry would, within a
# couple of minutes, outnumber and age the bridge scenario's few dozen CoT/voice observations
# out of internal/analyst/retrieve.go's most-recent-N retrieval window (DefaultRetrievalBound,
# 300) — a real interaction, recorded in ops/phase-7/BUILD-REPORT.md "Step 6", not something a
# code change to the analyst's retrieval policy should absorb this phase. Capping the demo's own
# telemetry rate buys the honest answer window ops/DEMO.md tells the operator to use.
"$BRAIN_BIN/videopub" -clip "$HOME/.brain/datasets/au-air/demo/clip.ts" \
	-poses-json "$HOME/.brain/datasets/au-air/demo/poses.json" \
	-rtsp-url rtsp://127.0.0.1:8554/au-air -klv-addr 127.0.0.1:9999 -klv-rate 1 \
	> ops/phase-7/logs/demo-videopub.log 2>&1 &
echo $! > "$HOME/.brain/demo-videopub.pid"

# braind's video door pulls the RTSP stream exactly ONCE at boot and does not retry
# (internal/door/video.Door.runFFmpeg has no reconnect loop) — so the publisher must already be
# live before braind starts, or the demo's video lane never connects. Measured: mediamtx reports
# the path "online" ~1s after videopub starts; this sleep gives real headroom above that.
sleep 4

echo "demo-up: starting braind..."
BRAIN_CONFIG="$DEMO_CONFIG" "$BRAIN_BIN/braind" > ops/phase-7/logs/demo-braind.log 2>&1 &
echo $! > "$HOME/.brain/demo-braind.pid"

echo "demo-up: waiting for braind to answer..."
for i in $(seq 1 30); do
	if curl -s -o /dev/null http://127.0.0.1:8765/v1/status; then
		break
	fi
	sleep 1
done
if ! curl -s -o /dev/null http://127.0.0.1:8765/v1/status; then
	echo "demo-up: braind did not come up — see ops/phase-7/logs/demo-braind.log" >&2
	exit 1
fi
echo "demo-up: braind is up at http://127.0.0.1:8765"

echo "demo-up: playing the CoT patrol over multicast (fast — the scenario's own 15 real minutes)..."
"$BRAIN_BIN/replay" -multicast-group 239.2.3.1 -multicast-port 6969 -speed 30

echo "demo-up: playing the voice net into brain-murmur..."
"$BRAIN_BIN/voicepub" -addr 127.0.0.1:64738 -speed 20

echo "demo-up: letting the fusion engine catch up..."
sleep 8

cat <<'EOF'

demo-up: ready.

  Open http://127.0.0.1:8765 in a browser.
  Walk ops/DEMO.md for the scripted 15-minute demo (rehearsed questions, SITREP, replay, PDF
  export, the "do not ask" list).

  Video keeps looping in the background; braind keeps running. Tear down with `make demo-down`.
EOF
