// Package mumble is brain's receive-only Mumble client (phase-3 brief item 1): it joins the
// configured channels self-muted, decodes each user's Opus stream separately, and emits voice
// observations. It never transmits audio — see door.go's package doc for the full argument.
//
// The Mumble CONTROL-channel wire protocol (message framing, the handful of protobuf fields this
// package reads and writes) is hand-rolled here rather than built on layeh.com/gumble (MPL-2.0,
// evaluated and licence-acceptable) because gumble's Dial/DialWithDialer owns the raw net.Conn
// internally with no seam to insert a byte-counting wrapper, and "vendored, unmodified" (the
// brief's own rule for a borrowed library) rules out forking it to add one. Implementing the
// small subset needed follows internal/door/tak's existing shape (a Door that owns its connection
// end to end, countingConn wrapping it) instead of fighting a library for a seam it does not
// expose. The field numbers below are read from the public protocol (confirmed against gumble's
// generated MumbleProto/Mumble.pb.go purely as a reference while writing this, never imported —
// a protocol's field layout is not copyrightable expression, the generated code implementing it
// is, and this package shares none of it).
package mumble

import "encoding/binary"

// Message types, Mumble's control-channel wire protocol (TCP: 2-byte big-endian type + 4-byte
// big-endian length + payload). Only the ones this package sends or reads are named; the rest
// exist so a received type can be identified and skipped rather than mis-parsed.
const (
	msgVersion             = 0
	msgUDPTunnel           = 1
	msgAuthenticate        = 2
	msgPing                = 3
	msgReject              = 4
	msgServerSync          = 5
	msgChannelRemove       = 6
	msgChannelState        = 7
	msgUserRemove          = 8
	msgUserState           = 9
	msgBanList             = 10
	msgTextMessage         = 11
	msgPermissionDenied    = 12
	msgACL                 = 13
	msgQueryUsers          = 14
	msgCryptSetup          = 15
	msgContextActionModify = 16
	msgContextAction       = 17
	msgUserList            = 18
	msgVoiceTarget         = 19
	msgPermissionQuery     = 20
	msgCodecVersion        = 21
	msgUserStats           = 22
	msgRequestBlob         = 23
	msgServerConfig        = 24
	msgSuggestConfig       = 25
)

// --- minimal protobuf wire subset: varint and length-delimited (string/bytes) fields only. ---
// Every message this package encodes or decodes (Version, Authenticate, Ping, ServerSync,
// ChannelState, UserState) uses only these two wire types; the rest of proto2's wire format
// (fixed32/fixed64, groups) is never needed and is not implemented.

const (
	wireVarint = 0
	wireBytes  = 2
)

func putUvarint(buf []byte, v uint64) []byte {
	var tmp [10]byte
	n := binary.PutUvarint(tmp[:], v)
	return append(buf, tmp[:n]...)
}

func appendTag(buf []byte, field, wireType int) []byte {
	return putUvarint(buf, uint64(field)<<3|uint64(wireType))
}

func appendVarintField(buf []byte, field int, v uint64) []byte {
	buf = appendTag(buf, field, wireVarint)
	return putUvarint(buf, v)
}

func appendBoolField(buf []byte, field int, v bool) []byte {
	if v {
		return appendVarintField(buf, field, 1)
	}
	return appendVarintField(buf, field, 0)
}

func appendStringField(buf []byte, field int, s string) []byte {
	buf = appendTag(buf, field, wireBytes)
	buf = putUvarint(buf, uint64(len(s)))
	return append(buf, s...)
}

// pbField is one decoded field: a varint value, or a length-delimited byte slice (string/bytes/
// nested message, undistinguished — the caller knows which it asked for).
type pbField struct {
	varint uint64
	bytes  []byte
}

// decodeFields walks a protobuf message's wire bytes and buckets every field by number, in
// encounter order (so repeated fields are every entry in fields[n], in the order they arrived).
// Fixed32/fixed64/group wire types are skipped by length (never produced by anything this
// package's peer sends among the fields read here) rather than rejected, so an unknown or
// unused field never aborts the parse.
func decodeFields(data []byte) (map[int][]pbField, error) {
	out := map[int][]pbField{}
	for len(data) > 0 {
		key, n := binary.Uvarint(data)
		if n <= 0 {
			return nil, errShortVarint
		}
		data = data[n:]
		field := int(key >> 3)
		wireType := int(key & 0x7)
		switch wireType {
		case wireVarint:
			v, n := binary.Uvarint(data)
			if n <= 0 {
				return nil, errShortVarint
			}
			data = data[n:]
			out[field] = append(out[field], pbField{varint: v})
		case wireBytes:
			l, n := binary.Uvarint(data)
			if n <= 0 {
				return nil, errShortVarint
			}
			data = data[n:]
			if uint64(len(data)) < l {
				return nil, errShortVarint
			}
			out[field] = append(out[field], pbField{bytes: data[:l]})
			data = data[l:]
		case 1: // fixed64
			if len(data) < 8 {
				return nil, errShortVarint
			}
			data = data[8:]
		case 5: // fixed32
			if len(data) < 4 {
				return nil, errShortVarint
			}
			data = data[4:]
		default:
			return nil, errUnsupportedWireType
		}
	}
	return out, nil
}

func fieldVarint(fields map[int][]pbField, num int) (uint64, bool) {
	fs := fields[num]
	if len(fs) == 0 {
		return 0, false
	}
	return fs[len(fs)-1].varint, true // proto semantics: last value wins for a singular field
}

func fieldString(fields map[int][]pbField, num int) (string, bool) {
	fs := fields[num]
	if len(fs) == 0 {
		return "", false
	}
	return string(fs[len(fs)-1].bytes), true
}
