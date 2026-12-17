package rtmp

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"github.com/livekit/go-rtmp/message"
)

const deepNestingChildEnv = "GO_RTMP_DEEP_NESTING_CHILD"

// deeplyNestedConnectArgs returns an AMF0 object with one property whose value
// is a chain of single-element strict arrays, depth levels deep.
func deeplyNestedConnectArgs(depth int) []byte {
	var b bytes.Buffer
	b.WriteByte(0x03) // object
	b.Write([]byte{0x00, 0x01, 'a'})
	level := []byte{0x0a, 0x00, 0x00, 0x00, 0x01} // strict array, length 1
	for i := 0; i < depth; i++ {
		b.Write(level)
	}
	b.WriteByte(0x05)                 // null
	b.Write([]byte{0x00, 0x00, 0x09}) // object end
	return b.Bytes()
}

func sendRawConnect(t *testing.T, c *ClientConn, body []byte) {
	stream, err := c.conn.streams.At(ControlStreamID)
	require.NoError(t, err)

	err = stream.Write(3, 0, &message.CommandMessage{
		CommandName:   "connect",
		TransactionID: 1,
		Encoding:      message.EncodingTypeAMF0,
		Body:          bytes.NewReader(body),
	})
	require.NoError(t, err)
}

// Decoding a deeply nested connect command overflows the goroutine stack, which
// is fatal to the process and cannot be recovered, so the server runs in a child.
func TestServerSurvivesDeeplyNestedConnect(t *testing.T) {
	if os.Getenv(deepNestingChildEnv) == "1" {
		runDeeplyNestedConnect(t)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerSurvivesDeeplyNestedConnect$", "-test.v")
	cmd.Env = append(os.Environ(), deepNestingChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if len(out) > 2048 {
			out = out[:2048]
		}
		t.Fatalf("server process did not survive a deeply nested connect command: %v\n%s", err, out)
	}
}

func runDeeplyNestedConnect(t *testing.T) {
	config := &ConnConfig{
		Handler: &serverCanAcceptConnectHandler{},
		Logger:  logrus.StandardLogger(),
	}

	prepareConnection(t, config, func(c *ClientConn) {
		sendRawConnect(t, c, deeplyNestedConnectArgs(2_500_000))

		// The server must close this connection rather than crash. A second,
		// well-formed connection proves the process is still serving.
		require.Eventually(t, func() bool { return c.LastError() != nil }, 5*time.Second, 50*time.Millisecond)
	})

	prepareConnection(t, config, func(c *ClientConn) {
		require.NoError(t, c.Connect(nil))
	})
}
