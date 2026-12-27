package awg

import (
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func filterArgs(prefix netip.Prefix, add bool) []string {
	op := "-D"
	if add {
		op = "-I"
	}
	p := prefix.String()
	return []string{op, "FORWARD", "-i", "awg0", "-o", "awg0", "-s", p, "-d", p, "-j", "ACCEPT"}
}

func routeInstaller(runTool func(string, ...string) error) func(netip.Prefix, bool) error {
	return func(p netip.Prefix, add bool) error {
		if !validPrefix(p) {
			return ErrInvalid
		}
		if add {
			if err := runTool("ip", "-4", "route", "add", p.String(), "dev", "awg0"); err != nil {
				return err
			}
		}
		if err := runTool("iptables", filterArgs(p, add)...); err != nil {
			return err
		}
		if !add {
			return runTool("ip", "-4", "route", "del", p.String(), "dev", "awg0")
		}
		return nil
	}

}

// Dedicated container, one UDP listener, no DNS or other network clients.
// These count datagrams, not authenticated bytes or successful handshakes.
func udpCounts(port uint16) (uint16, uint64, uint64) {
	raw, err := os.ReadFile("/proc/net/snmp")
	if err != nil {
		return 0, 0, 0
	}
	return parseUDP(port, string(raw))
}

func parseUDP(port uint16, raw string) (uint16, uint64, uint64) {
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Fields(line)
		if len(f) >= 5 && f[0] == "Udp:" && f[1] != "InDatagrams" {
			rx, e := strconv.ParseUint(f[1], 10, 64)
			tx, e2 := strconv.ParseUint(f[4], 10, 64)
			if e == nil && e2 == nil {
				return port, rx, tx
			}
		}
	}
	return 0, 0, 0
}
