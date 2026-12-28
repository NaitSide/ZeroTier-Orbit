package api

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/antonio-damaso/ztpanel/internal/awg"
	"github.com/antonio-damaso/ztpanel/internal/ztapi"
)

func TestEngineBoundaries(t *testing.T) {
	t.Run("embedded", func(t *testing.T) { checkEngineBoundaries(t, false) })
	t.Run("independent", func(t *testing.T) { checkEngineBoundaries(t, true) })
}

func checkEngineBoundaries(t *testing.T, remote bool) {
	t.Setenv("ORBIT_GATEWAY_SOCKET", "")
	e := newTestEnv(t)
	owner := e.loginAs(t, "owner", "sample-password")
	viewer := e.loginAs(t, "viewer", "sample-password")
	rw := testAccessToken(t, e, "owner", false)
	reader := testAccessToken(t, e, "viewer", true)
	const base = "/api/networks"
	create := map[string]string{"engine": "amneziawg", "name": "lab", "subnet": "10.70.0.0/24"}
	request := func(c *http.Client, method, path string, body any, code int) string {
		t.Helper()
		return expectAccess(t, doJSON(t, c, method, e.url(path), body), code)
	}
	request(owner, "POST", base, create, 400)
	l, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ep := netip.MustParseAddrPort(l.LocalAddr().String())
	l.Close()
	hub, err := awg.Open(filepath.Join(t.TempDir(), "state"), ep)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(hub.Close)
	e.server.awg = hub
	var control *http.Server
	if remote {
		dir, err := os.MkdirTemp("", "oa-")
		if err != nil {
			t.Fatal(err)
		}
		sock := filepath.Join(dir, "sock")
		t.Cleanup(func() { _ = os.Remove(sock); _ = os.Remove(dir) })
		ln, err := net.Listen("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		control = &http.Server{Handler: http.HandlerFunc(hub.ServeControl)}
		go func() { _ = control.Serve(ln) }()
		t.Cleanup(func() { _ = control.Close() })
		e.server.awg = awg.Connect(sock, ep)
	}
	request(viewer, "POST", base, create, 403)
	expectAccess(t, doBearer(t, rw, "POST", e.url(base), create), 403)
	e.controller.networks["abc123def0000001"] = map[string]any{"nwid": "abc123def0000001", "routes": []map[string]any{{"target": "10.70.0.0/24"}}}
	request(owner, "POST", base, create, 409)
	create["subnet"] = "10.77.0.0/24"
	var data struct{ Nwid, Engine string }
	if json.Unmarshal([]byte(request(owner, "POST", base, create, 201)), &data) != nil || !awg.ValidID(data.Nwid) || data.Engine != "amneziawg" {
		t.Fatal("missing AWG network")
	}
	request(owner, "POST", base, map[string]string{"subnet": create["subnet"]}, 409)
	list := request(owner, "GET", base, nil, 200)
	if !strings.Contains(list, "zerotier") || !strings.Contains(list, "amneziawg") {
		t.Fatal("mixed list")
	}
	path := base + "/" + data.Nwid
	request(viewer, "GET", path, nil, 403)
	request(owner, "PATCH", path, map[string]any{"routes": []string{}}, 400)
	request(owner, "PATCH", path, map[string]string{"name": "new"}, 200)
	org := createOrg(t, e, owner, "One")
	request(owner, "POST", "/api/organizations/"+org["id"].(string)+"/members", map[string]string{"username": "viewer"}, 200)
	group := "/api/organizations/" + org["id"].(string) + "/networks/" + data.Nwid
	request(owner, "POST", group, nil, 200)
	request(viewer, "GET", path, nil, 200)
	dev := map[string]any{"name": "test", "ip": "10.77.0.1", "monitor": true}
	devices := path + "/devices"
	headers := map[string]string{"X-Orbit-Action": "enroll"}
	expectAccess(t, doJSONWithHeaders(t, viewer, "POST", e.url(devices), dev, headers), 403)
	request(owner, "POST", devices, dev, 403)
	expectAccess(t, doBearer(t, rw, "POST", e.url(devices), dev), 403)
	resp := doJSONWithHeaders(t, owner, "POST", e.url(devices), dev, headers)
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("profile caching")
	}
	if resp.Header.Get("X-Orbit-Device-ID") != hub.Networks()[0].Peers[0].ID || resp.Header.Get("Content-Disposition") != `attachment; filename="test.conf"` {
		t.Fatal("profile is not linked to the newly created device")
	}
	cfg := expectAccess(t, resp, 201)
	if !strings.Contains(cfg, "PrivateKey = ") || !strings.Contains(cfg, "AllowedIPs = 10.77.0.0/24") {
		t.Fatal("missing profile")
	}
	expectAccess(t, doJSONWithHeaders(t, owner, "POST", e.url(devices), dev, headers), 409)
	peer := hub.Networks()[0].Peers[0]
	mcp := func(token, name string) string {
		out := mcpCall(t, e, token, 1, "tools/call", map[string]any{"name": name, "arguments": map[string]string{"network_id": data.Nwid}})
		b, _ := json.Marshal(out)
		return string(b)
	}
	for _, raw := range []string{request(viewer, "GET", path+"/members", nil, 200), mcp(reader, "list_members"), mcp(rw, "list_members")} {
		if !strings.Contains(raw, "10.77.0.1") || strings.Contains(raw, peer.Public) || strings.Contains(raw, "PrivateKey") {
			t.Fatal("member projection")
		}
	}
	if !strings.Contains(mcp(rw, "delete_network"), "isError") {
		t.Fatal("MCP changed AWG")
	}
	request(viewer, "DELETE", devices+"/"+peer.ID, nil, 403)
	request(owner, "DELETE", group, nil, 200)
	request(viewer, "GET", path+"/members", nil, 403)
	if !strings.Contains(mcp(reader, "list_members"), "isError") {
		t.Fatal("stale MCP access")
	}
	request(owner, "DELETE", devices+"/"+peer.ID, nil, 200)
	// A controller outage must not conceal live AWG networks or allow
	// an unchecked range to be allocated.
	zt := e.server.zt
	invalid := t.TempDir() + "/fixture"
	if err := os.WriteFile(invalid, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	down := httptest.NewServer(http.NotFoundHandler())
	defer down.Close()
	e.server.zt, err = ztapi.New(down.URL, invalid)
	if err != nil {
		t.Fatal(err)
	}
	partial := doJSON(t, owner, "GET", e.url(base), nil)
	if partial.Header.Get("X-Orbit-Incomplete") != "zerotier" || !strings.Contains(expectAccess(t, partial, 200), data.Nwid) {
		t.Fatal("missing AWG list during outage")
	}
	request(owner, "POST", base, create, 502)
	e.server.zt = zt
	request(owner, "DELETE", path, nil, 200)
	request(owner, "GET", path, nil, 404)
	if remote {
		_ = control.Close()
		res := doJSON(t, owner, "GET", e.url(base), nil)
		if res.Header.Get("X-Orbit-Incomplete") != "amneziawg" || !strings.Contains(expectAccess(t, res, 200), "zerotier") {
			t.Fatal("missing ZT list during node outage")
		}
		request(owner, "POST", base, create, 502)
		request(owner, "POST", base, map[string]string{"name": "blocked", "engine": "zerotier", "subnet": "10.88.0.0/24"}, 502)
		request(owner, "GET", path, nil, 502)
	}
}

func TestProfileFilename(t *testing.T) {
	for name, want := range map[string]string{
		"VivoBook": "VivoBook.conf",
		"Lab PC.conf": "Lab_PC.conf",
		"CON": "_CON.conf",
		"../": "device-10.0.0.1.conf",
		"Станция": "device-10.0.0.1.conf",
		strings.Repeat("x", 40): strings.Repeat("x", 32) + ".conf",
	} {
		if got := profileFilename(name, "10.0.0.1"); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}
