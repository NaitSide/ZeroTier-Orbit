package awg

import (
	"sync/atomic"

	"github.com/amnezia-vpn/amneziawg-go/conn"
)

// Counts all datagrams at the shared UDP socket, including unauthenticated
// traffic. Never use these counters to infer the status of an individual peer.
type countingBind struct {
	conn.Bind
	received atomic.Uint64
	sent     atomic.Uint64
}

func (b *countingBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	fns, bound, err := b.Bind.Open(port)
	for i, receive := range fns {
		fns[i] = func(packets [][]byte, sizes []int, endpoints []conn.Endpoint) (int, error) {
			n, err := receive(packets, sizes, endpoints)
			if n > 0 {
				b.received.Add(uint64(n))
			}
			return n, err
		}
	}
	return fns, bound, err
}

func (b *countingBind) Send(bufs [][]byte, ep conn.Endpoint) error {
	if err := b.Bind.Send(bufs, ep); err != nil {
		return err
	}
	b.sent.Add(uint64(len(bufs)))
	return nil
}

func (h *Hub) Traffic() (uint16, uint64, uint64) {
	if h.node != nil {
		return h.node.traffic(h.endpoint.Port())
	}
	return h.endpoint.Port(), h.bind.received.Load(), h.bind.sent.Load()
}
