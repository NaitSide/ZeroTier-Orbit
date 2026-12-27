package awg

import (
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func unixTestSocket(t *testing.T) (net.Listener, string) {
	t.Helper()
	// Unix socket paths are limited to ~108 bytes, including the temp root.
	dir, err := os.MkdirTemp("", "oa-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(dir) })
	path := filepath.Join(dir, "sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close(); _ = os.Remove(path) })
	return ln, path
}

func controlClient(t *testing.T, h *Hub) (*Remote, func()) {
	t.Helper()
	ln, path := unixTestSocket(t)
	srv := &http.Server{Handler: http.HandlerFunc(h.ServeControl)}
	go func() { _ = srv.Serve(ln) }()
	stop := func() { _ = srv.Close() }
	t.Cleanup(stop)
	return Connect(path, h.endpoint), stop
}

func TestIndependentNode(t *testing.T) {
	ep := endpoint(t)
	file := filepath.Join(t.TempDir(), "state")
	updates := []string{}
	runtime := &node31{
		reserved: []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16")},
		uapi:     func(delta string) (string, error) { updates = append(updates, delta); return "", nil },
		prefix:   func(p netip.Prefix, add bool) error { return nil },
		traffic:  func(p uint16) (uint16, uint64, uint64) { return p, 7, 9 },
		stop:     func() { t.Error("unexpected stop") },
	}
	h, err := open(file, ep, runtime)
	if err != nil {
		t.Fatal(err)
	}
	initial := updates[0]
	if !strings.Contains(initial, "header_protection_key=") || !strings.Contains(initial, "random_trailers=true") {
		t.Fatal("missing server settings")
	}
	r, stop := controlClient(t, h)
	if _, err = r.Create("conflict", netip.MustParsePrefix("172.18.1.0/24")); err != ErrConflict {
		t.Fatal(err)
	}
	n, err := r.Create("lab", netip.MustParsePrefix("10.80.0.0/24"))
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Rename(n.ID, "office"); err != nil {
		t.Fatal(err)
	}
	p, cfg, err := r.Enroll(n.ID, "first", "10.80.0.1", false)
	if err != nil || !strings.Contains(cfg, "HeaderProtectionKey = ") || !strings.Contains(cfg, "AllowedIPs = 10.80.0.0/24") || strings.Contains(cfg, "DNS =") || strings.Contains(cfg, "0.0.0.0/0") {
		t.Fatal("wrong client profile", err)
	}
	if _, _, err = r.Enroll(n.ID, "duplicate", "10.80.0.1", false); err != ErrConflict {
		t.Fatal(err)
	}
	if _, _, err = r.Enroll(n.ID, "foreign", "10.81.0.1", false); err != ErrInvalid {
		t.Fatal(err)
	}
	if len(updates) != 2 || updates[1] != "public_key="+p.Public+"\nallowed_ip=10.80.0.1/32\n" {
		t.Fatal("unexpected UAPI transaction")
	}
	if port, rx, tx := r.Traffic(); port != ep.Port() || rx != 7 || tx != 9 {
		t.Fatal("traffic")
	}
	raw, err := os.ReadFile(file)
	clientKey := strings.Split(strings.Split(cfg, "PrivateKey = ")[1], "\n")[0]
	if err != nil || strings.Contains(string(raw), clientKey) {
		t.Fatal("client key on disk")
	}
	for _, extra := range []string{"", `,"Private":"x"`} {
		req := httptest.NewRequest("POST", "/v1", strings.NewReader(`{"Action":"inventory","Endpoint":"`+ep.String()+`"`+extra+`}`))
		rec := httptest.NewRecorder()
		h.ServeControl(rec, req)
		if (extra == "") != (rec.Code == 200) {
			t.Fatal("validation")
		}
		for _, key := range [][]byte{h.state.Private, h.state.Protection} {
			if strings.Contains(rec.Body.String(), base64.StdEncoding.EncodeToString(key)) {
				t.Fatal("secret in inventory")
			}
		}
	}
	stop()
	if _, err = r.Inventory(); err != ErrEngine {
		t.Fatal("unavailable engine appeared empty")
	}
	if _, err = Open(file, ep); err != ErrStorage {
		t.Fatal("legacy accepted a node file")
	}
	restored, err := open(file, ep, runtime)
	if err != nil || updates[2] != initial || updates[3] != updates[1] {
		t.Fatal("node restore", err)
	}
	r, _ = controlClient(t, restored)
	inv, err := r.Inventory()
	if err != nil || len(inv) != 1 || inv[0].Name != "office" || inv[0].Peers[0].ID != p.ID {
		t.Fatal("inventory", err)
	}
	if err = r.Revoke(n.ID, p.ID); err != nil || updates[4] != "public_key="+p.Public+"\nremove=true\n" {
		t.Fatal("revoke", err)
	}
	if err = r.Delete(n.ID); err != nil {
		t.Fatal(err)
	}
	if err = r.Delete(n.ID); err != ErrMissing {
		t.Fatal(err)
	}
}
