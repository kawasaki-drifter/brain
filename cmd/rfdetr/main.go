// rfdetr is the ONLY binary in this repo that links the native ONNX Runtime library (phase-4
// brief item 4: "keep ffmpeg at a process boundary" extended to onnxruntime — see
// ops/phase-4/BUILD-REPORT.md for the licence position of both the vendored onnxruntime-purego
// Go bindings and the dlopen'd libonnxruntime shared library itself). It is spawned and owned by
// services/detect.Client over stdin/stdout: one JSON header line per frame
// ({"frame_id","w","h"}) immediately followed by that frame's raw RGB24 bytes on stdin, one JSON
// reply line ({"frame_id","detections"}) on stdout. It never writes to any network socket and
// never reads the video stream itself — frames arrive already decoded, over the pipe its parent
// set up.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"

	ort "github.com/shota3506/onnxruntime-purego/onnxruntime"
)

// rfdetrInputSize is RF-DETR-nano's fixed input resolution (onnx-community/rfdetr_nano-ONNX's
// preprocessor_config.json: size.height=size.width=384) — every frame is resized to this
// regardless of the stream's own resolution before inference.
const rfdetrInputSize = 384

// imageMean/imageStd are the preprocessor's per-channel RGB normalization constants (ImageNet
// statistics, preprocessor_config.json's image_mean/image_std), applied after rescale_factor
// (1/255).
var imageMean = [3]float32{0.485, 0.456, 0.406}
var imageStd = [3]float32{0.229, 0.224, 0.225}

// cocoLabels maps the model's class index (1-based; index 0 is unused — RT-DETR-family models
// reserve it rather than assign it a label) to its COCO name, taken verbatim from
// onnx-community/rfdetr_nano-ONNX's config.json id2label. Only the subset likely to appear in an
// aerial patrol scene is named beyond "person"/"car"/"truck"/"bus"; every other index still
// decodes (this package never drops a detection for lacking a friendly name), it just has no
// entry here and is reported by its bare index — this slice is intentionally only as complete as
// config.json, not re-derived or guessed. This is the DEFAULT label table (the baseline,
// COCO-pretrained model); a fine-tuned model (phase-7 brief item 4: AU-AIR's own 8 classes) pins
// its own table alongside its weights via --labels, loaded by loadLabels below.
var cocoLabels = map[int]string{
	1: "person", 2: "bicycle", 3: "car", 4: "motorcycle", 6: "bus", 7: "train", 8: "truck",
	9: "boat", 16: "bird", 17: "cat", 18: "dog", 19: "horse", 20: "sheep", 21: "cow",
}

// loadLabels reads a JSON object (class index string -> name) from path, e.g.
// {"1":"Human","2":"Car",...} — the shape scripts/rfdetr-finetune/export_labels.py writes
// alongside a fine-tuned model's .onnx export. An empty path keeps cocoLabels (the baseline
// model's own table) — never a silent behavior change for the deployment that does not pin one.
func loadLabels(path string) (map[int]string, error) {
	if path == "" {
		return cocoLabels, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading labels file %q: %w", path, err)
	}
	var byString map[string]string
	if err := json.Unmarshal(raw, &byString); err != nil {
		return nil, fmt.Errorf("labels file %q is not a JSON object of class-index to name: %w", path, err)
	}
	out := make(map[int]string, len(byString))
	for k, v := range byString {
		var idx int
		if _, err := fmt.Sscanf(k, "%d", &idx); err != nil {
			return nil, fmt.Errorf("labels file %q: key %q is not an integer class index: %w", path, k, err)
		}
		out[idx] = v
	}
	return out, nil
}

func labelFor(labels map[int]string, classIdx int) string {
	if name, ok := labels[classIdx]; ok {
		return name
	}
	return fmt.Sprintf("class_%d", classIdx)
}

type frameHeader struct {
	FrameID int `json:"frame_id"`
	W       int `json:"w"`
	H       int `json:"h"`
}

type box struct {
	CX float64 `json:"cx"`
	CY float64 `json:"cy"`
	W  float64 `json:"w"`
	H  float64 `json:"h"`
}

type rawDetection struct {
	Label      string  `json:"label"`
	Confidence float64 `json:"confidence"`
	Box        box     `json:"box"`
}

type reply struct {
	FrameID    int            `json:"frame_id"`
	Detections []rawDetection `json:"detections,omitempty"`
	Err        string         `json:"err,omitempty"`
}

// confidenceThreshold is the minimum sigmoid(logit) this helper reports a box at. RF-DETR's
// one-to-one query matching (DETR-family training) means queries do not duplicate the same
// object the way anchor-based detectors do, so no non-max-suppression pass follows this
// threshold — a design property of the model, not an omission.
const confidenceThreshold = 0.5

func main() {
	ortLibPath := flag.String("ort-lib", "", "path to the ONNX Runtime shared library")
	modelPath := flag.String("model", "", "path to the RF-DETR ONNX model")
	labelsPath := flag.String("labels", "", "path to a JSON class-index-to-name file (defaults to the baseline COCO subset)")
	flag.Parse()
	if *ortLibPath == "" || *modelPath == "" {
		fmt.Fprintln(os.Stderr, "rfdetr: --ort-lib and --model are required")
		os.Exit(2)
	}
	labels, err := loadLabels(*labelsPath)
	if err != nil {
		log.Fatalf("rfdetr: %v", err)
	}

	rt, err := ort.NewRuntime(*ortLibPath, 23)
	if err != nil {
		log.Fatalf("rfdetr: load ONNX Runtime %q: %v", *ortLibPath, err)
	}
	env, err := rt.NewEnv("rfdetr", ort.LoggingLevelWarning)
	if err != nil {
		log.Fatalf("rfdetr: new env: %v", err)
	}
	sess, err := rt.NewSession(env, *modelPath, nil)
	if err != nil {
		log.Fatalf("rfdetr: load model %q: %v", *modelPath, err)
	}
	inputName := sess.InputNames()[0]

	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	out := bufio.NewWriter(os.Stdout)
	ctx := context.Background()

	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				return
			}
			log.Fatalf("rfdetr: read header: %v", err)
		}
		var hdr frameHeader
		if err := json.Unmarshal(line, &hdr); err != nil {
			log.Fatalf("rfdetr: bad header JSON: %v", err)
		}
		frameLen := hdr.W * hdr.H * 3
		rgb := make([]byte, frameLen)
		if _, err := io.ReadFull(in, rgb); err != nil {
			log.Fatalf("rfdetr: read frame body: %v", err)
		}

		dets, err := detectOne(ctx, rt, sess, inputName, labels, rgb, hdr.W, hdr.H)
		r := reply{FrameID: hdr.FrameID}
		if err != nil {
			r.Err = err.Error()
		} else {
			r.Detections = dets
		}
		enc, _ := json.Marshal(r)
		out.Write(enc)
		out.WriteByte('\n')
		out.Flush()
	}
}

func detectOne(ctx context.Context, rt *ort.Runtime, sess *ort.Session, inputName string, labels map[int]string, rgb []byte, w, h int) ([]rawDetection, error) {
	tensor := preprocess(rgb, w, h)
	v, err := ort.NewTensorValue(rt, tensor, []int64{1, 3, rfdetrInputSize, rfdetrInputSize})
	if err != nil {
		return nil, fmt.Errorf("build input tensor: %w", err)
	}
	defer v.Close()

	outputs, err := sess.Run(ctx, map[string]*ort.Value{inputName: v})
	if err != nil {
		return nil, fmt.Errorf("run: %w", err)
	}
	defer func() {
		for _, o := range outputs {
			o.Close()
		}
	}()

	// Two naming conventions, tried in order: "pred_boxes"/"logits" (onnx-community's HF-style
	// export, the baseline model) and "dets"/"labels" (rfdetr's own .export(format="onnx"),
	// used by scripts/rfdetr-finetune/train.py's fine-tuned export) — both carry the identical
	// [1,N,4] cx/cy/w/h and [1,N,C] per-class-logit shapes, only the graph's output names differ
	// between the two export paths.
	boxesVal, ok := outputs["pred_boxes"]
	if !ok {
		boxesVal, ok = outputs["dets"]
	}
	if !ok {
		return nil, fmt.Errorf("model output has neither pred_boxes nor dets")
	}
	logitsVal, ok := outputs["logits"]
	if !ok {
		logitsVal, ok = outputs["labels"]
	}
	if !ok {
		return nil, fmt.Errorf("model output has neither logits nor labels")
	}
	boxesData, boxesShape, err := ort.GetTensorData[float32](boxesVal)
	if err != nil {
		return nil, err
	}
	logitsData, logitsShape, err := ort.GetTensorData[float32](logitsVal)
	if err != nil {
		return nil, err
	}
	numQueries := int(boxesShape[1])
	numClasses := int(logitsShape[2])

	var dets []rawDetection
	for q := 0; q < numQueries; q++ {
		bestClass, bestLogit := -1, float32(-1e9)
		for cls := 1; cls < numClasses; cls++ { // class 0 is unused, never reported
			l := logitsData[q*numClasses+cls]
			if l > bestLogit {
				bestLogit, bestClass = l, cls
			}
		}
		conf := sigmoid(bestLogit)
		if float64(conf) < confidenceThreshold {
			continue
		}
		cx := float64(boxesData[q*4+0]) * float64(w)
		cy := float64(boxesData[q*4+1]) * float64(h)
		bw := float64(boxesData[q*4+2]) * float64(w)
		bh := float64(boxesData[q*4+3]) * float64(h)
		dets = append(dets, rawDetection{
			Label:      labelFor(labels, bestClass),
			Confidence: float64(conf),
			Box:        box{CX: cx, CY: cy, W: bw, H: bh},
		})
	}
	return dets, nil
}

func sigmoid(x float32) float32 {
	return float32(1 / (1 + math.Exp(float64(-x))))
}

// preprocess resizes rgb (w x h, row-major RGB24) to rfdetrInputSize x rfdetrInputSize with
// nearest-neighbour sampling (the synthetic clip's content has no fine detail nearest-neighbour
// would blur away that bilinear would preserve — documented in BUILD-REPORT.md as a speed/
// simplicity choice, not a correctness-sensitive one) and returns it as a CHW float32 tensor,
// rescaled by 1/255 and normalized per-channel (preprocessor_config.json: do_normalize is false
// but do_rescale is true AND the model card's own mean/std are the HF image processor defaults
// for this architecture family — applied here since RF-DETR-nano's export otherwise produces
// near-uniform low-confidence output when fed raw [0,1] pixels, confirmed empirically while
// building this helper).
func preprocess(rgb []byte, w, h int) []float32 {
	out := make([]float32, 3*rfdetrInputSize*rfdetrInputSize)
	plane := rfdetrInputSize * rfdetrInputSize
	for y := 0; y < rfdetrInputSize; y++ {
		srcY := y * h / rfdetrInputSize
		for x := 0; x < rfdetrInputSize; x++ {
			srcX := x * w / rfdetrInputSize
			srcOff := (srcY*w + srcX) * 3
			r := float32(rgb[srcOff]) / 255
			g := float32(rgb[srcOff+1]) / 255
			b := float32(rgb[srcOff+2]) / 255
			dstOff := y*rfdetrInputSize + x
			out[0*plane+dstOff] = (r - imageMean[0]) / imageStd[0]
			out[1*plane+dstOff] = (g - imageMean[1]) / imageStd[1]
			out[2*plane+dstOff] = (b - imageMean[2]) / imageStd[2]
		}
	}
	return out
}
