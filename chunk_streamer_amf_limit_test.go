package rtmp

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/livekit/go-rtmp/message"
)

// fmt 0 chunk on chunk stream 3, followed by one 128-byte chunk of payload.
func firstChunk(typeID message.TypeID, messageLength uint32) []byte {
	b := []byte{
		0x03,
		0x00, 0x00, 0x00,
		byte(messageLength >> 16), byte(messageLength >> 8), byte(messageLength),
		byte(typeID),
		0x00, 0x00, 0x00, 0x00,
	}
	return append(b, make([]byte, DefaultChunkSize)...)
}

func TestReadChunkLimitsAMFMessageSize(t *testing.T) {
	cases := []struct {
		name      string
		config    *StreamControlStateConfig
		typeID    message.TypeID
		length    uint32
		wantError bool
	}{
		{"command at default limit", nil, message.TypeIDCommandMessageAMF0, DefaultMaxAMFMessageSize, false},
		{"command over default limit", nil, message.TypeIDCommandMessageAMF0, DefaultMaxAMFMessageSize + 1, true},
		{"AMF3 command over default limit", nil, message.TypeIDCommandMessageAMF3, DefaultMaxAMFMessageSize + 1, true},
		{"data over default limit", nil, message.TypeIDDataMessageAMF0, DefaultMaxAMFMessageSize + 1, true},
		{"shared object over default limit", nil, message.TypeIDSharedObjectMessageAMF0, DefaultMaxAMFMessageSize + 1, true},
		{"video is not limited", nil, message.TypeIDVideoMessage, MaxChunkSize, false},
		{"configured limit", (&StreamControlStateConfig{MaxAMFMessageSize: 1024}).normalize(), message.TypeIDCommandMessageAMF0, 1025, true},
		{"raised limit", (&StreamControlStateConfig{MaxAMFMessageSize: 1 << 20}).normalize(), message.TypeIDCommandMessageAMF0, DefaultMaxAMFMessageSize + 1, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			streamer := NewChunkStreamer(bytes.NewReader(firstChunk(tc.typeID, tc.length)), nil, tc.config)

			_, err := streamer.readChunk()
			if tc.wantError {
				require.ErrorContains(t, err, "AMF message too large")
			} else {
				require.NoError(t, err)
			}
		})
	}
}
