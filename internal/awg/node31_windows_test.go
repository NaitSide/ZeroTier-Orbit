package awg

import (
	"bytes"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/conn"
	"github.com/amnezia-vpn/amneziawg-go/v3/device"
	"github.com/amnezia-vpn/amneziawg-go/v3/tun/tuntest"
	"github.com/amnezia-vpn/amneziawg-windows/v3/conf"
)

// Runs the Windows parser and actual AWG 3.1 clients against the daemon
// protocol. Only TUN endpoints and Linux routing are simulated.
func TestWindows31(t *testing.T) {
	newDevice := func() (*device.Device, *tuntest.ChannelTUN) {
		ch := tuntest.NewChannelTUN()
		dev := device.NewDevice(ch.TUN(), conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
		t.Cleanup(dev.Close)
		return dev, ch
	}
	server, lan := newDevice()
	ln, sock := unixTestSocket(t)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go server.IpcHandle(c)
		}
	}()
	node := &node31{uapi: func(s string) (string, error) { return exchange(sock, s) }, prefix: func(netip.Prefix, bool) error { return nil }, stop: func() { t.Error("node stopped") }}
	node.traffic = func(port uint16) (uint16, uint64, uint64) { return port, 0, 0 }
	h, err := open(filepath.Join(t.TempDir(), "node"), endpoint(t), node)
	if err != nil {
		t.Fatal(err)
	}
	if err = server.Up(); err != nil {
		t.Fatal(err)
	}
	panel, disconnect := controlClient(t, h)
	n, err := panel.Create("test", netip.MustParsePrefix("10.77.7.0/24"))
	if err != nil {
		t.Fatal(err)
	}
	add := func(name, ip string) (Peer, *tuntest.ChannelTUN) {
		p, config, err := panel.Enroll(n.ID, name, ip, false)
		if err != nil {
			t.Fatal(err)
		}
		win, err := conf.FromWgQuick(config, name)
		if err != nil {
			t.Fatal("Windows profile rejected")
		}
		cfg, err := win.ToUAPI()
		if err != nil {
			t.Fatal("Windows UAPI conversion failed")
		}
		d, ch := newDevice()
		if d.IpcSet(cfg) != nil || d.Up() != nil {
			t.Fatal("client rejected configuration")
		}
		return p, ch
	}
	a, first := add("station1", "10.77.7.1")
	b, second := add("station2", "10.77.7.2")
	timeout := func() <-chan time.Time { return time.After(5 * time.Second) }
	send := func(ch *tuntest.ChannelTUN, msg []byte) {
		select {
		case ch.Outbound <- msg:
		case <-timeout():
			t.Fatal("TUN transmit timed out")
		}
	}
	// The TUN read started before IpcSet sampled the old transport padding.
	// Complete it with a zero-length read before sending real IP packets.
	for _, ch := range []*tuntest.ChannelTUN{lan, first, second} {
		send(ch, nil)
	}
	read := func(ch *tuntest.ChannelTUN, msg []byte) {
		t.Helper()
		select {
		case data := <-ch.Inbound:
			if !bytes.Equal(data, msg) {
				t.Fatal("packet changed")
			}
		case <-timeout():
			t.Fatal("no packet received")
		}
	}
	for _, p := range []struct {
		peer Peer
		ch   *tuntest.ChannelTUN
	}{{a, first}, {b, second}} {
		msg := tuntest.Ping(netip.MustParseAddr("10.77.7.3"), p.peer.IP)
		send(p.ch, msg)
		read(lan, msg)
	}
	hs, err := panel.Handshakes()
	if err != nil || hs[a.Public] == 0 || hs[b.Public] == 0 {
		t.Fatal("handshakes unavailable", err)
	}
	disconnect()
	for _, p := range []struct {
		src, dst Peer
		out, in  *tuntest.ChannelTUN
	}{{a, b, first, second}, {b, a, second, first}} {
		msg := tuntest.Ping(p.dst.IP, p.src.IP)
		send(p.out, msg)
		read(lan, msg)
		send(lan, msg)
		read(p.in, msg)
	}
	panel, _ = controlClient(t, h)
	if err = panel.Revoke(n.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	hs, err = panel.Handshakes()
	if err != nil || len(hs) != 1 || hs[b.Public] == 0 {
		t.Fatal("peer removal reset another peer")
	}
	// Optional end-to-end pass: the real Orbit executable is launched by
	// the browser harness and exits twice while this node remains alive.
	if binary := os.Getenv("ORBIT_TEST_PANEL"); binary != "" {
		if err = panel.Delete(n.ID); err != nil {
			t.Fatal(err)
		}
		proxy, path := unixTestSocket(t)
		control := &http.Server{Handler: http.HandlerFunc(h.ServeControl)}
		go func() { _ = control.Serve(proxy) }()
		defer control.Close()
		for _, mode := range []string{"both", "amneziawg"} {
			cmd := exec.CommandContext(t.Context(), "node", "../../web/tests/access.cjs", binary, mode)
			cmd.Env = append(os.Environ(), "ORBIT_TEST_AWG_SOCKET="+path, "ORBIT_TEST_AWG_ENDPOINT="+h.endpoint.String())
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err = cmd.Run(); err != nil {
				t.Fatal("panel integration", err)
			}
			nets := h.Networks()
			if len(nets) != 1 || len(nets[0].Peers) != 0 || nets[0].Prefix.String() != "10.0.77.0/24" {
				t.Fatal("browser did not update independent node")
			}
			if err = h.Delete(nets[0].ID); err != nil {
				t.Fatal(err)
			}
		}
	}
}
