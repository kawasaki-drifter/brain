// videogen renders internal/testharness.GenerateVideoScenario into testdata/video/clip.ts (H.264
// MPEG-TS, via an ffmpeg subprocess — this is the test harness's OWN publish-side tooling, never
// part of cmd/braind's dependency closure, see phase-4 brief item 1) and testdata/video/
// ground_truth.json (the same scenario, dumped for human inspection and for the live-demo KLV
// publisher to replay from) — checked-in fixtures, mirroring cmd/patrolgen/cmd/voicegen's own
// "one source of truth file, not regenerated per run" convention.
//
// Frames are rendered with the standard library's image/draw only (no PIL, no numpy): a plain
// gradient ground texture with per-frame grain, a fixed "bridge deck" bar standing in for the
// brief's occluding object, and a small rectangle per visible, non-occluded vehicle at its
// ground-truth pixel box. This is a correctness fixture, not a renderer under test — nothing in
// the phase-4 gates depends on the clip's pixels looking like anything in particular; the
// detector double reads ground_truth.json directly, and the real RF-DETR model is run against
// this clip separately to measure speed and report, honestly, what it sees (ops/phase-4/BUILD-
// REPORT.md).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math/rand"
	"os"
	"os/exec"

	"brain/internal/testharness"
)

// groundTexture is generated once (fixed seed) and reused every frame — a cheap stand-in for
// "top-down textured terrain" that does not require a true perspective-correct ground-plane
// render (judgement call, recorded in BUILD-REPORT.md: nothing phase-4 gates on pixel content).
func groundTexture(seed int64, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewSource(seed))
	base := color.RGBA{R: 70, G: 90, B: 55, A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := uint8(r.Intn(24))
			img.Set(x, y, color.RGBA{R: base.R + n, G: base.G + n, B: base.B + n/2, A: 255})
		}
	}
	return img
}

// bridgeBarRect is a fixed on-screen rectangle standing in for the occluding object a vehicle
// passes under — cosmetic; the ground_truth.json's own Occluded flag is what the pipeline
// actually gates on, not pixel overlap with this rectangle.
func bridgeBarRect(w, h int) image.Rectangle {
	return image.Rect(w/2-260, h/2-40, w/2+260, h/2+40)
}

func drawVehicle(img *image.RGBA, cx, cy, boxW, boxH float64, col color.RGBA) {
	x0, y0 := int(cx-boxW/2), int(cy-boxH/2)
	x1, y1 := int(cx+boxW/2), int(cy+boxH/2)
	draw.Draw(img, image.Rect(x0, y0, x1, y1), &image.Uniform{C: col}, image.Point{}, draw.Src)
}

var vehicleColors = []color.RGBA{
	{R: 40, G: 40, B: 45, A: 255},  // v1
	{R: 120, G: 30, B: 30, A: 255}, // v2
}

func main() {
	outDir := flag.String("out", "testdata/video", "output directory")
	flag.Parse()

	sc := testharness.GenerateVideoScenario()
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "videogen:", err)
		os.Exit(1)
	}

	gtFile := *outDir + "/ground_truth.json"
	gtBytes, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "videogen:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(gtFile, gtBytes, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "videogen:", err)
		os.Exit(1)
	}

	clipFile := *outDir + "/clip.ts"
	if err := renderAndEncode(sc, clipFile); err != nil {
		fmt.Fprintln(os.Stderr, "videogen:", err)
		os.Exit(1)
	}

	fmt.Printf("videogen: wrote %d frames to %s and ground truth to %s\n", len(sc.Frames), clipFile, gtFile)
}

func renderAndEncode(sc testharness.VideoScenario, outPath string) error {
	cmd := exec.Command("ffmpeg", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgb24",
		"-s", fmt.Sprintf("%dx%d", sc.Width, sc.Height),
		"-r", fmt.Sprintf("%d", sc.FPS),
		"-i", "-",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "veryfast",
		"-f", "mpegts", outPath,
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}

	base := groundTexture(12345, sc.Width, sc.Height)
	bar := bridgeBarRect(sc.Width, sc.Height)

	for _, fg := range sc.Frames {
		frame := image.NewRGBA(base.Bounds())
		draw.Draw(frame, frame.Bounds(), base, image.Point{}, draw.Src)
		draw.Draw(frame, bar, &image.Uniform{C: color.RGBA{R: 120, G: 120, B: 125, A: 255}}, image.Point{}, draw.Src)

		for i, v := range fg.Vehicles {
			if v.Occluded || !v.Visible {
				continue
			}
			col := vehicleColors[i%len(vehicleColors)]
			drawVehicle(frame, v.CX, v.CY, v.W, v.H, col)
		}

		rgb := rgbaToRGB24(frame)
		if _, err := stdin.Write(rgb); err != nil {
			stdin.Close()
			cmd.Wait()
			return err
		}
	}
	stdin.Close()
	return cmd.Wait()
}

// rgbaToRGB24 drops the alpha channel ffmpeg's rawvideo/rgb24 input does not expect.
func rgbaToRGB24(img *image.RGBA) []byte {
	b := img.Bounds()
	out := make([]byte, 0, b.Dx()*b.Dy()*3)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		rowStart := img.PixOffset(b.Min.X, y)
		row := img.Pix[rowStart : rowStart+b.Dx()*4]
		for x := 0; x < b.Dx(); x++ {
			out = append(out, row[x*4], row[x*4+1], row[x*4+2])
		}
	}
	return out
}
