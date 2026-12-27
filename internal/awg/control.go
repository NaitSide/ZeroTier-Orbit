package awg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"
)

// Controller is the panel's complete authority over a node. In particular it
// cannot supply routes, shell commands, UAPI requests or server private keys.
type Controller interface {
	Address() netip.Addr
	Inventory() ([]Network, error)
	Create(string, netip.Prefix) (Network, error)
	Rename(string, string) error
	Delete(string) error
	Enroll(string, string, string, bool) (Peer, string, error)
	Revoke(string, string) error
	Handshakes() (map[string]int64, error)
	Traffic() (uint16, uint64, uint64)
}

type command struct {
	Endpoint                     netip.AddrPort
	Action, ID, Name, IP, PeerID string
	Prefix                       netip.Prefix
}

type result struct {
	Error    string           `json:",omitempty"`
	Networks []Network        `json:",omitempty"`
	Network  *Network         `json:",omitempty"`
	Peer     *Peer            `json:",omitempty"`
	Profile  string           `json:",omitempty"`
	Times    map[string]int64 `json:",omitempty"`
	RX, TX   uint64
}

var knownErrors = []error{ErrInvalid, ErrMissing, ErrConflict, ErrStorage, ErrEngine}

func (h *Hub) execute(req command) (res result, err error) {
	if req.Endpoint != h.endpoint {
		return res, ErrEngine
	}
	switch req.Action {
	case "inventory":
		res.Networks = h.Networks()
	case "add":
		var n Network
		n, err = h.Create(req.Name, req.Prefix)
		res.Network = &n
	case "rename":
		err = h.Rename(req.ID, req.Name)
	case "delete":
		err = h.Delete(req.ID)
	case "enroll":
		var p Peer
		p, res.Profile, err = h.Enroll(req.ID, req.Name, req.IP, false)
		res.Peer = &p
	case "revoke":
		err = h.Revoke(req.ID, req.PeerID)
	case "handshakes":
		res.Times, err = h.Handshakes()
	case "traffic":
		_, res.RX, res.TX = h.Traffic()
	default:
		err = ErrInvalid
	}
	return
}

// ServeControl must only be served on the private, permission-restricted
// Unix socket shared by the two containers. The daemon's UAPI is not mounted.
func (h *Hub) ServeControl(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	var req command
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	dec.DisallowUnknownFields()
	if r.Method != "POST" || r.URL.Path != "/v1" || dec.Decode(&req) != nil || dec.Decode(&struct{}{}) != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	res, err := h.execute(req)
	if err != nil {
		res = result{Error: ErrEngine.Error()}
		for _, e := range knownErrors {
			if errors.Is(err, e) {
				res.Error = e.Error()
				break
			}
		}
	}
	_ = json.NewEncoder(w).Encode(res)
}

type Remote struct {
	endpoint netip.AddrPort
	client   *http.Client
}

func Connect(socket string, ep netip.AddrPort) *Remote {
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", socket)
	}, DisableKeepAlives: true}
	return &Remote{endpoint: ep, client: &http.Client{Transport: tr, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Remote) call(req command) (result, error) {
	req.Endpoint = c.endpoint
	b, err := json.Marshal(req)
	if err != nil {
		return result{}, ErrInvalid
	}
	resp, err := c.client.Post("http://orbit-awg/v1", "application/json", bytes.NewReader(b))
	if err != nil {
		return result{}, ErrEngine
	}
	defer resp.Body.Close()
	var res result
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&res) != nil {
		return result{}, ErrEngine
	}
	if res.Error != "" {
		for _, e := range knownErrors {
			if res.Error == e.Error() {
				return result{}, e
			}
		}
		return result{}, ErrEngine
	}
	return res, nil
}
func (c *Remote) Address() netip.Addr { return c.endpoint.Addr() }
func (c *Remote) Inventory() ([]Network, error) {
	res, err := c.call(command{Action: "inventory"})
	return res.Networks, err
}
func (c *Remote) Create(name string, p netip.Prefix) (Network, error) {
	res, err := c.call(command{Action: "add", Name: name, Prefix: p})
	if err != nil {
		return Network{}, err
	}
	if res.Network == nil || !ValidID(res.Network.ID) {
		return Network{}, ErrEngine
	}
	return *res.Network, nil
}
func (c *Remote) Rename(id, name string) error {
	_, err := c.call(command{Action: "rename", ID: id, Name: name})
	return err
}
func (c *Remote) Delete(id string) error {
	_, err := c.call(command{Action: "delete", ID: id})
	return err
}
func (c *Remote) Enroll(id, name, ip string, _ bool) (Peer, string, error) {
	res, err := c.call(command{Action: "enroll", ID: id, Name: name, IP: ip})
	if err != nil {
		return Peer{}, "", err
	}
	if res.Peer == nil || !peerPattern.MatchString(res.Peer.ID) || res.Profile == "" {
		return Peer{}, "", ErrEngine
	}
	return *res.Peer, res.Profile, nil
}
func (c *Remote) Revoke(id, peerID string) error {
	_, err := c.call(command{Action: "revoke", ID: id, PeerID: peerID})
	return err
}
func (c *Remote) Handshakes() (map[string]int64, error) {
	res, err := c.call(command{Action: "handshakes"})
	return res.Times, err
}
func (c *Remote) Traffic() (uint16, uint64, uint64) {
	res, err := c.call(command{Action: "traffic"})
	if err != nil {
		return 0, 0, 0
	}
	return c.endpoint.Port(), res.RX, res.TX
}
