// Package video is brain's video door: it pulls a subscribed RTSP stream via an ffmpeg
// subprocess (never publishes — phase-4 brief item 2), decodes MISB ST 0601 KLV telemetry off a
// sidecar UDP channel (see door.go's doc comment for why KLV travels separately from the RTSP
// video), runs detection and tracking over the decoded frames, and geo-registers each track.
//
// This file is the KLV decoder only. There is no encoder here, by design (phase-4 brief item 3:
// "the encoder lives only in the harness") — internal/testharness/klvencode.go builds packets
// independently, with its own copy of the scaling arithmetic, so a bug in this file's decode math
// cannot be masked by the same bug existing in whatever built the packet it is asked to decode.
package video

import (
	"encoding/binary"
	"errors"
	"fmt"

	"brain/internal/obs"
)

// uasLDSKey is the 16-byte MISB ST 0601 "UAS Datalink Local Set" universal key every packet
// starts with (MISB ST 0107's UL registry). A packet that does not start with this is not a
// ST 0601 Local Set at all, never guessed at as one with a different key.
var uasLDSKey = [16]byte{0x06, 0x0E, 0x2B, 0x34, 0x02, 0x0B, 0x01, 0x01, 0x0E, 0x01, 0x03, 0x01, 0x01, 0x00, 0x00, 0x00}

const (
	tagChecksum           = 1
	tagPrecisionTimeStamp = 2
	tagPlatformHeading    = 5
	tagPlatformPitch      = 6
	tagPlatformRoll       = 7
	tagSensorLatitude     = 13
	tagSensorLongitude    = 14
	tagSensorTrueAltitude = 15
	tagSensorHFOV         = 16
	tagSensorVFOV         = 17
	tagSensorRelAzimuth   = 18
	tagSensorRelElevation = 19
	tagSensorRelRoll      = 20
	tagFrameCenterLat     = 23
	tagFrameCenterLon     = 24
	tagFrameCenterElev    = 25
)

// ErrBadChecksum is returned, named, when a KLV packet's trailing checksum does not match the
// bytes it covers. The caller must count and discard the packet (G-VID-4) — this package never
// attempts to repair or re-derive a checksum.
var ErrBadChecksum = errors.New("klv: checksum mismatch")

// ErrNotKLV is returned when raw does not begin with the MISB ST 0601 UAS LDS universal key.
var ErrNotKLV = errors.New("klv: does not start with the UAS LDS universal key")

// berChecksum computes MISB ST 0601 Annex B's 16-bit checksum: the sum, mod 65536, of data
// interpreted as big-endian 16-bit words (the trailing odd byte, if any, is high-byte padded).
// data must be every byte from the start of the 16-byte key through the checksum tag's own
// 2-byte (tag, length) header — NOT including the 2-byte checksum value itself.
func berChecksum(data []byte) uint16 {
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

// decodeBERLength reads a BER length (short or long form) starting at b[0]. Returns the decoded
// length and how many bytes the length field itself occupied.
func decodeBERLength(b []byte) (length int, consumed int, err error) {
	if len(b) == 0 {
		return 0, 0, errors.New("klv: truncated BER length")
	}
	if b[0] < 0x80 {
		return int(b[0]), 1, nil
	}
	n := int(b[0] &^ 0x80)
	if n == 0 || n > 8 || len(b) < 1+n {
		return 0, 0, errors.New("klv: invalid long-form BER length")
	}
	var v uint64
	for i := range n {
		v = v<<8 | uint64(b[1+i])
	}
	return int(v), 1 + n, nil
}

// DecodeKLV parses one raw MISB ST 0601 Local Set packet: the 16-byte key, a BER length, and a
// sequence of (tag, BER length, value) items ending with the tag-1 checksum. Every tag found is
// kept in AllTags whether or not this package knows how to interpret it (phase-4 brief item 3:
// "unknown tags kept, never guessed") — the typed fields are a decode of the subset this package
// does interpret, derived from AllTags, never the other way around.
//
// A packet whose checksum does not verify is rejected with ErrBadChecksum and MUST be discarded
// by the caller, counted, never repaired (G-VID-4) — this function performs no correction of any
// kind on a mismatch.
func DecodeKLV(raw []byte) (obs.KLVPayload, error) {
	var p obs.KLVPayload
	if len(raw) < 16 || [16]byte(raw[:16]) != uasLDSKey {
		return p, ErrNotKLV
	}
	lsLen, lenConsumed, err := decodeBERLength(raw[16:])
	if err != nil {
		return p, fmt.Errorf("klv: LS length: %w", err)
	}
	body := raw[16+lenConsumed:]
	if len(body) < lsLen {
		return p, fmt.Errorf("klv: LS length %d exceeds packet (have %d bytes)", lsLen, len(body))
	}
	body = body[:lsLen]

	var tags []obs.KLVTag
	var checksumValue uint16
	var sawChecksum bool
	coveredEnd := 0 // offset into body where the checksum's tag+length header ends
	off := 0
	for off < len(body) {
		tag := int(body[off])
		off++
		if off >= len(body) {
			return p, fmt.Errorf("klv: truncated tag %d", tag)
		}
		vlen, consumed, err := decodeBERLength(body[off:])
		if err != nil {
			return p, fmt.Errorf("klv: tag %d length: %w", tag, err)
		}
		off += consumed
		if off+vlen > len(body) {
			return p, fmt.Errorf("klv: tag %d value exceeds packet", tag)
		}
		val := body[off : off+vlen]

		if tag == tagChecksum {
			if vlen != 2 {
				return p, fmt.Errorf("klv: checksum tag has length %d, want 2", vlen)
			}
			checksumValue = binary.BigEndian.Uint16(val)
			sawChecksum = true
			coveredEnd = off // the two-byte value itself is excluded from the covered span
			off += vlen
			break // checksum is always the last item (MISB ST 0601 Annex B)
		}

		tags = append(tags, obs.KLVTag{Tag: tag, Raw: append([]byte(nil), val...)})
		off += vlen
	}
	if !sawChecksum {
		return p, errors.New("klv: no checksum tag found")
	}

	// coveredEnd is an offset into body; the checksum covers from the start of the 16-byte key
	// through the checksum tag's own (tag, length) header, i.e. everything up to and including
	// byte raw[16+lenConsumed+coveredEnd-1-2] (the two length bytes of the checksum's own header
	// are already inside [0:coveredEnd] since coveredEnd was captured before advancing past vlen).
	covered := raw[:16+lenConsumed+coveredEnd]
	want := berChecksum(covered)
	if want != checksumValue {
		return p, fmt.Errorf("%w: got %04x, want %04x", ErrBadChecksum, checksumValue, want)
	}

	p.AllTags = tags
	p.ChecksumOK = true
	for _, t := range tags {
		switch t.Tag {
		case tagPrecisionTimeStamp:
			if len(t.Raw) == 8 {
				micros := binary.BigEndian.Uint64(t.Raw)
				p.PTS = int64(micros / 1000)
			}
		case tagPlatformHeading:
			if len(t.Raw) == 2 {
				p.PlatformHeading = unsignedScale(binary.BigEndian.Uint16(t.Raw), 16, 0, 360)
			}
		case tagPlatformPitch:
			if len(t.Raw) == 2 {
				p.PlatformPitch = signedScale(int16(binary.BigEndian.Uint16(t.Raw)), 16, 20)
			}
		case tagPlatformRoll:
			if len(t.Raw) == 2 {
				p.PlatformRoll = signedScale(int16(binary.BigEndian.Uint16(t.Raw)), 16, 50)
			}
		case tagSensorLatitude:
			if len(t.Raw) == 4 {
				p.SensorLat = signedScale32(int32(binary.BigEndian.Uint32(t.Raw)), 90)
			}
		case tagSensorLongitude:
			if len(t.Raw) == 4 {
				p.SensorLon = signedScale32(int32(binary.BigEndian.Uint32(t.Raw)), 180)
			}
		case tagSensorTrueAltitude:
			if len(t.Raw) == 2 {
				p.SensorAlt = -900 + unsignedScale(binary.BigEndian.Uint16(t.Raw), 16, 0, 19900)
			}
		case tagSensorHFOV:
			if len(t.Raw) == 2 {
				p.SensorHFOV = unsignedScale(binary.BigEndian.Uint16(t.Raw), 16, 0, 180)
			}
		case tagSensorVFOV:
			if len(t.Raw) == 2 {
				p.SensorVFOV = unsignedScale(binary.BigEndian.Uint16(t.Raw), 16, 0, 180)
			}
		case tagSensorRelAzimuth:
			if len(t.Raw) == 4 {
				p.SensorRelAzimuth = unsignedScale32(binary.BigEndian.Uint32(t.Raw), 0, 360)
			}
		case tagSensorRelElevation:
			if len(t.Raw) == 4 {
				p.SensorRelElevation = signedScale32(int32(binary.BigEndian.Uint32(t.Raw)), 180)
			}
		case tagSensorRelRoll:
			if len(t.Raw) == 4 {
				p.SensorRelRoll = unsignedScale32(binary.BigEndian.Uint32(t.Raw), 0, 360)
			}
		case tagFrameCenterLat:
			if len(t.Raw) == 4 {
				p.FrameCenterLat = signedScale32(int32(binary.BigEndian.Uint32(t.Raw)), 90)
			}
		case tagFrameCenterLon:
			if len(t.Raw) == 4 {
				p.FrameCenterLon = signedScale32(int32(binary.BigEndian.Uint32(t.Raw)), 180)
			}
		case tagFrameCenterElev:
			if len(t.Raw) == 2 {
				p.FrameCenterElv = -900 + unsignedScale(binary.BigEndian.Uint16(t.Raw), 16, 0, 19900)
			}
		}
	}
	return p, nil
}

// unsignedScale maps an N-bit unsigned raw value linearly onto [lo, hi].
func unsignedScale(raw uint16, bits int, lo, hi float64) float64 {
	maxV := float64((uint32(1) << uint(bits)) - 1)
	return lo + float64(raw)/maxV*(hi-lo)
}

func unsignedScale32(raw uint32, lo, hi float64) float64 {
	maxV := float64(^uint32(0))
	return lo + float64(raw)/maxV*(hi-lo)
}

// signedScale maps an N-bit signed raw value linearly onto [-span, +span], matching MISB ST 0601's
// convention of using the signed range's magnitude (not the full two's-complement span) as the
// physical bound, e.g. tag 6 Platform Pitch Angle raw int16 onto [-20, 20] degrees.
func signedScale(raw int16, bits int, span float64) float64 {
	maxV := float64((int32(1) << uint(bits-1)) - 1)
	return float64(raw) / maxV * span
}

func signedScale32(raw int32, span float64) float64 {
	maxV := float64(int64(1)<<31 - 1)
	return float64(raw) / maxV * span
}
