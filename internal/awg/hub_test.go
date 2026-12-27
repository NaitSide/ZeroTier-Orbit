package awg

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/conn"
	"github.com/amnezia-vpn/amneziawg-go/device"
	"github.com/amnezia-vpn/amneziawg-go/tun/tuntest"
)

func endpoint(t *testing.T) netip.AddrPort {
	t.Helper()
	l, e := net.ListenPacket("udp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	return netip.MustParseAddrPort(l.LocalAddr().String())
}

func TestInventory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	ep := endpoint(t)
	h, err := Open(path, ep)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { h.Close() }()
	n, err := h.Create("test", netip.MustParsePrefix("10.77.0.0/24"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ip := range []string{"10.77.0.0", "10.77.0.255", "10.77.1.1", "bad", "::1"} {
		if _, _, err = h.Enroll(n.ID, "bad", ip, false); err != ErrInvalid {
			t.Fatal(ip, err)
		}
	}
	for i := 1; i <= 13; i++ {
		ip := fmt.Sprintf("10.77.0.%d", i)
		_, cfg, e := h.Enroll(n.ID, "PC", ip, false)
		if e != nil || !strings.Contains(cfg, "Address = "+ip+"/32") || !strings.Contains(cfg, "AllowedIPs = 10.77.0.0/24") || strings.Contains(cfg, "0.0.0.0/0") {
			t.Fatal("bad profile", e)
		}
		raw, _ := os.ReadFile(path)
		if bytes.Contains(raw, []byte(strings.Split(strings.Split(cfg, "PrivateKey = ")[1], "\n")[0])) {
			t.Fatal("persisted client secret")
		}
	}
	if _, _, err = h.Enroll(n.ID, "PC", "10.77.0.1", false); err != ErrConflict {
		t.Fatal(err)
	}
	if _, err = h.Create("overlap", netip.MustParsePrefix("10.77.0.0/25")); err != ErrConflict {
		t.Fatal(err)
	}
	h.Close()
	restored, e := Open(path, ep)
	if e != nil {
		t.Fatal(e)
	}
	h = restored
	active, e := h.Handshakes()
	if e != nil || len(active) != 13 {
		t.Fatal(e, len(active))
	}
	if err = h.Delete(n.ID); err != nil {
		t.Fatal(err)
	}
	active, e = h.Handshakes()
	if e != nil || len(active) != 0 {
		t.Fatal("residual peers")
	}
}

func TestIsolation(t *testing.T) {
	r := newRelay()
	ip := netip.MustParseAddr
	a, b, c, d := ip("10.0.1.1"), ip("10.0.1.2"), ip("10.0.1.3"), ip("10.0.2.1")
	r.routes.Store(&policy{a: "1", b: "1", c: "1", d: "2"})
	for _, tt := range []struct {
		src, dst netip.Addr
		allow    bool
	}{{a, b, true}, {b, a, true}, {a, a, false}, {a, c, true}, {c, a, true}, {c, d, false}, {a, d, false}, {c, ip("192.0.2.1"), false}} {
		if r.allowed(tuntest.Ping(tt.dst, tt.src)) != tt.allow {
			t.Fatal(tt)
		}
	}
}

// Run each real AWG client in its own process. v1.0.4 stores the packet
// type mapping globally. Only the TUN endpoint is simulated.
func TestClientProcess(t *testing.T) {
	if os.Getenv("ORBIT_TEST_CLIENT") != "1" {
		return
	}
	reader := bufio.NewScanner(os.Stdin)
	var cfg strings.Builder
	var src netip.Addr
	for reader.Scan() {
		line := reader.Text()
		if line == "END" {
			break
		}
		k, v, ok := strings.Cut(line, " = ")
		if !ok {
			continue
		}
		switch k {
		case "PrivateKey", "PublicKey":
			raw, e := base64.StdEncoding.DecodeString(v)
			if e != nil {
				t.Fatal("key")
			}
			field := "private_key"
			if k == "PublicKey" {
				field = "public_key"
			}
			fmt.Fprintf(&cfg, "%s=%x\n", field, raw)
		case "Address":
			src = netip.MustParsePrefix(v).Addr()
		case "Endpoint":
			fmt.Fprintln(&cfg, "endpoint="+v)
		case "PersistentKeepalive":
			fmt.Fprintln(&cfg, "persistent_keepalive_interval="+v)
		case "AllowedIPs":
			fmt.Fprintln(&cfg, "allowed_ip="+v)
		case "MTU":
		default:
			fmt.Fprintln(&cfg, strings.ToLower(k)+"="+v)
		}
	}
	c := tuntest.NewChannelTUN()
	dev := device.NewDevice(c.TUN(), conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	defer dev.Close()
	if dev.IpcSet(cfg.String()) != nil || dev.Up() != nil {
		t.Fatal("client config")
	}
	fmt.Println("ready")
	for reader.Scan() {
		if reader.Text() == "receive" {
			select {
			case msg := <-c.Inbound:
				fmt.Println(hex.EncodeToString(msg))
			case <-time.After(time.Second):
				fmt.Println("timeout")
			}
		} else {
			c.Outbound <- tuntest.Ping(netip.MustParseAddr(reader.Text()), src)
			fmt.Println("sent")
		}
	}
}

func client(t *testing.T, profile string) func(string) string {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestClientProcess$", "-test.timeout=30s")
	cmd.Env = append(os.Environ(), "ORBIT_TEST_CLIENT=1")
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); _ = cmd.Wait() })
	sc := bufio.NewScanner(out)
	run := func(s string) string {
		if _, err := io.WriteString(in, s+"\n"); err != nil || !sc.Scan() {
			t.Fatal("client stopped")
		}
		return sc.Text()
	}
	if run(profile+"END") != "ready" {
		t.Fatal("client not ready")
	}
	return run
}

func TestLoopback(t *testing.T) {
	h, e := Open(filepath.Join(t.TempDir(), "state"), endpoint(t))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(h.Close)
	n, e := h.Create("lab", netip.MustParsePrefix("10.77.2.0/24"))
	if e != nil {
		t.Fatal(e)
	}
	second, e := h.Create("second", netip.MustParsePrefix("10.77.3.0/24"))
	if e != nil {
		t.Fatal(e)
	}
	add := func(network Network, ip string, monitor bool) (Peer, func(string) string) {
		p, profile, e := h.Enroll(network.ID, "lab", ip, monitor)
		if e != nil {
			t.Fatal(e)
		}
		return p, client(t, profile)
	}
	a, send := add(n, "10.77.2.1", true)
	b, receive := add(n, "10.77.2.2", false)
	third, other := add(n, "10.77.2.3", false)
	_, separate := add(second, "10.77.3.1", true)
	separate("10.77.3.250")
	for _, run := range []func(string) string{send, receive, other} {
		run("10.77.2.250")
	}
	deadline := time.Now().Add(6 * time.Second)
	for {
		hs, e := h.Handshakes()
		count := 0
		for _, v := range hs {
			if v > 0 {
				count++
			}
		}
		if count == 4 {
			break
		}
		if e != nil || time.Now().After(deadline) {
			t.Fatal("handshakes", count, e)
		}
		time.Sleep(25 * time.Millisecond)
	}
	check := func(f, g func(string) string, src, dst Peer) {
		f(dst.IP.String())
		if g("receive") != hex.EncodeToString(tuntest.Ping(dst.IP, src.IP)) {
			t.Fatal("delivery failed")
		}
	}
	check(send, receive, a, b)
	check(receive, send, b, a)
	// Profiles also restrict client routes. Check the hub's network
	// boundary independently of those client-side routes in TestIsolation.
	check(other, receive, third, b)
	check(receive, other, b, third)
	if port, rx, tx := h.Traffic(); port == 0 || rx == 0 || tx == 0 {
		t.Fatal("missing socket counters")
	}
	if e = h.Delete(second.ID); e != nil {
		t.Fatal(e)
	}
	check(send, receive, a, b)
	if e = h.Revoke(n.ID, b.ID); e != nil {
		t.Fatal(e)
	}
	send(b.IP.String())
	if receive("receive") != "timeout" {
		t.Fatal("revocation failed")
	}
}
