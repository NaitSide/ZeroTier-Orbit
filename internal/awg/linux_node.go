//go:build linux

package awg

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"time"
)

const daemonSocket = "/run/amneziawg/awg0.sock"
const ControlSocket = "/control/orbit.sock"

// Only used by orbit_awg in its own network namespace. The panel has no
// TUN device, NET_ADMIN, writable control directory, or access to this UAPI.
func runTool(tool string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, tool, args...).Run(); err != nil {
		return fmt.Errorf("%s %s: %w", tool, args[0], err)
	}
	return nil
}

func namespace() ([]netip.Prefix, error) {
	if _, err := os.Stat("/.dockerenv"); err != nil {
		return nil, errors.New("expected dedicated Docker container")
	}
	links, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var reserved []netip.Prefix
	for _, link := range links {
		if link.Name == "lo" {
			continue
		}
		if link.Name != "eth0" {
			return nil, errors.New("unexpected interfaces in node namespace")
		}
		addrs, err := link.Addrs()
		if err != nil {
			return nil, err
		}
		for _, addr := range addrs {
			p, e := netip.ParsePrefix(addr.String())
			if e == nil && p.Addr().Is4() {
				reserved = append(reserved, p.Masked())
			}
		}
	}
	forwarding, err := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	if len(reserved) == 0 || err != nil || strings.TrimSpace(string(forwarding)) != "1" {
		return nil, errors.New("isolated IPv4 bridge with forwarding required")
	}
	return reserved, nil
}

// ServeNode owns the AWG process. A failed runtime transaction terminates
// the node so Docker can restore the durable inventory with a clean namespace.
func ServeNode(ctx context.Context, ep netip.AddrPort) error {
	reserved, err := namespace()
	if err != nil {
		return err
	}
	// Install the default deny policy before starting the UDP listener.
	for _, direction := range []string{"-i", "-o"} {
		if err = runTool("iptables", "-I", "FORWARD", direction, "awg0", "-j", "DROP"); err != nil {
			return err
		}
	}
	if err = runTool("iptables", "-I", "INPUT", "-i", "awg0", "-j", "DROP"); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	child := exec.CommandContext(ctx, "amneziawg-go", "-f", "awg0")
	child.Env = append(os.Environ(), "LOG_LEVEL=silent")
	if err = child.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}
	done := make(chan struct{})
	go func() { _ = child.Wait(); cancel(); close(done) }()
	defer func() { cancel(); <-done }()
	n := &node31{uapi: func(delta string) (string, error) { return exchange(daemonSocket, delta) }, prefix: routeInstaller(runTool), reserved: reserved, traffic: udpCounts, stop: cancel}
	for i := 0; ; i++ {
		if _, err = n.uapi(""); err == nil {
			break
		}
		if ctx.Err() != nil || i >= 100 {
			return errors.New("AWG daemon socket unavailable")
		}
		time.Sleep(50 * time.Millisecond)
	}
	// No IP address or default route on awg0. Membership is authenticated
	// by a unique /32 per public key. Both legs of a permitted packet use awg0.
	if err = runTool("ip", "link", "set", "dev", "awg0", "mtu", "1380", "up"); err != nil {
		return err
	}
	hub, err := open("/state/node.json", ep, n)
	if err != nil {
		return fmt.Errorf("apply node configuration: %w", err)
	}
	if err = os.Remove(ControlSocket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	sock, err := net.Listen("unix", ControlSocket)
	if err != nil {
		return err
	}
	defer sock.Close()
	if err = os.Chmod(ControlSocket, 0660); err != nil {
		return err
	}
	srv := &http.Server{Handler: http.HandlerFunc(hub.ServeControl), ReadTimeout: 5 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	return srv.Serve(sock)
}

func Healthy(ep netip.AddrPort) bool {
	raw, err := exchange(daemonSocket, "")
	if err != nil || !strings.Contains("\n"+raw, fmt.Sprintf("\nlisten_port=%d\n", ep.Port())) {
		return false
	}
	_, err = Connect(ControlSocket, ep).Inventory()
	return err == nil
}
