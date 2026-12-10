package testharness

import (
	"io"
	"net"
	"sync"
)

// RTSPRecordingProxy is ByteCountingProxy's sibling for the phase-4 round-2 live half of G-VID-3:
// a transparent TCP relay that RECORDS every byte the client sends toward the server, instead of
// only counting them, so a gate test can parse what RTSP methods actually crossed the wire — the
// live check scripts/gate-prd3.sh and TestGateVID3_FFmpegArgsNeverPublish cannot give, since both
// only ever inspect argv/source text, never a real session (REVIEW.md finding 3, mutant D7).
type RTSPRecordingProxy struct {
	ln       net.Listener
	upstream string

	mu        sync.Mutex
	clientOut []byte // every byte received FROM the client, in order, across every connection relayed
}

// StartRTSPRecordingProxy listens on 127.0.0.1:0 and relays every accepted connection to upstream
// ("host:port"), recording the client->server direction.
func StartRTSPRecordingProxy(upstream string) (*RTSPRecordingProxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &RTSPRecordingProxy{ln: ln, upstream: upstream}
	go p.acceptLoop()
	return p, nil
}

func (p *RTSPRecordingProxy) Addr() string { return p.ln.Addr().String() }
func (p *RTSPRecordingProxy) Close() error { return p.ln.Close() }

// ClientBytes returns a snapshot copy of every byte recorded in the client->server direction so
// far, across every connection this proxy has relayed (an RTSP client reconnecting mid-session is
// rare but not impossible; concatenating is the honest "everything the client ever sent").
func (p *RTSPRecordingProxy) ClientBytes() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]byte(nil), p.clientOut...)
}

func (p *RTSPRecordingProxy) acceptLoop() {
	for {
		down, err := p.ln.Accept()
		if err != nil {
			return
		}
		go p.relay(down)
	}
}

func (p *RTSPRecordingProxy) relay(down net.Conn) {
	up, err := net.Dial("tcp", p.upstream)
	if err != nil {
		down.Close()
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		io.Copy(recordWriter{up, p}, down)
		done <- struct{}{}
	}()
	go func() {
		io.Copy(down, up)
		done <- struct{}{}
	}()
	<-done
	down.Close()
	up.Close()
	<-done
}

// recordWriter forwards every byte to w (the upstream connection) AND appends a copy to the
// proxy's own clientOut — the recording happens on the write side, so a short read never loses
// bytes between "read from client" and "recorded", the same ordering ByteCountingProxy's
// countWriter already relies on.
type recordWriter struct {
	w io.Writer
	p *RTSPRecordingProxy
}

func (r recordWriter) Write(b []byte) (int, error) {
	n, err := r.w.Write(b)
	if n > 0 {
		r.p.mu.Lock()
		r.p.clientOut = append(r.p.clientOut, b[:n]...)
		r.p.mu.Unlock()
	}
	return n, err
}
