// Orbit serves the embedded panel and its enabled network engines.
package main

import (
	"log"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"

	"github.com/antonio-damaso/ztpanel/internal/api"
	"github.com/antonio-damaso/ztpanel/internal/apitoken"
	"github.com/antonio-damaso/ztpanel/internal/auditsvc"
	"github.com/antonio-damaso/ztpanel/internal/authsvc"
	"github.com/antonio-damaso/ztpanel/internal/awg"
	"github.com/antonio-damaso/ztpanel/internal/config"
	"github.com/antonio-damaso/ztpanel/internal/orgsvc"
	"github.com/antonio-damaso/ztpanel/internal/ztapi"
	"github.com/antonio-damaso/ztpanel/web"
)

func main() {
	cfg := config.Load()

	if err := config.EnsureDataDir(cfg.DataDir); err != nil {
		log.Fatalf("could not prepare data dir %s: %v", cfg.DataDir, err)
	}

	var zt *ztapi.Client
	var hub awg.Controller
	var err error
	mode := os.Getenv("ORBIT_ENGINES")
	switch mode {
	case "", "zerotier", "both":
		zt, err = ztapi.New(cfg.ZTControllerURL, cfg.ZTAuthTokenPath)
		if err != nil {
			log.Fatalf("could not connect to zerotier controller: %v", err)
		}
	case "amneziawg":
	default:
		log.Fatal("invalid ORBIT_ENGINES")
	}
	if mode == "both" || mode == "amneziawg" {
		endpoint, err := netip.ParseAddrPort(os.Getenv("ORBIT_AWG_ENDPOINT"))
		if err != nil {
			log.Fatal("ORBIT_AWG_ENDPOINT must be IPv4:port")
		}
		if socket := os.Getenv("ORBIT_AWG_SOCKET"); socket != "" {
			hub = awg.Connect(socket, endpoint)
			log.Print("AmneziaWG: independent service")
		} else {
			// Pre-0.1.28 Compose files keep their original keys and engine.
			local, err := awg.Open(filepath.Join(cfg.DataDir, "amneziawg.json"), endpoint)
			if err != nil {
				log.Fatalf("AmneziaWG startup failed: %v", err)
			}
			defer local.Close()
			hub = local
			log.Print("AmneziaWG: embedded legacy engine")
		}
	}

	users, err := authsvc.NewUserStore(cfg.UsersFile())
	if err != nil {
		log.Fatalf("could not open user store: %v", err)
	}

	sessions, err := authsvc.NewSessionSigner(cfg.SessionKeyFile())
	if err != nil {
		log.Fatalf("could not initialise sessions: %v", err)
	}

	orgs, err := orgsvc.NewStore(cfg.OrganizationsFile())
	if err != nil {
		log.Fatalf("could not open organizations store: %v", err)
	}

	audit, err := auditsvc.NewLog(cfg.ActivityLogFile())
	if err != nil {
		log.Fatalf("could not open activity log: %v", err)
	}

	tokens, err := apitoken.NewStore(cfg.TokensFile())
	if err != nil {
		log.Fatalf("could not open API token store: %v", err)
	}

	apiServer := api.NewServer(zt, users, sessions, orgs, audit, tokens, hub)
	webServer := web.Handler()

	mux := http.NewServeMux()
	mux.Handle("/api/", apiServer)
	mux.Handle("/mcp", apiServer)
	mux.Handle("/healthz", apiServer)
	mux.Handle("/", webServer)

	log.Printf("Orbit listening on %s (ZeroTier=%t, AmneziaWG=%t)", cfg.ListenAddr, zt != nil, hub != nil)
	if err := http.ListenAndServe(cfg.ListenAddr, mux); err != nil {
		log.Fatal(err)
	}
}
