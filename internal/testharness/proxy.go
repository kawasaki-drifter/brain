package testharness

import (
	"io"
	"net"
	"sync/atomic"
)

// ByteCountingProxy is the "byte-counting local proxy" G-OBS-5 asks for (phase-2 brief: "no
// packet capture: no sudo"). It is a transparent TCP relay — it does not terminate TLS, so the
// real TLS handshake and certificate validation still happen end-to-end between brain's TAK door
// and the upstream server; the proxy only counts bytes crossing it in each direction.
type ByteCountingProxy struct {
	ln       net.Listener
	upstream string

	ClientToServer atomic.Int64
	ServerToClient atomic.Int64
}

func StartByteCountingProxy(upstream string) (*ByteCountingProxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &ByteCountingProxy{ln: ln, upstream: upstream}
	go p.acceptLoop()
	return p, nil
}

func (p *ByteCountingProxy) Addr() string { return p.ln.Addr().String() }
func (p *ByteCountingProxy) Close() error { return p.ln.Close() }

func (p *ByteCountingProxy) acceptLoop() {
	for {
		down, err := p.ln.Accept()
		if err != nil {
			return
		}
		go p.relay(down)
	}
}

func (p *ByteCountingProxy) relay(down net.Conn) {
	up, err := net.Dial("tcp", p.upstream)
	if err != nil {
		down.Close()
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		n, _ := io.Copy(countWriter{up, &p.ClientToServer}, down)
		_ = n
		done <- struct{}{}
	}()
	go func() {
		n, _ := io.Copy(countWriter{down, &p.ServerToClient}, up)
		_ = n
		done <- struct{}{}
	}()
	<-done
	down.Close()
	up.Close()
	<-done
}

type countWriter struct {
	w   io.Writer
	ctr *atomic.Int64
}

func (c countWriter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.ctr.Add(int64(n))
	return n, err
}
