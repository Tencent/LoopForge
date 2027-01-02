package preview

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"agentflow/internal/domain"

	"github.com/gorilla/websocket"
)

const (
	RunnerTunnelPath        = "/runners/preview/connect"
	RunnerTunnelProtocol    = "agentflow-preview-h2"
	RunnerTunnelRequestPath = "/preview"
	RunnerTunnelConnection  = "Agentflow-Preview-Connection"
	RunnerTunnelConcurrency = 12
	RunnerTunnelBodyError   = "Agentflow-Preview-Body-Error"

	tunnelFrameSize    = 32 << 10
	tunnelMetadataSize = 10 << 20
)

// RunnerTunnelReply is the first line of a preview stream. BrowserState holds
// the upstream status and headers. The body follows as raw bytes.
type RunnerTunnelReply struct {
	State domain.BrowserState `json:"state"`
	Error string              `json:"error,omitempty"`
}

func ReadRunnerTunnelReply(r io.Reader) (RunnerTunnelReply, io.Reader, error) {
	decoder := json.NewDecoder(io.LimitReader(r, tunnelMetadataSize))
	var reply RunnerTunnelReply
	if err := decoder.Decode(&reply); err != nil {
		return reply, nil, err
	}
	body := io.MultiReader(decoder.Buffered(), r)
	var delimiter [1]byte
	if _, err := io.ReadFull(body, delimiter[:]); err != nil {
		return reply, nil, err
	}
	if delimiter[0] != '\n' {
		return reply, nil, errors.New("invalid runner preview response")
	}
	return reply, body, nil
}

// RunnerTunnelConn carries an HTTP/2 byte stream over an outbound Runner
// WebSocket, so the Runner can serve multiple HTTP requests on one connection
// without requiring a publicly reachable listener.
type RunnerTunnelConn struct {
	net.Conn
	ws            *websocket.Conn
	reader        io.Reader
	writeMu       sync.Mutex
	writeDeadline atomic.Pointer[time.Time]
	done          chan struct{}
	closeOnce     sync.Once
}

func NewRunnerTunnelConn(ws *websocket.Conn) *RunnerTunnelConn {
	ws.SetReadLimit(tunnelFrameSize)
	return &RunnerTunnelConn{Conn: ws.UnderlyingConn(), ws: ws, done: make(chan struct{})}
}

func (c *RunnerTunnelConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if c.reader == nil {
			kind, r, err := c.ws.NextReader()
			if err != nil {
				return 0, err
			}
			if kind != websocket.BinaryMessage {
				return 0, errors.New("runner preview tunnel requires binary frames")
			}
			c.reader = r
		}
		n, err := c.reader.Read(p)
		if err != io.EOF {
			return n, err
		}
		c.reader = nil
		if n != 0 {
			return n, nil
		}
	}
}

func (c *RunnerTunnelConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	written := 0
	for len(p) > 0 {
		if deadline := c.writeDeadline.Load(); deadline != nil {
			_ = c.ws.SetWriteDeadline(*deadline)
		}
		n := min(len(p), tunnelFrameSize)
		if err := c.ws.WriteMessage(websocket.BinaryMessage, p[:n]); err != nil {
			return written, err
		}
		p = p[n:]
		written += n
	}
	return written, nil
}

func (c *RunnerTunnelConn) SetDeadline(t time.Time) error {
	c.writeDeadline.Store(&t)
	return c.Conn.SetDeadline(t)
}

func (c *RunnerTunnelConn) SetWriteDeadline(t time.Time) error {
	c.writeDeadline.Store(&t)
	return c.Conn.SetWriteDeadline(t)
}

func (c *RunnerTunnelConn) Done() <-chan struct{} { return c.done }

func (c *RunnerTunnelConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.done)
		err = c.ws.Close()
	})
	return err
}
