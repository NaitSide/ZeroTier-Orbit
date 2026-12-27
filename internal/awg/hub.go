package awg

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/amnezia-vpn/amneziawg-go/conn"
	"github.com/amnezia-vpn/amneziawg-go/device"
)

var (
	ErrMissing  = errors.New("Network or device not found.")
	ErrInvalid  = errors.New("Check the name and the device IPv4 address.")
	ErrConflict = errors.New("This address is already assigned.")
	ErrStorage  = errors.New("Cannot save AmneziaWG settings.")
	ErrEngine   = errors.New("AmneziaWG is unavailable.")
	idPattern   = regexp.MustCompile("^awg-[0-9a-f]{16}$")
	peerPattern = regexp.MustCompile("^[0-9a-f]{16}$")
)

func ValidID(id string) bool { return idPattern.MatchString(id) }

type Peer struct {
	ID, Name, Public string
	IP               netip.Addr
	Monitor          bool
}
type Network struct {
	ID, Name string
	Prefix   netip.Prefix
	Peers    []Peer
}
type state struct {
	Private    []byte
	Headers    [4]uint32
	Networks   []Network
	Protection []byte `json:",omitempty"` // 3.1 only, never sent in inventory
}
type Hub struct {
	mu       sync.Mutex
	path     string
	endpoint netip.AddrPort
	state    state
	dev      *device.Device
	relay    *relay
	bind     *countingBind
	node     *node31
}

func randomID() string { var b [8]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

func newKey() (*ecdh.PrivateKey, error) {
	return ecdh.X25519().GenerateKey(rand.Reader)
}

func validName(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= 160 && !strings.ContainsAny(s, "\r\n\x00")
}

func validIP(prefix netip.Prefix, ip netip.Addr) bool {
	if !prefix.Contains(ip) || ip == prefix.Addr() {
		return false
	}
	b := ip.As4()
	for bit := prefix.Bits(); bit < 32; bit++ {
		if b[bit/8]&(128>>(bit%8)) == 0 {
			return true
		}
	}
	return false // broadcast
}

func validPrefix(p netip.Prefix) bool {
	return p.Addr().Is4() && p.Addr().IsPrivate() && p.Bits() >= 16 && p.Bits() <= 30 && p == p.Masked()
}

func (s state) validate() error {
	if len(s.Private) != 32 || [32]byte(s.Private) == [32]byte{} || s.Networks == nil {
		return ErrStorage
	}
	if s.Protection != nil {
		if len(s.Protection) != 32 || [32]byte(s.Protection) == [32]byte{} {
			return ErrStorage
		}
	} else {
		for i, v := range s.Headers {
			if v <= 4 || slices.Contains(s.Headers[:i], v) {
				return ErrStorage
			}
		}
	}
	seen := map[string]bool{}
	for i, n := range s.Networks {
		if !ValidID(n.ID) || seen[n.ID] || !validPrefix(n.Prefix) || !validName(n.Name) {
			return ErrStorage
		}
		seen[n.ID] = true
		for _, prev := range s.Networks[:i] {
			if prev.Prefix.Overlaps(n.Prefix) {
				return ErrConflict
			}
		}
		for _, p := range n.Peers {
			key, err := hex.DecodeString(p.Public)
			if err != nil || len(key) != 32 || p.Public != hex.EncodeToString(key) || !validIP(n.Prefix, p.IP) || !peerPattern.MatchString(p.ID) || !validName(p.Name) {
				return ErrInvalid
			}
			for _, id := range []string{p.ID, p.Public, p.IP.String()} {
				if seen[id] {
					return ErrConflict
				}
				seen[id] = true
			}
		}
	}
	return nil
}

// Open uses a numeric address for exported profiles. The listener binds the
// given UDP port on the server, including when it sits behind 1:1 NAT.
func Open(path string, endpoint netip.AddrPort) (*Hub, error) {
	return open(path, endpoint, nil)
}

func open(path string, endpoint netip.AddrPort, node *node31) (*Hub, error) {
	if !endpoint.Addr().Is4() || endpoint.Addr().IsUnspecified() || endpoint.Addr().IsMulticast() || endpoint.Port() < 1024 {
		return nil, ErrInvalid
	}
	h := &Hub{path: path, endpoint: endpoint, node: node}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		k, err := newKey()
		if err != nil {
			return nil, err
		}
		h.state = state{Private: k.Bytes(), Networks: []Network{}}
		if node != nil {
			h.state.Protection = make([]byte, 32)
			rand.Read(h.state.Protection)
			if save(path, h.state) != nil {
				return nil, ErrStorage
			}
			break
		}
		// Disjoint ranges keep all four packet types unique.
		for i := range h.state.Headers {
			var v [4]byte
			rand.Read(v[:])
			h.state.Headers[i] = (binary.BigEndian.Uint32(v[:]) & 0x1fffffff) | uint32(i)<<29 | 16
		}
	case err != nil:
		return nil, err
	default:
		if json.Unmarshal(data, &h.state) != nil || h.state.validate() != nil || (node != nil) != (h.state.Protection != nil) {
			return nil, ErrStorage
		}
	}
	for _, n := range h.state.Networks {
		if n.Prefix.Contains(endpoint.Addr()) {
			return nil, ErrConflict
		}
	}
	if node != nil {
		if err := node.start(h.state, endpoint.Port()); err != nil {
			return nil, err
		}
		if err := h.syncPeers(state{}, h.state); err != nil {
			return nil, err
		}
		return h, nil
	}
	h.relay = newRelay()
	h.bind = &countingBind{Bind: conn.NewDefaultBind()}
	h.dev = device.NewDevice(h.relay, h.bind, device.NewLogger(device.LogLevelSilent, ""))
	config := fmt.Sprintf("private_key=%x\nlisten_port=%d\n", h.state.Private, endpoint.Port()) + settings(h.state.Headers, false)
	if h.dev.IpcSet(config) != nil || h.syncPeers(state{}, h.state) != nil || h.dev.Up() != nil {
		h.Close()
		return nil, ErrEngine
	}
	return h, nil
}

func (h *Hub) Address() netip.Addr { return h.endpoint.Addr() }

func (h *Hub) Close() {
	if h.dev != nil {
		h.dev.Close()
	}
}

// One source of truth for both the library UAPI and the Windows profile.
func settings(headers [4]uint32, profile bool) string {
	var b strings.Builder
	for i, v := range []uint32{4, 8, 80, 40, 60, headers[0], headers[1], headers[2], headers[3]} {
		key := []string{"Jc", "Jmin", "Jmax", "S1", "S2", "H1", "H2", "H3", "H4"}[i]
		if profile {
			fmt.Fprintf(&b, "%s = %d\n", key, v)
		} else {
			fmt.Fprintf(&b, "%s=%d\n", strings.ToLower(key), v)
		}
	}
	return b.String()
}

func (h *Hub) syncPeers(old, next state) error {
	table := make(policy)
	before, after := map[string]bool{}, map[string]bool{}
	for _, n := range old.Networks {
		for _, p := range n.Peers {
			before[p.Public] = true
		}
	}
	var cfg strings.Builder
	for _, n := range next.Networks {
		for _, p := range n.Peers {
			after[p.Public] = true
			table[p.IP] = n.ID
			if !before[p.Public] {
				fmt.Fprintf(&cfg, "public_key=%s\nallowed_ip=%s/32\n", p.Public, p.IP)
			}
		}
	}
	for k := range before {
		if !after[k] {
			fmt.Fprintf(&cfg, "public_key=%s\nremove=true\n", k)
		}
	}
	if h.node != nil {
		return h.node.sync(old.Networks, next.Networks, cfg.String())
	}
	if cfg.Len() > 0 {
		h.relay.routes.Store(nil)
		if h.dev.IpcSet(cfg.String()) != nil {
			return ErrEngine
		}
	}
	h.relay.routes.Store(&table)
	return nil
}

func save(path string, s state) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".awg-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Changes are serialized. Commit durable state before granting access.
// An unexpected UAPI failure leaves forwarding disabled until restart.
func (h *Hub) commit(networks []Network) error {
	next := h.state
	next.Networks = networks
	if h.node == nil {
		select {
		case <-h.dev.Wait():
			return ErrEngine
		default:
		}
	} else {
		if h.node.failed {
			return ErrEngine
		}
		if err := h.node.preflight(networks); err != nil {
			return err
		}
	}
	if err := next.validate(); err != nil {
		return err
	}
	if save(h.path, next) != nil {
		return ErrStorage
	}
	err := h.syncPeers(h.state, next)
	if err != nil {
		if h.node != nil {
			h.node.failed = true
			h.node.stop()
			// A failed add has no usable one-time profile. Don't reserve
			// that address on restart. Never restore revoked credentials.
			if added(h.state.Networks, next.Networks) {
				if save(h.path, h.state) != nil {
					return ErrStorage
				}
				return err
			}
		} else {
			h.dev.Close()
		}
	}
	h.state = next
	return err
}

// Each inventory transaction changes at most one network or one peer.
func added(old, next []Network) bool {
	if len(next) != len(old) {
		return len(next) > len(old)
	}
	for i, n := range next {
		if len(n.Peers) > len(old[i].Peers) {
			return true
		}
	}
	return false
}

func (h *Hub) Networks() []Network {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := slices.Clone(h.state.Networks)
	for i := range out {
		out[i].Peers = slices.Clone(out[i].Peers)
	}
	return out
}

func (h *Hub) Inventory() ([]Network, error) { return h.Networks(), nil }

func (h *Hub) Create(name string, p netip.Prefix) (Network, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := Network{ID: "awg-" + randomID(), Name: strings.TrimSpace(name), Prefix: p}
	if !validPrefix(p) || !validName(name) || p.Contains(h.Address()) {
		return Network{}, ErrInvalid
	}
	if err := h.commit(append(slices.Clone(h.state.Networks), n)); err != nil {
		return Network{}, err
	}
	return n, nil
}

func (h *Hub) change(id string, fn func(*Network) error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	nets := slices.Clone(h.state.Networks)
	for i := range nets {
		if nets[i].ID != id {
			continue
		}
		if fn == nil {
			return h.commit(slices.Delete(nets, i, i+1))
		}
		nets[i].Peers = slices.Clone(nets[i].Peers)
		if err := fn(&nets[i]); err != nil {
			return err
		}
		return h.commit(nets)
	}
	return ErrMissing
}

func (h *Hub) Delete(id string) error { return h.change(id, nil) }
func (h *Hub) Rename(id, name string) error {
	if !validName(name) {
		return ErrInvalid
	}
	return h.change(id, func(n *Network) error { n.Name = strings.TrimSpace(name); return nil })
}
func (h *Hub) Revoke(id, peerID string) error {
	return h.change(id, func(n *Network) error {
		for i, p := range n.Peers {
			if p.ID == peerID {
				n.Peers = slices.Delete(n.Peers, i, i+1)
				return nil
			}
		}
		return ErrMissing
	})
}

// The client private key only goes into this one response. Reissue by
// revoking the old device and enrolling it again with the same address.
func (h *Hub) Enroll(id, name, ip string, monitor bool) (Peer, string, error) {
	var peer Peer
	var profile string
	err := h.change(id, func(n *Network) error {
		addr, err := netip.ParseAddr(ip)
		if err != nil || !validName(name) || !validIP(n.Prefix, addr) {
			return ErrInvalid
		}
		client, err := newKey()
		if err != nil {
			return ErrEngine
		}
		server, err := ecdh.X25519().NewPrivateKey(h.state.Private)
		if err != nil {
			return ErrEngine
		}
		peer = Peer{randomID(), strings.TrimSpace(name), hex.EncodeToString(client.PublicKey().Bytes()), addr, monitor}
		n.Peers = append(n.Peers, peer)
		encode := base64.StdEncoding.EncodeToString
		params := settings(h.state.Headers, true)
		if h.node != nil {
			params = settings31(h.state.Protection, true)
		}
		profile = fmt.Sprintf("[Interface]\nPrivateKey = %s\nAddress = %s/32\nMTU = 1380\n%s\n[Peer]\nPublicKey = %s\nEndpoint = %s\nAllowedIPs = %s\nPersistentKeepalive = 25\n",
			encode(client.Bytes()), addr, params, encode(server.PublicKey().Bytes()), h.endpoint, n.Prefix)
		return nil
	})
	if err != nil {
		return Peer{}, "", err
	}
	return peer, profile, nil
}

// Read only handshake timestamps. Raw UAPI output contains secret keys.
func (h *Hub) Handshakes() (map[string]int64, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.node != nil {
		raw, err := h.node.uapi("")
		if err != nil {
			return nil, ErrEngine
		}
		return parseHandshakes(raw)
	}
	select {
	case <-h.dev.Wait():
		return nil, ErrEngine
	default:
	}
	raw, err := h.dev.IpcGet()
	if err != nil {
		return nil, ErrEngine
	}
	return parseHandshakes(raw)
}

func parseHandshakes(raw string) (map[string]int64, error) {
	out := map[string]int64{}
	var current string
	for line := range strings.SplitSeq(raw, "\n") {
		key, v, _ := strings.Cut(line, "=")
		switch key {
		case "public_key":
			current = v
		case "last_handshake_time_sec":
			stamp, e := strconv.ParseInt(v, 10, 64)
			if e != nil {
				return nil, ErrEngine
			}
			out[current] = stamp
		}
	}
	return out, nil
}
