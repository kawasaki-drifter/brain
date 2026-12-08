package obs

import (
	"crypto/rand"
	"sync"
	"time"
)

// ULID: 48-bit millisecond timestamp + 80-bit randomness, Crockford base32, 26 chars.
// No vendored ULID library exists in this module yet (docs/CORE-IMPORT.md lists what came in;
// oklog/ulid is not among it), and pulling one in for 40 lines of encoding is not worth a new
// dependency, so it is written here directly.

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var ulidMu sync.Mutex
var lastMS int64
var lastRand [10]byte

// NewULID mints a ULID for "now". Monotonic within the same millisecond: if two calls land in the
// same ms, the random part is incremented rather than re-rolled, so obs_id ordering matches arrival
// order even at high ingest rates (observations are compared/sorted by obs_id in the store).
func NewULID(now time.Time) string {
	ulidMu.Lock()
	defer ulidMu.Unlock()
	ms := now.UnixMilli()
	var r [10]byte
	if ms == lastMS {
		r = lastRand
		incRand(&r)
	} else {
		rand.Read(r[:])
		lastMS = ms
	}
	lastRand = r
	return encodeULID(ms, r)
}

func incRand(r *[10]byte) {
	for i := len(r) - 1; i >= 0; i-- {
		r[i]++
		if r[i] != 0 {
			return
		}
	}
}

func encodeULID(ms int64, r [10]byte) string {
	var b [16]byte
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	copy(b[6:], r[:])

	out := make([]byte, 26)
	// 128 bits -> 26 base32 chars (last char carries 2 bits, top 2 bits unused).
	var bits uint64
	var bitCount int
	bi := 0
	oi := 0
	for oi < 26 {
		for bitCount < 5 && bi < 16 {
			bits = (bits << 8) | uint64(b[bi])
			bitCount += 8
			bi++
		}
		if bitCount < 5 {
			bits <<= uint(5 - bitCount)
			bitCount = 5
		}
		idx := (bits >> uint(bitCount-5)) & 0x1F
		out[oi] = crockford[idx]
		bitCount -= 5
		oi++
	}
	return string(out)
}
