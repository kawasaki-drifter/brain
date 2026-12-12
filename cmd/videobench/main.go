// videobench runs internal/door/video.Door's REAL pull (ffmpeg RTSP subprocess) and the REAL
// services/detect.Client (RF-DETR via ONNX Runtime) against a live stream for a fixed duration,
// and reports sustained decode/detect fps — the non-hermetic half of G-VID-6 (ops/phase-4/
// BUILD-REPORT.md "gate scope": the hermetic gate tests use the detector double; this is the one
// measurement that needs the real model on a real running stream).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"brain/internal/door/video"
	"brain/services/detect"
)

type discardBlobStore struct{}

func (discardBlobStore) PutBlob(context.Context, string, string, []byte) error { return nil }

func main() {
	rtspURL := flag.String("rtsp-url", "rtsp://127.0.0.1:8554/patrol-1", "RTSP stream to pull (subscribe only)")
	width := flag.Int("width", 1920, "stream width")
	height := flag.Int("height", 1080, "stream height")
	fps := flag.Float64("fps", 5, "stream's own frame rate")
	detectRate := flag.Float64("detect-rate", 5, "detection rate, frames/sec")
	duration := flag.Duration("duration", 15*time.Second, "how long to run")
	rfdetrBin := flag.String("rfdetr-bin", "", "path to a built cmd/rfdetr binary (built with `go build -o <path> ./cmd/rfdetr` if empty, in a temp dir)")
	ortLib := flag.String("ort-lib", os.Getenv("HOME")+"/.brain/models/libonnxruntime.1.29.0.dylib", "pinned ONNX Runtime library")
	model := flag.String("model", os.Getenv("HOME")+"/.brain/models/rfdetr-nano.onnx", "pinned RF-DETR model")
	flag.Parse()

	bin := *rfdetrBin
	if bin == "" {
		var err error
		bin, err = buildRFDETR()
		if err != nil {
			fmt.Fprintln(os.Stderr, "videobench: build cmd/rfdetr:", err)
			os.Exit(1)
		}
	}

	ortDigest, err := sha256File(*ortLib)
	if err != nil {
		fmt.Fprintln(os.Stderr, "videobench: ort-lib:", err)
		os.Exit(1)
	}
	modelDigest, err := sha256File(*model)
	if err != nil {
		fmt.Fprintln(os.Stderr, "videobench: model:", err)
		os.Exit(1)
	}
	client, err := detect.NewClient(bin, detect.Pinned{Path: *ortLib, SHA256: ortDigest}, detect.Pinned{Path: *model, SHA256: modelDigest}, "rfdetr-nano", "")
	if err != nil {
		fmt.Fprintln(os.Stderr, "videobench: detect.NewClient:", err)
		os.Exit(1)
	}
	defer client.Close()

	d := video.New(video.Config{
		StreamID: "patrol-1", RTSPURL: *rtspURL, Width: *width, Height: *height, FPS: *fps, DetectRate: *detectRate,
		MaxTrackAgeFrames: 15, IoUThreshold: 0.2, MaxCentroidDist: 40,
		Detector: client, ModelName: client.ModelName(), WeightsDigest: client.WeightsDigest(), GroundElevM: 90,
	})

	ctx, cancel := context.WithTimeout(context.Background(), *duration)
	defer cancel()
	go func() {
		for range d.Items {
		}
	}()

	start := time.Now()
	d.Run(ctx, discardBlobStore{})
	elapsed := time.Since(start)

	decoded := d.Stats.FramesDecoded.Load()
	detected := d.Stats.FramesDetected.Load()
	fmt.Printf("videobench: ran %s — frames decoded=%d (%.2f fps), detected=%d (%.2f fps)\n",
		elapsed, decoded, float64(decoded)/elapsed.Seconds(), detected, float64(detected)/elapsed.Seconds())
}
