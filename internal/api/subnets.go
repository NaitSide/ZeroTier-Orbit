package api

import (
	"encoding/binary"
	"errors"
	"net/http"
	"net/netip"

	"github.com/antonio-damaso/ztpanel/internal/awg"
)

var (
	errSubnet    = errors.New("Choose a private IPv4 subnet from /16 to /30.")
	errOverlap   = errors.New("This range overlaps another network. Choose a different subnet.")
	errInventory = errors.New("Could not check the controller's address ranges.")
)

type span struct{ first, last uint32 }

func ipNumber(a netip.Addr) uint32 {
	b := a.As4()
	return binary.BigEndian.Uint32(b[:])
}

func ipText(n uint32) string {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], n)
	return netip.AddrFrom4(b).String()
}

func prefixSpan(p netip.Prefix) span {
	start := ipNumber(p.Masked().Addr())
	return span{start, start | (^uint32(0) >> p.Bits())}
}

// Only directly attached IPv4 routes and allocation pools claim addresses.
// A default route or a routed office LAN is not an allocation.
func claimed(fields map[string]any) ([]span, error) {
	var out []span
	for _, key := range []string{"routes", "ipAssignmentPools"} {
		if fields[key] == nil {
			continue
		}
		rows, ok := fields[key].([]any)
		if !ok {
			return nil, errSubnet
		}
		for _, item := range rows {
			row, ok := item.(map[string]any)
			if !ok {
				return nil, errSubnet
			}
			if key == "routes" {
				if row["via"] != nil && row["via"] != "" && row["via"] != "0.0.0.0" {
					if _, err := netip.ParseAddr(toString(row["via"])); err != nil {
						return nil, errSubnet
					}
					continue
				}
				p, err := netip.ParsePrefix(toString(row["target"]))
				if err != nil {
					return nil, errSubnet
				}
				if p.Addr().Is4() && p.Bits() > 0 {
					out = append(out, prefixSpan(p))
				}
			} else {
				a, e := netip.ParseAddr(toString(row["ipRangeStart"]))
				b, f := netip.ParseAddr(toString(row["ipRangeEnd"]))
				if e != nil || f != nil || a.BitLen() != b.BitLen() || b.Less(a) {
					return nil, errSubnet
				}
				if a.Is4() {
					out = append(out, span{ipNumber(a), ipNumber(b)})
				}
			}
		}
	}
	return out, nil
}

func (s *Server) occupied(except string) ([]span, error) {
	ids, err := s.ztIDs()
	if err != nil {
		return nil, errInventory
	}
	var used []span
	if s.awg != nil {
		ep := ipNumber(s.awg.Address())
		used = append(used, span{ep, ep})
		nets, err := s.awg.Inventory()
		if err != nil {
			return nil, errInventory
		}
		for _, n := range nets {
			used = append(used, prefixSpan(n.Prefix))
		}
	}
	for _, id := range ids {
		if id == except {
			continue
		}
		n, err := s.zt.GetNetwork(id)
		if err != nil {
			return nil, errInventory
		}
		ranges, err := claimed(n)
		if err != nil {
			return nil, errInventory
		}
		used = append(used, ranges...)
	}
	return used, nil
}

func (a span) overlaps(used []span) bool {
	for _, b := range used {
		if a.first <= b.last && b.first <= a.last {
			return true
		}
	}
	return false
}

func (s *Server) checkNetworkUpdate(id string, fields map[string]any) error {
	if _, ok := fields["engine"]; ok {
		return errEngine
	}
	requested, err := claimed(fields)
	if err != nil || len(requested) == 0 {
		return err
	}
	used, err := s.occupied(id)
	if err != nil {
		return err
	}
	for _, r := range requested {
		if r.overlaps(used) {
			return errOverlap
		}
	}
	return nil
}

func suggest(used []span) string {
	for i := 0; i < 65536; i++ {
		base := uint32(10<<24 | ((77+i)%65536)<<8)
		if !(span{base, base + 255}).overlaps(used) {
			return ipText(base) + "/24"
		}
	}
	return ""
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	used, err := s.occupied("")
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"subnet": suggest(used)})
}

// The caller holds networkMu from the inventory read through controller commit.
func (s *Server) createNetwork(name, cidr string) (map[string]any, error) {
	return s.createWithEngine(name, cidr, "zerotier")
}

var errEngine = errors.New("Network engine is not enabled.")

func (s *Server) createWithEngine(name, cidr, engine string) (map[string]any, error) {
	if engine == "" {
		engine = "zerotier"
	}
	if !(engine == "zerotier" && s.zt != nil || engine == "amneziawg" && s.awg != nil) {
		return nil, errEngine
	}
	used, err := s.occupied("")
	if err != nil {
		return nil, err
	}
	if cidr == "" {
		cidr = suggest(used)
	}
	p, err := netip.ParsePrefix(cidr)
	if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() < 16 || p.Bits() > 30 || p != p.Masked() {
		return nil, errSubnet
	}
	pool := prefixSpan(p)
	if pool.overlaps(used) {
		return nil, errOverlap
	}
	if engine == "amneziawg" {
		n, err := s.awg.Create(name, p)
		if err != nil {
			return nil, err
		}
		return awgSummary(n), nil
	}
	return s.zt.CreateConfiguredNetwork(map[string]any{
		"name": name, "private": true, "enableBroadcast": true,
		"routes":            []map[string]any{{"target": cidr, "via": nil}},
		"ipAssignmentPools": []map[string]string{{"ipRangeStart": ipText(pool.first + 2), "ipRangeEnd": ipText(pool.last - 1)}},
		"v4AssignMode":      map[string]bool{"zt": true},
	})
}

func networkError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	switch err {
	case awg.ErrMissing:
		status = 404
	case errOverlap, awg.ErrConflict:
		status = http.StatusConflict
	case errSubnet, awg.ErrInvalid, errEngine:
		status = http.StatusBadRequest
	}
	writeError(w, status, err.Error())
}
