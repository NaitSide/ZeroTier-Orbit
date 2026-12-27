// The only entry point with network administration rights, in orbit_awg.
package main

import (
	"context"
	"log"
	"net/netip"
	"os"
	"os/signal"
	"syscall"

	"github.com/antonio-damaso/ztpanel/internal/awg"
)

func main() {
	ep, err := netip.ParseAddrPort(os.Getenv("ORBIT_AWG_ENDPOINT"))
	if err != nil || !ep.Addr().Is4() || ep.Port() < 1024 {
		log.Fatal("invalid ORBIT_AWG_ENDPOINT")
	}
	if len(os.Args) == 2 && os.Args[1] == "health" {
		if !awg.Healthy(ep) {
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err = awg.ServeNode(ctx, ep); err != nil && ctx.Err() == nil {
		log.Fatalf("AmneziaWG node stopped: %v", err)
	}
}
