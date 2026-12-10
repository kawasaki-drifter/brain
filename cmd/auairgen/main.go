// auairgen is a one-off data-preparation and measurement tool for the phase-5 brief's Part A:
// it reads the real AU-AIR dataset (CC-BY, Bozcan & Kayacan ICRA 2020 — docs/DATA-SOURCES.md),
// picks the cleanest near-nadir, vehicle-dense stretch, rebuilds it as an H.264 MPEG-TS clip at
// the source frame rate, derives MISB ST 0601 KLV poses from the per-frame GPS/altitude/IMU
// telemetry, and (in -bench mode) runs the real RF-DETR pipeline over it to report precision/
// recall against AU-AIR's own annotations and fps. It is a harness tool, not product code: it
// never runs as part of braind and is excluded from netaudit-scope.sh's product closure the same
// way cmd/videogen/cmd/patrolgen/cmd/voicegen already are.
//
// Everything this tool reads and writes under ~/.brain/datasets/au-air/ stays outside the repo
// (CLAUDE.md rule 5); only this generator's own source code is committed.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"brain/internal/testharness"
	"brain/services/detect"
)

// Chosen window (the judgement call this phase records): session "frame_20190905142119_x",
// frame indices 2556..3056 (497 frames at the source's fixed 5 fps = 99.4s). Selected by scanning
// every AU-AIR recording session for the 60-120s window with the fewest dropped frames (no gap
// over 1s), at least one vehicle-class box on every frame (never an empty stretch), the highest
// mean vehicle count, and the smallest platform roll/pitch excursion (the closest to steady,
// near-level flight this dataset's real sessions actually offer — see BUILD-REPORT.md "AU-AIR
// clip selection" for the full scan and the sessions that were rejected and why).
const (
	chosenSession  = "frame_20190905142119_x"
	chosenIdxStart = 2556
	chosenIdxEnd   = 3056
	sourceFPS      = 5.0
)

// Camera-angle and ground-elevation assumptions (phase-5 brief, Part A item 1: "record the
// camera-angle assumption and its effect on geo-registration error" — see BUILD-REPORT.md for
// the quantified effect). AU-AIR's own JSON carries platform GPS/altitude/attitude (angle_phi =
// roll, angle_theta = pitch, angle_psi = yaw) but NO separate gimbal/camera-mount angle and NO
// field of view — the Parrot Bebop 2 the dataset used has a fixed (non-gimbaled) camera, and the
// published AU-AIR material does not state the digital crop angle/FOV actually used to produce
// these near-nadir frames. Assumed here, explicitly: the camera boresight is mounted nadir
// (straight down, SensorRelElevationDeg=-90) with zero mount offset in azimuth/roll, so ALL
// off-nadir pointing in the projection comes from the platform's OWN measured pitch (added to
// the camera's -90 by internal/door/video.Geocoded, which already composes platform attitude
// with sensor mount angle) — and the field of view is assumed at a commonly published Bebop 2
// undistorted-crop figure, not a value this dataset states.
const (
	assumedHFOVDeg     = 70.0
	assumedVFOVDeg     = 43.0 // matches the 1920x1080 frame aspect ratio
	assumedGroundElevM = 0.0  // AU-AIR's altitude is treated as AGL; no ground elevation is given
)

// auairClasses mirrors annotations.json's categories[] order exactly (index-matched, never
// re-derived): Human, Car, Truck, Van, Motorbike, Bicycle, Bus, Trailer.
var auairClasses = []string{"Human", "Car", "Truck", "Van", "Motorbike", "Bicycle", "Bus", "Trailer"}

// vehicleClassIdx is the phase-5 judgement call on "the vehicle classes" the brief asks P/R to be
// measured over: every motorised AU-AIR category except Human. Bicycle is excluded — a pedal
// cycle is not what RF-DETR's COCO-trained "vehicle" labels (car/truck/bus/motorcycle) target,
// and including it would only inflate the false-negative count on a class this model was never
// going to recognise as a vehicle at all.
var vehicleClassIdx = map[int]bool{1: true, 2: true, 3: true, 4: true, 6: true, 7: true} // Car,Truck,Van,Motorbike,Bus,Trailer

type auairTime struct {
	Year, Month, Day, Hour, Min, Sec int
	Ms                               float64
}
type auairBBox struct {
	Top, Left, Height, Width int
	Class                    int
}
type auairAnn struct {
	ImageName  string      `json:"image_name"`
	Time       auairTime   `json:"time"`
	Longitude  float64     `json:"longtitude"`
	Latitude   float64     `json:"latitude"`
	Altitude   float64     `json:"altitude"`    // millimetres (measured: values like 19921.6 only make sense as mm for a sub-30m survey drone)
	AnglePhi   float64     `json:"angle_phi"`   // radians, roll
	AngleTheta float64     `json:"angle_theta"` // radians, pitch
	AnglePsi   float64     `json:"angle_psi"`   // radians, yaw
	BBox       []auairBBox `json:"bbox"`
}
type auairFile struct {
	Categories  []string   `json:"categories"`
	Annotations []auairAnn `json:"annotations"`
}

var frameNameRE = regexp.MustCompile(`^(frame_\d+_x+)_(\d+)\.jpg$`)

// gtBox is one ground-truth box, pixel space, native frame resolution.
type gtBox struct {
	Class  string `json:"class"`
	Top    int    `json:"top"`
	Left   int    `json:"left"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type frameRecord struct {
	Frame     int                 `json:"frame"`
	PTSMillis int64               `json:"pts_ms"`
	ImageName string              `json:"image_name"`
	ImagePath string              `json:"image_path"`
	Pose      testharness.KLVPose `json:"pose"`
	Boxes     []gtBox             `json:"boxes"`
}

type groundTruth struct {
	StreamID string        `json:"stream_id"`
	FPS      float64       `json:"fps"`
	Width    int           `json:"width"`
	Height   int           `json:"height"`
	Session  string        `json:"source_session"`
	Frames   []frameRecord `json:"frames"`
}

func main() {
	datasetDir := flag.String("dataset-dir", defaultHome("datasets/au-air"), "AU-AIR dataset root (annotations/annotations.json, images/*.jpg)")
	outDir := flag.String("out-dir", defaultHome("datasets/au-air/demo"), "where to write clip.ts, ground_truth.json, poses.json")
	bench := flag.Bool("bench", false, "also run the real RF-DETR pipeline over the selected frames and report P/R + fps")
	rfdetrBin := flag.String("rfdetr-bin", "", "path to a built cmd/rfdetr binary (required with -bench)")
	ortLib := flag.String("ort-lib", defaultHome("models/libonnxruntime.1.29.0.dylib"), "ONNX Runtime library path")
	model := flag.String("model", defaultHome("models/rfdetr-nano.onnx"), "RF-DETR model path")
	flag.Parse()

	af, err := loadAnnotations(filepath.Join(*datasetDir, "annotations", "annotations.json"))
	if err != nil {
		log.Fatalf("auairgen: %v", err)
	}
	window := selectWindow(af)
	log.Printf("auairgen: selected %d frames from %s (idx %d..%d)", len(window), chosenSession, chosenIdxStart, chosenIdxEnd)

	imagesDir := filepath.Join(*datasetDir, "images")
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		log.Fatalf("auairgen: out-dir: %v", err)
	}

	gt := buildGroundTruth(window, imagesDir)
	writeJSON(filepath.Join(*outDir, "ground_truth.json"), gt)
	writePosesJSON(filepath.Join(*outDir, "poses.json"), gt)

	clipPath := filepath.Join(*outDir, "clip.ts")
	if err := buildClip(window, imagesDir, clipPath); err != nil {
		log.Fatalf("auairgen: building clip: %v", err)
	}
	log.Printf("auairgen: wrote %s, %s, %s", clipPath, filepath.Join(*outDir, "ground_truth.json"), filepath.Join(*outDir, "poses.json"))

	if *bench {
		if *rfdetrBin == "" {
			log.Fatalf("auairgen: -bench requires -rfdetr-bin")
		}
		if err := runBench(gt, *rfdetrBin, *ortLib, *model); err != nil {
			log.Fatalf("auairgen: bench: %v", err)
		}
	}
}

func defaultHome(rel string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".brain", rel)
}

func loadAnnotations(path string) (*auairFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	var af auairFile
	if err := json.Unmarshal(raw, &af); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	return &af, nil
}

// selectWindow returns the chosen session's annotations within [chosenIdxStart, chosenIdxEnd],
// sorted by frame index (the real capture order — AU-AIR's own annotations array is NOT in frame
// order).
func selectWindow(af *auairFile) []auairAnn {
	var out []auairAnn
	for _, a := range af.Annotations {
		m := frameNameRE.FindStringSubmatch(a.ImageName)
		if m == nil || m[1] != chosenSession {
			continue
		}
		var idx int
		fmt.Sscanf(m[2], "%d", &idx)
		if idx < chosenIdxStart || idx > chosenIdxEnd {
			continue
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		return frameIdx(out[i].ImageName) < frameIdx(out[j].ImageName)
	})
	return out
}

func frameIdx(name string) int {
	m := frameNameRE.FindStringSubmatch(name)
	var idx int
	fmt.Sscanf(m[2], "%d", &idx)
	return idx
}

// buildGroundTruth derives one KLVPose and the pixel-space vehicle boxes for each selected frame.
// PTSMillis is the OUTPUT sequence position (i*200ms) — not AU-AIR's own capture timestamp — so
// it matches exactly how internal/door/video computes a decoded frame's pts (sequence index /
// configured fps), the same convention testharness.GenerateVideoScenario already uses.
func buildGroundTruth(window []auairAnn, imagesDir string) groundTruth {
	gt := groundTruth{StreamID: "au-air-1", FPS: sourceFPS, Width: 1920, Height: 1080, Session: chosenSession}
	for i, a := range window {
		ptsMs := int64(float64(i) / sourceFPS * 1000)
		heading := math.Mod(a.AnglePsi*180/math.Pi, 360)
		if heading < 0 {
			heading += 360
		}
		pose := testharness.KLVPose{
			PTSMillis:             ptsMs,
			PlatformHeadingDeg:    heading,
			PlatformPitchDeg:      a.AngleTheta * 180 / math.Pi,
			PlatformRollDeg:       a.AnglePhi * 180 / math.Pi,
			SensorLat:             a.Latitude,
			SensorLon:             a.Longitude,
			SensorAltM:            a.Altitude / 1000.0,
			SensorHFOVDeg:         assumedHFOVDeg,
			SensorVFOVDeg:         assumedVFOVDeg,
			SensorRelAzimuthDeg:   0,
			SensorRelElevationDeg: -90, // nadir mount assumption — see the package doc comment
			SensorRelRollDeg:      0,
			FrameCenterLat:        a.Latitude,
			FrameCenterLon:        a.Longitude,
			FrameCenterElevM:      assumedGroundElevM,
		}
		var boxes []gtBox
		for _, b := range a.BBox {
			if !vehicleClassIdx[b.Class] {
				continue
			}
			boxes = append(boxes, gtBox{Class: classNameOf(b.Class), Top: b.Top, Left: b.Left, Width: b.Width, Height: b.Height})
		}
		gt.Frames = append(gt.Frames, frameRecord{
			Frame: i, PTSMillis: ptsMs, ImageName: a.ImageName, ImagePath: filepath.Join(imagesDir, a.ImageName),
			Pose: pose, Boxes: boxes,
		})
	}
	return gt
}

func classNameOf(idx int) string {
	if idx >= 0 && idx < len(auairClasses) {
		return auairClasses[idx]
	}
	return fmt.Sprintf("class_%d", idx)
}

func writeJSON(path string, v any) {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Fatalf("auairgen: marshal %s: %v", path, err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		log.Fatalf("auairgen: write %s: %v", path, err)
	}
}

// posesFile is the shape cmd/videopub's -poses-json flag reads (phase-5 addition): just the
// ordered pose list and the frame rate to pace sends at, independent of ground_truth.json's
// larger shape so the live publisher does not need to parse box annotations at all.
type posesFile struct {
	FPS   float64               `json:"fps"`
	Poses []testharness.KLVPose `json:"poses"`
}

func writePosesJSON(path string, gt groundTruth) {
	pf := posesFile{FPS: gt.FPS}
	for _, f := range gt.Frames {
		pf.Poses = append(pf.Poses, f.Pose)
	}
	writeJSON(path, pf)
}

// buildClip muxes the real AU-AIR JPEGs into one H.264 MPEG-TS clip at a constant sourceFPS,
// using ffmpeg's concat demuxer with an explicit per-frame duration — this is what makes the
// OUTPUT's frame timing uniform (and therefore pts = i*200ms, matching buildGroundTruth's own
// PTSMillis) even though AU-AIR's real capture has a handful of single-frame drops within the
// window (see BUILD-REPORT.md).
func buildClip(window []auairAnn, imagesDir, outPath string) error {
	listPath := outPath + ".concat.txt"
	f, err := os.Create(listPath)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	frameDur := 1.0 / sourceFPS
	for _, a := range window {
		fmt.Fprintf(w, "file '%s'\n", filepath.Join(imagesDir, a.ImageName))
		fmt.Fprintf(w, "duration %.3f\n", frameDur)
	}
	// ffmpeg's concat demuxer ignores the FINAL entry's duration directive, so the last file is
	// repeated once more to give it one too — a documented quirk, not a bug in this list.
	if len(window) > 0 {
		fmt.Fprintf(w, "file '%s'\n", filepath.Join(imagesDir, window[len(window)-1].ImageName))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	f.Close()
	defer os.Remove(listPath)

	cmd := exec.Command("ffmpeg", "-y", "-nostdin", "-loglevel", "warning",
		"-f", "concat", "-safe", "0", "-i", listPath,
		"-vsync", "vfr", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-f", "mpegts", outPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, out)
	}
	return nil
}

// --- bench mode: real RF-DETR over the real frames, P/R at IoU 0.5 for the vehicle classes, fps ---

func runBench(gt groundTruth, rfdetrBin, ortLib, model string) error {
	ortDigest, err := sha256File(ortLib)
	if err != nil {
		return fmt.Errorf("hashing ort lib: %w", err)
	}
	modelDigest, err := sha256File(model)
	if err != nil {
		return fmt.Errorf("hashing model: %w", err)
	}
	client, err := detect.NewClient(rfdetrBin, detect.Pinned{Path: ortLib, SHA256: ortDigest}, detect.Pinned{Path: model, SHA256: modelDigest}, "rfdetr-nano")
	if err != nil {
		return fmt.Errorf("detect.NewClient: %w", err)
	}
	defer client.Close()

	ctx := context.Background()
	var tp, fp, fn int
	start := time.Now()
	framesRun := 0
	for _, fr := range gt.Frames {
		rgb, w, h, err := decodeJPEGToRGB(fr.ImagePath)
		if err != nil {
			log.Printf("auairgen: bench: decode %s: %v", fr.ImagePath, err)
			continue
		}
		dets, err := client.Detect(ctx, fr.Frame, w, h, rgb)
		if err != nil {
			log.Printf("auairgen: bench: detect frame %d: %v", fr.Frame, err)
			continue
		}
		framesRun++

		var vehicleDets []box
		for _, d := range dets {
			if d.Label == "car" || d.Label == "truck" || d.Label == "bus" || d.Label == "motorcycle" {
				vehicleDets = append(vehicleDets, box{d.Box.CX - d.Box.W/2, d.Box.CY - d.Box.H/2, d.Box.W, d.Box.H})
			}
		}
		var gtBoxes []box
		for _, b := range fr.Boxes {
			gtBoxes = append(gtBoxes, box{float64(b.Left), float64(b.Top), float64(b.Width), float64(b.Height)})
		}

		matchedGT := make([]bool, len(gtBoxes))
		for _, pd := range vehicleDets {
			best, bestIoU := -1, 0.0
			for gi, gb := range gtBoxes {
				if matchedGT[gi] {
					continue
				}
				if iou := iouOf(pd, gb); iou > bestIoU {
					bestIoU, best = iou, gi
				}
			}
			if best >= 0 && bestIoU >= 0.5 {
				matchedGT[best] = true
				tp++
			} else {
				fp++
			}
		}
		for _, m := range matchedGT {
			if !m {
				fn++
			}
		}
	}
	elapsed := time.Since(start)

	precision, recall := 0.0, 0.0
	if tp+fp > 0 {
		precision = float64(tp) / float64(tp+fp)
	}
	if tp+fn > 0 {
		recall = float64(tp) / float64(tp+fn)
	}
	fps := 0.0
	if elapsed.Seconds() > 0 {
		fps = float64(framesRun) / elapsed.Seconds()
	}
	fmt.Printf("auairgen bench: frames=%d tp=%d fp=%d fn=%d precision=%.3f recall=%.3f fps=%.2f elapsed=%s\n",
		framesRun, tp, fp, fn, precision, recall, fps, elapsed)
	return nil
}

type box struct{ x, y, w, h float64 }

func iouOf(a, b box) float64 {
	ix1, iy1 := math.Max(a.x, b.x), math.Max(a.y, b.y)
	ix2, iy2 := math.Min(a.x+a.w, b.x+b.w), math.Min(a.y+a.h, b.y+b.h)
	iw, ih := math.Max(0, ix2-ix1), math.Max(0, iy2-iy1)
	inter := iw * ih
	union := a.w*a.h + b.w*b.h - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}

func decodeJPEGToRGB(path string) ([]byte, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0, err
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		return nil, 0, 0, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	rgba := image.NewRGBA(b)
	draw.Draw(rgba, b, img, b.Min, draw.Src)
	out := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := rgba.PixOffset(x+b.Min.X, y+b.Min.Y)
			o := (y*w + x) * 3
			out[o], out[o+1], out[o+2] = rgba.Pix[off], rgba.Pix[off+1], rgba.Pix[off+2]
		}
	}
	return out, w, h, nil
}

func sha256File(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
