// Package awg operates an AmneziaWG hub entirely in userspace.
package awg

import (
	"encoding/binary"
	"net/netip"
	"os"
	"sync/atomic"

	"github.com/amnezia-vpn/amneziawg-go/tun"
)

// One transport per process. The library validates each source against its
// authenticated peer's /32. Only forward to a registered address in the same
// Orbit network, and only if at least one endpoint is a monitoring station.
type route struct {
	network string
	monitor bool
}
type policy map[netip.Addr]route

type relay struct {
	routes atomic.Pointer[policy]
	queue  chan []byte
	done   chan struct{}
	events chan tun.Event
}

func newRelay() *relay {
	return &relay{queue: make(chan []byte, 256), done: make(chan struct{}), events: make(chan tun.Event)}
}

func (r *relay) File() *os.File           { return nil }
func (r *relay) Name() (string, error)    { return "orbit", nil }
func (r *relay) MTU() (int, error)        { return 1380, nil }
func (r *relay) BatchSize() int           { return 1 }
func (r *relay) Events() <-chan tun.Event { return r.events }
func (r *relay) Close() error             { close(r.done); close(r.events); return nil }

func (r *relay) allowed(p []byte) bool {
	table := r.routes.Load()
	if table == nil || len(p) < 20 || p[0] != 0x45 || int(binary.BigEndian.Uint16(p[2:4])) != len(p) {
		return false
	}
	src := netip.AddrFrom4([4]byte(p[12:16]))
	dst := netip.AddrFrom4([4]byte(p[16:20]))
	a, ok := (*table)[src]
	b, found := (*table)[dst]
	return ok && found && src != dst && a.network == b.network && (a.monitor || b.monitor)
}

func (r *relay) Write(bufs [][]byte, offset int) (int, error) {
	for _, buf := range bufs {
		p := buf[offset:]
		if !r.allowed(p) {
			continue
		}
		select {
		case r.queue <- append([]byte(nil), p...):
		default: // Never block the device's receive loop on its own send queue.
		}
	}
	return len(bufs), nil
}

func (r *relay) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	for {
		select {
		case <-r.done:
			return 0, os.ErrClosed
		case p := <-r.queue:
			if !r.allowed(p) || len(bufs[0])-offset < len(p) {
				continue
			}
			sizes[0] = copy(bufs[0][offset:], p)
			return 1, nil
		}
	}
}
