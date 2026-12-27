package api

import (
	"encoding/json"
	"github.com/antonio-damaso/ztpanel/internal/apitoken"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestWizardAllocation(t *testing.T) {
	e := newTestEnv(t)
	c := e.loginAs(t, "owner", "demo-password")
	url := e.url("/api/networks")
	create := func(cidr string, want int) map[string]any {
		t.Helper()
		resp := doJSON(t, c, "POST", url, map[string]string{"name": "lab", "subnet": cidr})
		if resp.StatusCode != want {
			resp.Body.Close()
			t.Fatalf("%s got %d want %d", cidr, resp.StatusCode, want)
		}
		var row map[string]any
		decodeBody(t, resp, &row)
		return row
	}
	for _, bad := range []string{"10.0.77.1/24", "8.8.8.0/24", "::/24", "10.0.0.0/31", "10.0.0.0/15"} {
		create(bad, 400)
	}
	first := create("", 201)
	pool := first["ipAssignmentPools"].([]any)[0].(map[string]any)
	if first["private"] != true || pool["ipRangeStart"] != "10.0.77.2" || pool["ipRangeEnd"] != "10.0.77.254" || first["v4AssignMode"].(map[string]any)["zt"] != true {
		t.Fatal(first)
	}
	for _, conflict := range []string{"10.0.77.0/24", "10.0.76.0/23", "10.0.77.248/29"} {
		create(conflict, 409)
	}
	var next map[string]string
	decodeBody(t, doJSON(t, c, "GET", e.url("/api/subnet-suggestion"), nil), &next)
	if next["subnet"] != "10.0.78.0/24" {
		t.Fatal(next)
	}
	second := create("192.168.10.0/29", 201)
	for _, key := range []string{"routes", "ipAssignmentPools"} {
		res := doJSON(t, c, "PATCH", url+"/"+toString(second["nwid"]), map[string]any{key: first[key]})
		res.Body.Close()
		if res.StatusCode != 409 {
			t.Fatal(key, res.StatusCode)
		}
	}
	if _, err := mcpCreateNetwork(e.server, caller{username: "owner", owner: true}, map[string]any{"subnet": "10.0.77.0/24"}); err != errOverlap {
		t.Fatal(err)
	}
	if _, err := mcpUpdateNetwork(e.server, caller{username: "owner", owner: true}, map[string]any{"network_id": second["nwid"], "fields": map[string]any{"routes": first["routes"]}}); err != errOverlap {
		t.Fatal(err)
	}
	if len(e.controller.networks) != 2 {
		t.Fatal("partial create")
	}
}

func TestGatewayRequiresOwnerAndPassword(t *testing.T) {
	e := newTestEnv(t)
	owner := e.loginAs(t, "owner", "demo-password")
	other := e.loginAs(t, "other", "user-password")
	url := e.url("/api/gateway")
	check := func(r *http.Response, want int) {
		t.Helper()
		r.Body.Close()
		if r.StatusCode != want {
			t.Fatalf("got %d want %d", r.StatusCode, want)
		}
	}
	check(doJSON(t, other, "GET", url, nil), 403)
	check(doJSON(t, owner, "GET", url, nil), 503)
	check(doJSON(t, other, "POST", e.url("/api/users/owner/password"), map[string]string{"password": "other-password"}), 403)
	check(doJSON(t, other, "DELETE", e.url("/api/users/owner"), nil), 403)
	body := map[string]string{"network": "0000000000000001", "action": "enable", "password": "wrong"}
	headers := map[string]string{"X-Orbit-Action": "gateway"}
	check(doJSONWithHeaders(t, owner, "POST", url, body, headers), 403)
	body["password"] = "demo-password"
	check(doJSON(t, owner, "POST", url, body), 403)
	check(doJSONWithHeaders(t, other, "POST", url, body, headers), 403)
	check(doJSONWithHeaders(t, owner, "POST", url, body, headers), 503)
	for _, ro := range []bool{false, true} {
		token, _, err := e.tokens.Create("owner", "test", apitoken.CreateOptions{ReadOnly: ro})
		if err != nil {
			t.Fatal(err)
		}
		check(doBearer(t, token, "GET", url, nil), 403)
		check(doBearer(t, token, "POST", url, body), 403)
	}
	body["action"] = "run"
	check(doJSONWithHeaders(t, owner, "POST", url, body, headers), 400)
	if _, err := e.server.handleToolCall(json.RawMessage(`{"name":"enable_gateway"}`), caller{username: "owner", owner: true}); err == nil {
		t.Fatal("gateway exposed through MCP")
	}
}

func TestGatewaySocketAndNetworkLock(t *testing.T) {
	e := newTestEnv(t)
	owner := e.loginAs(t, "owner", "demo-password")
	other := e.loginAs(t, "other", "user-password")
	dir, err := os.MkdirTemp("", "orbit-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(dir)
	socket := filepath.Join(dir, "test.sock")
	l, err := net.Listen("unix", socket)
	if err != nil {
		t.Skipf("Unix socket unavailable: %v", err)
	}
	defer l.Close()
	e.server.gatewaySocket = socket
	id := "abcdeabcde000001"
	go func() {
		active := false
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			var req map[string]string
			if json.NewDecoder(c).Decode(&req) == nil && len(req) == 2 {
				switch req["action"] {
				case "enable":
					active = true
				case "disable":
					active = false
				}
				json.NewEncoder(c).Encode(gatewayState{Configured: active, Healthy: active, Network: id, Node: "abcdeabcde"})
			}
			c.Close()
		}
	}()
	change := func(action string) {
		t.Helper()
		res := doJSONWithHeaders(t, owner, "POST", e.url("/api/gateway"), map[string]string{
			"action": action, "network": id, "password": "demo-password",
		}, map[string]string{"X-Orbit-Action": "gateway"})
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(action, res.StatusCode)
		}
	}
	change("enable")
	url := e.url("/api/networks/" + id)
	for _, tc := range []struct {
		client *http.Client
		suffix string
		want   int
	}{
		{owner, "", 409}, {owner, "/members/abcdeabcde", 409}, {owner, "/members/0000000001", 200}, {other, "/members/0000000002", 403},
	} {
		r := doJSON(t, tc.client, "PATCH", url+tc.suffix, map[string]any{"authorized": true})
		r.Body.Close()
		if r.StatusCode != tc.want {
			t.Fatal(tc.suffix, r.StatusCode)
		}
	}
	response, rpcErr := e.server.handleToolCall(json.RawMessage(`{"name":"update_network","arguments":{"network_id":"abcdeabcde000001","fields":{"private":false}}}`), caller{username: "owner", owner: true})
	if rpcErr != nil || response.(map[string]any)["isError"] != true {
		t.Fatal(response, rpcErr)
	}
	change("disable")
	if err := e.server.mayWrite(id, "", false); err != nil {
		t.Fatal(err)
	}
}
