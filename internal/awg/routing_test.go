package awg

import (
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
)

func TestLANRule(t *testing.T) {
	var calls []string
	apply := routeInstaller(func(tool string, args ...string) error {
		calls = append(calls, tool+" "+strings.Join(args, " "))
		return nil
	})
	for _, p := range []string{"0.0.0.0/0", "10.0.0.0/8", "192.0.2.0/24", "10.77.0.1/24"} {
		if apply(netip.MustParsePrefix(p), true) != ErrInvalid {
			t.Fatal("unexpected route")
		}
	}
	p := netip.MustParsePrefix("10.77.0.0/24")
	if apply(p, true) != nil || apply(p, false) != nil {
		t.Fatal("route transaction")
	}
	expected := []string{
		"ip -4 route add 10.77.0.0/24 dev awg0",
		"iptables -I FORWARD -i awg0 -o awg0 -s 10.77.0.0/24 -d 10.77.0.0/24 -j ACCEPT",
		"iptables -D FORWARD -i awg0 -o awg0 -s 10.77.0.0/24 -d 10.77.0.0/24 -j ACCEPT",
		"ip -4 route del 10.77.0.0/24 dev awg0",
	}
	if strings.Join(calls, "\n") != strings.Join(expected, "\n") {
		t.Fatal(calls)
	}
	if port, rx, tx := parseUDP(51820, "Udp: InDatagrams NoPorts InErrors OutDatagrams\nUdp: 77 5 1 32\n"); port != 51820 || rx != 77 || tx != 32 {
		t.Fatal("UDP stats")
	}
}

func TestNodeFailureRecovery(t *testing.T) {
	ep := endpoint(t)
	file := filepath.Join(t.TempDir(), "state")
	fail, stopped := false, false
	start := func() *Hub {
		n := &node31{stop: func() { stopped = true }, uapi: func(string) (string, error) {
			if fail {
				return "", ErrEngine
			}
			return "", nil
		}, prefix: func(netip.Prefix, bool) error { return nil }}
		h, err := open(file, ep, n)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	h := start()
	netw, err := h.Create("lan", netip.MustParsePrefix("10.77.0.0/24"))
	if err != nil {
		t.Fatal(err)
	}
	fail = true
	if _, profile, err := h.Enroll(netw.ID, "one", "10.77.0.1", false); err != ErrEngine || profile != "" || !stopped {
		t.Fatal("failed grant")
	}
	if err = h.Rename(netw.ID, "next"); err != ErrEngine {
		t.Fatal("unhealthy node accepted a write")
	}
	fail, stopped = false, false
	h = start()
	p, _, err := h.Enroll(netw.ID, "one", "10.77.0.1", false)
	if err != nil {
		t.Fatal("failed add blocked retry", err)
	}
	fail = true
	if h.Revoke(netw.ID, p.ID) != ErrEngine || !stopped {
		t.Fatal("revocation failure ignored")
	}
	fail = false
	if len(start().Networks()[0].Peers) != 0 {
		t.Fatal("restart restored revoked peer")
	}
}
