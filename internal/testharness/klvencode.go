package testharness

import (
	"encoding/binary"
)

// KLVPose is every field the synthetic clip's ground truth carries for one frame's platform/
// sensor telemetry — the harness's own shape, independent of obs.KLVPayload (internal/door/
// video's decode target), so the encoder below cannot accidentally reuse the decoder's struct
// and therefore its scaling constants by reference.
type KLVPose struct {
	PTSMillis int64

	PlatformHeadingDeg float64
	PlatformPitchDeg   float64
	PlatformRollDeg    float64

	SensorLat, SensorLon float64
	SensorAltM           float64
	SensorHFOVDeg        float64
	SensorVFOVDeg        float64

	SensorRelAzimuthDeg   float64
	SensorRelElevationDeg float64
	SensorRelRollDeg      float64

	FrameCenterLat, FrameCenterLon float64
	FrameCenterElevM               float64
}

var harnessUASLDSKey = [16]byte{0x06, 0x0E, 0x2B, 0x34, 0x02, 0x0B, 0x01, 0x01, 0x0E, 0x01, 0x03, 0x01, 0x01, 0x00, 0x00, 0x00}

// EncodeKLV builds one valid MISB ST 0601 Local Set packet from pose, independently of
// internal/door/video's decoder (phase-4 brief item 3: "the encoder lives only in the harness") —
// this function's scaling arithmetic is written fresh here, not called from or shared with the
// product package, so a bug in one cannot be invisible to the other.
func EncodeKLV(pose KLVPose) []byte {
	var items [][]byte

	item := func(tag byte, value []byte) {
		items = append(items, append([]byte{tag, byte(len(value))}, value...))
	}

	u64 := make([]byte, 8)
	binary.BigEndian.PutUint64(u64, uint64(pose.PTSMillis)*1000)
	item(2, u64)

	item(5, u16(unsignedUnscale(pose.PlatformHeadingDeg, 0, 360)))
	item(6, i16(signedUnscale(pose.PlatformPitchDeg, 20)))
	item(7, i16(signedUnscale(pose.PlatformRollDeg, 50)))

	item(13, i32(signedUnscale32(pose.SensorLat, 90)))
	item(14, i32(signedUnscale32(pose.SensorLon, 180)))
	item(15, u16(unsignedUnscale(pose.SensorAltM+900, 0, 19900)))
	item(16, u16(unsignedUnscale(pose.SensorHFOVDeg, 0, 180)))
	item(17, u16(unsignedUnscale(pose.SensorVFOVDeg, 0, 180)))

	item(18, u32(unsignedUnscale32(pose.SensorRelAzimuthDeg, 0, 360)))
	item(19, i32(signedUnscale32(pose.SensorRelElevationDeg, 180)))
	item(20, u32(unsignedUnscale32(pose.SensorRelRollDeg, 0, 360)))

	item(23, i32(signedUnscale32(pose.FrameCenterLat, 90)))
	item(24, i32(signedUnscale32(pose.FrameCenterLon, 180)))
	item(25, u16(unsignedUnscale(pose.FrameCenterElevM+900, 0, 19900)))

	var body []byte
	for _, it := range items {
		body = append(body, it...)
	}
	// Checksum (tag 1, length 2) is always last; it covers the 16-byte key, the LS length, and
	// every byte of body so far, plus its own (tag, length) header — never the value itself.
	lsLen := len(body) + 4 // + this checksum item's own 4 bytes (tag,len,2-byte value)
	var pkt []byte
	pkt = append(pkt, harnessUASLDSKey[:]...)
	pkt = append(pkt, berLength(lsLen)...)
	pkt = append(pkt, body...)
	pkt = append(pkt, 1, 2) // checksum tag + length, value appended below
	sum := harnessChecksum(pkt)
	cs := make([]byte, 2)
	binary.BigEndian.PutUint16(cs, sum)
	pkt = append(pkt, cs...)
	return pkt
}

// EncodeKLVBadChecksum builds a packet identical to EncodeKLV's but with the final checksum byte
// corrupted — the G-VID-4 "a packet with a bad checksum is rejected" fixture.
func EncodeKLVBadChecksum(pose KLVPose) []byte {
	pkt := EncodeKLV(pose)
	pkt[len(pkt)-1] ^= 0xFF
	return pkt
}

func berLength(n int) []byte {
	if n < 128 {
		return []byte{byte(n)}
	}
	// long form: this harness only ever needs one or two length bytes for ST 0601 packets this
	// small, but encodes generally.
	var b []byte
	v := n
	for v > 0 {
		b = append([]byte{byte(v & 0xFF)}, b...)
		v >>= 8
	}
	return append([]byte{0x80 | byte(len(b))}, b...)
}

// harnessChecksum is the SAME algorithm MISB ST 0601 Annex B specifies (sum of 16-bit big-endian
// words, mod 65536) — written independently of internal/door/video's berChecksum so a transcription
// error in one has no reason to match the other.
func harnessChecksum(data []byte) uint16 {
	var sum uint32
	n := len(data)
	for i := 0; i+1 < n; i += 2 {
		sum += uint32(data[i])<<8 | uint32(data[i+1])
	}
	if n%2 == 1 {
		sum += uint32(data[n-1]) << 8
	}
	return uint16(sum)
}

func unsignedUnscale(v, lo, hi float64) uint32 {
	return uint32((v - lo) / (hi - lo) * float64(^uint16(0)))
}
func unsignedUnscale32(v, lo, hi float64) uint64 {
	return uint64((v - lo) / (hi - lo) * float64(^uint32(0)))
}
func signedUnscale(v, span float64) int32   { return int32(v / span * float64((int32(1)<<15)-1)) }
func signedUnscale32(v, span float64) int64 { return int64(v / span * float64((int64(1)<<31)-1)) }

func u16(v uint32) []byte {
	b := make([]byte, 2)
	binary.BigEndian.PutUint16(b, uint16(v))
	return b
}
func i16(v int32) []byte {
	b := make([]byte, 2)
	binary.BigEndian.PutUint16(b, uint16(int16(v)))
	return b
}
func u32(v uint64) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(v))
	return b
}
func i32(v int64) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(int32(v)))
	return b
}
