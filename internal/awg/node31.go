package awg

import (
	"bufio"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"time"
)

// A node owns a dedicated namespace and a single amneziawg-go 3.1 daemon.
// The only routes it may install are validated, non-overlapping private LANs.
type node31 struct {
	uapi     func(string) (string, error)
	prefix   func(netip.Prefix, bool) error
	traffic  func(uint16) (uint16, uint64, uint64)
	reserved []netip.Prefix
	stop     func()
	failed   bool // serialized by Hub.mu
}

// Keep the Windows wg-quick and daemon UAPI spelling in one place. The
// protection key is independent of the server identity. S1..S4 must match
// with random trailers. Client junk packets are not enabled on the server.
func settings31(key []byte, profile bool) string {
	var b strings.Builder
	field := func(name, ipc, value string) {
		if profile {
			fmt.Fprintf(&b, "%s = %s\n", name, value)
		} else {
			fmt.Fprintf(&b, "%s=%s\n", ipc, value)
		}
	}
	if profile {
		b.WriteString("Jc = 4\nJmin = 8\nJmax = 80\n")
	} else {
		b.WriteString("jc=0\njmin=0\njmax=0\n")
	}
	for i := 1; i <= 4; i++ {
		field(fmt.Sprintf("S%d", i), fmt.Sprintf("s%d", i), "24")
	}
	for i := 1; i <= 4; i++ {
		field(fmt.Sprintf("H%d", i), fmt.Sprintf("h%d", i), fmt.Sprint(i))
	}
	if profile {
		field("HeaderProtectionKey", "", base64.StdEncoding.EncodeToString(key))
	} else {
		field("", "header_protection_key", hex.EncodeToString(key))
	}
	field("ContentPaddingAddition", "content_padding_addition", "0")
	field("RekeyAfterTime", "rekey_after_time", "100-120")
	field("RekeyTimeout", "rekey_timeout", "3-7")
	field("RejectAfterTime", "reject_after_time", "150-180")
	field("KeepaliveTimeout", "keepalive_timeout", "5-15")
	field("MaxHandshakeAttempts", "max_handshake_attempts", "15-20")
	if profile {
		b.WriteString("RandomTrailers = on\nDisableCookies = on\n")
	} else {
		b.WriteString("random_trailers=true\ndisable_cookies=true\n")
	}
	return b.String()
}

func (n *node31) preflight(nets []Network) error {
	for _, v := range nets {
		for _, p := range n.reserved {
			if p.Overlaps(v.Prefix) {
				return ErrConflict
			}
		}
	}
	return nil
}

func (n *node31) start(s state, port uint16) error {
	if err := n.preflight(s.Networks); err != nil {
		return err
	}
	cfg := fmt.Sprintf("private_key=%x\nlisten_port=%d\n", s.Private, port) + settings31(s.Protection, false)
	_, err := n.uapi(cfg)
	return err
}

// Remove old forwarding permissions before forgetting their peers. UAPI
// applies only changed peers, preserving other devices' current sessions.
func (n *node31) sync(before, after []Network, delta string) error {
	changed := make(map[netip.Prefix]int)
	for _, v := range before {
		changed[v.Prefix]--
	}
	for _, v := range after {
		changed[v.Prefix]++
	}
	for _, dir := range []int{-1, 1} {
		for p, d := range changed {
			if d == dir {
				if err := n.prefix(p, d > 0); err != nil {
					return ErrEngine
				}
			}
		}
	}
	if delta != "" {
		if _, err := n.uapi(delta); err != nil {
			return ErrEngine
		}
	}
	return nil
}

// The raw reply includes secrets. Never include it in errors, logs or RPC.
func exchange(socket, delta string) (string, error) {
	c, err := net.DialTimeout("unix", socket, 2*time.Second)
	if err != nil {
		return "", ErrEngine
	}
	defer c.Close()
	if c.SetDeadline(time.Now().Add(5*time.Second)) != nil {
		return "", ErrEngine
	}
	req := "get=1\n\n"
	if delta != "" {
		req = "set=1\n" + delta + "\n"
	}
	if _, err = io.WriteString(c, req); err != nil {
		return "", ErrEngine
	}
	scan := bufio.NewScanner(io.LimitReader(c, 32<<20))
	var out strings.Builder
	for scan.Scan() {
		line := scan.Text()
		if strings.HasPrefix(line, "errno=") {
			if line == "errno=0" && scan.Scan() && scan.Text() == "" {
				return out.String(), nil
			}
			break
		}
		switch k, _, _ := strings.Cut(line, "="); k {
		case "public_key", "last_handshake_time_sec", "listen_port", "allowed_ip":
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
	return "", ErrEngine
}
