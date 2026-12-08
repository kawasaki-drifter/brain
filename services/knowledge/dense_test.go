package knowledge

import (
	"encoding/binary"
	"math"
	"testing"
)

func packFloat32LE(vec []float32) []byte {
	buf := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(buf[i*4:i*4+4], math.Float32bits(v))
	}
	return buf
}

func TestUnpackFloat32LE_RoundTrips(t *testing.T) {
	want := []float32{1.5, -2.25, 0, 3.125}
	blob := packFloat32LE(want)
	got, ok := unpackFloat32LE(blob, len(want))
	if !ok {
		t.Fatal("expected ok=true for a well-formed blob")
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: got %v want %v", i, got[i], want[i])
		}
	}
}

func TestUnpackFloat32LE_RejectsLengthMismatch(t *testing.T) {
	blob := packFloat32LE([]float32{1, 2, 3})
	if _, ok := unpackFloat32LE(blob, 4); ok {
		t.Fatal("a blob shorter than dim*4 must not be accepted as that many floats")
	}
	if _, ok := unpackFloat32LE(blob, 0); ok {
		t.Fatal("dim<=0 must not be accepted")
	}
}

func TestCosineSimilarity_IdenticalVectorsScoreOne(t *testing.T) {
	v := []float32{1, 2, 3}
	if s := cosineSimilarity(v, v); math.Abs(s-1.0) > 1e-9 {
		t.Fatalf("identical vectors: got %v, want ~1.0", s)
	}
}

func TestCosineSimilarity_OrthogonalVectorsScoreZero(t *testing.T) {
	a := []float32{1, 0}
	b := []float32{0, 1}
	if s := cosineSimilarity(a, b); math.Abs(s) > 1e-9 {
		t.Fatalf("orthogonal vectors: got %v, want ~0.0", s)
	}
}

func TestCosineSimilarity_OppositeVectorsScoreNegativeOne(t *testing.T) {
	a := []float32{1, 2}
	b := []float32{-1, -2}
	if s := cosineSimilarity(a, b); math.Abs(s+1.0) > 1e-9 {
		t.Fatalf("opposite vectors: got %v, want ~-1.0", s)
	}
}

func TestCosineSimilarity_ZeroNormScoresZeroNotNaN(t *testing.T) {
	zero := []float32{0, 0, 0}
	other := []float32{1, 2, 3}
	if s := cosineSimilarity(zero, other); s != 0 {
		t.Fatalf("a zero-norm vector must score 0, not divide by zero: got %v", s)
	}
}

func TestIsNoSuchTable(t *testing.T) {
	if isNoSuchTable(nil) {
		t.Fatal("nil error is not \"no such table\"")
	}
}
