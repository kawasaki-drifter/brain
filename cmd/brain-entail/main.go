// Command brain-entail is the meaning-aware veto's entailment specialist, run OUT-OF-PROCESS so the native
// onnxruntime library (loaded via purego, no cgo) is the only thing in this binary — brain's own server
// never links it. It reads newline-delimited JSON requests {"premise","hypothesis"} on stdin and writes
// {"label","prob"} on stdout. "prob" is the WINNING label's own softmax probability, not always the
// entailment-class probability, so a confident Contradiction verdict carries its own probability, not the
// near-zero entailment one. The product (internal/analyst) owns the threshold and the veto decision
// (docs/01-ARCHITECTURE.md §2.4); this binary is deterministic — a classifier, no sampling.
//
// Ported from superConductor's cmd/scd-entail/main.go (read-only reference, CLAUDE.md rule 1) per
// ops/phase-6/BRIEF-R7.md Fix 2 point 1 — brain writes its own cmd/, superConductor's stays untouched.
//
// A pair the tokenizer would have to TRUNCATE to fit its configured window is refused here, before the
// model ever runs, rather than classified over whatever survived the cut. tk.EncodePair (the vendored
// sugarme/tokenizer) already computes the true pre-truncation length and reports the discarded remainder
// via Encoding.Overflowing — that is the authority this file defers to; nothing here estimates a token
// count from a character length. The caller (services/entail.Client) is told THIS, a distinct status, and
// decides what to do about it — it is never left to guess from the label alone.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"

	ort "github.com/shota3506/onnxruntime-purego/onnxruntime"
	"github.com/sugarme/tokenizer"
	"github.com/sugarme/tokenizer/pretrained"
)

type request struct {
	Premise    string `json:"premise"`
	Hypothesis string `json:"hypothesis"`
}

type response struct {
	Label string  `json:"label"`
	Prob  float64 `json:"prob"`
	// Truncated is true when the tokenizer would have had to discard part of (premise, hypothesis) to fit
	// its configured window. Label/Prob are the zero value in that case; the model was never run. This is
	// a DISTINCT status from Err: it is not a failure, it is the specialist correctly refusing to reason
	// over a premise it cannot see in full.
	Truncated bool   `json:"truncated,omitempty"`
	Err       string `json:"err,omitempty"`
}

var labels = [3]string{"contradiction", "entailment", "neutral"}

func main() {
	ortLib := flag.String("ort-lib", "", "path to the libonnxruntime dynamic library")
	modelPath := flag.String("model", "", "path to the NLI onnx model")
	tokPath := flag.String("tokenizer", "", "path to tokenizer.json")
	flag.Parse()

	tk, err := pretrained.FromFile(*tokPath)
	must(err, "tokenizer")
	rt, err := ort.NewRuntime(*ortLib, 23)
	must(err, "runtime")
	env, err := rt.NewEnv("brain-entail", ort.LoggingLevelWarning)
	must(err, "env")
	sess, err := rt.NewSession(env, *modelPath, nil)
	must(err, "session")

	dec := json.NewDecoder(bufio.NewReader(os.Stdin))
	out := json.NewEncoder(os.Stdout)
	for {
		var req request
		if err := dec.Decode(&req); err != nil {
			return // EOF or bad input closes the service
		}
		lab, prob, truncated, err := classify(rt, sess, tk, req.Premise, req.Hypothesis)
		resp := response{Label: lab, Prob: prob, Truncated: truncated}
		if err != nil {
			resp.Err = err.Error()
		}
		out.Encode(resp)
	}
}

// classify returns (label, prob, truncated, err). truncated is checked BEFORE anything is asked of the
// model — Overflowing is non-empty iff EncodePair discarded part of the pair to fit the tokenizer's
// configured window, which is the tokenizer's own report of what actually happened, not an estimate. When
// true, the model is never run: classifying a premise the veto did not fully see would be exactly the
// failure this file exists to refuse.
func classify(rt *ort.Runtime, sess *ort.Session, tk *tokenizer.Tokenizer, premise, hyp string) (string, float64, bool, error) {
	enc, err := tk.EncodePair(premise, hyp, true)
	if err != nil {
		return "", 0, false, err
	}
	if len(enc.Overflowing) > 0 {
		return "", 0, true, nil
	}
	ids := toInt64(enc.Ids)
	mask := toInt64(enc.AttentionMask)
	n := int64(len(ids))
	idsV, err := ort.NewTensorValue(rt, ids, []int64{1, n})
	if err != nil {
		return "", 0, false, err
	}
	maskV, err := ort.NewTensorValue(rt, mask, []int64{1, n})
	if err != nil {
		return "", 0, false, err
	}
	// Input names are the model's OWN onnx export (cross-encoder/nli-deberta-v3-small's
	// onnx/model.onnx, HF's standard transformers.onnx naming) — confirmed by reading the raw
	// protobuf's node names directly (`strings model.onnx | grep ...`), not assumed from the
	// superConductor prototype's own custom export, which used "ids"/"mask".
	res, err := sess.Run(context.Background(), map[string]*ort.Value{"input_ids": idsV, "attention_mask": maskV})
	if err != nil {
		return "", 0, false, err
	}
	logits, _, err := ort.GetTensorData[float32](res["logits"])
	if err != nil {
		return "", 0, false, err
	}
	probs := softmax(logits)
	best := 0
	for i := range probs {
		if probs[i] > probs[best] {
			best = i
		}
	}
	return labels[best], probs[best], false, nil
}

func softmax(x []float32) []float64 {
	mx := x[0]
	for _, v := range x {
		if v > mx {
			mx = v
		}
	}
	sum := 0.0
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = math.Exp(float64(v - mx))
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}

func toInt64(x []int) []int64 {
	o := make([]int64, len(x))
	for i, v := range x {
		o[i] = int64(v)
	}
	return o
}

func must(err error, what string) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "brain-entail:", what, err)
		os.Exit(1)
	}
}
