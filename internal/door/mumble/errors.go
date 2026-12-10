package mumble

import "errors"

var (
	errShortVarint         = errors.New("mumble: truncated protobuf field")
	errUnsupportedWireType = errors.New("mumble: unsupported protobuf wire type")
	errRejected            = errors.New("mumble: server rejected authentication")
	errNoCodec             = errors.New("mumble: audio packet uses a codec brain does not decode (opus only)")
)
