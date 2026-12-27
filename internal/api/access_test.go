package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/antonio-damaso/ztpanel/internal/apitoken"
	"github.com/antonio-damaso/ztpanel/internal/orgsvc"
)

func expectAccess(t *testing.T, resp *http.Response, want int) string {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != want {
		t.Fatalf("%s %s: got %d, want %d", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want)
	}
	return strings.TrimSpace(string(body))
}

func testAccessToken(t *testing.T, e *testEnv, name string, ro bool) string {
	t.Helper()
	token, _, err := e.tokens.Create(name, "fixture", apitoken.CreateOptions{ReadOnly: ro})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestOwnerAndViewers(t *testing.T) {
	t.Setenv("ORBIT_GATEWAY_SOCKET", "")
	e := newTestEnv(t)
	owner := e.loginAs(t, "owner", "example-password")
	viewer := e.loginAs(t, "viewer", "example-password")
	outside := e.loginAs(t, "outside", "example-password")
	// The panel owner is deliberately absent from both legacy organizations.
	a, err := e.server.orgs.Create("Alpha", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.server.orgs.Create("Beta", "someone-else")
	if err != nil {
		t.Fatal(err)
	}
	const first, second, personal = "abc123def0000001", "abc123def0000002", "abc123def0000003"
	const node = "0000000001"
	for _, id := range []string{first, second, personal} {
		e.controller.networks[id] = map[string]any{"nwid": id, "name": "same", "private": true, "authTokens": []string{"private-field"}, "routes": []map[string]any{{"target": "10.0.0.0/24", "private-field": true}}}
		e.controller.members[id] = map[string]map[string]any{node: {"address": node, "name": "device", "authorized": true, "identity": "private-field"}}
	}
	e.controller.peers = []map[string]any{{"address": node, "latency": 4, "paths": []map[string]any{{"active": true, "address": "private-field"}}}}
	for org, id := range map[string]string{a.ID: first, b.ID: second} {
		if err := e.server.orgs.AssignNetwork(org, id); err != nil {
			t.Fatal(err)
		}
	}
	orgs := "/api/organizations"
	na, nb := orgs+"/"+a.ID+"/networks", orgs+"/"+b.ID+"/networks"
	net := "/api/networks/"
	admin := func(method, path string, body any, code int) string {
		t.Helper()
		return expectAccess(t, doJSON(t, owner, method, e.url(path), body), code)
	}
	if body := admin("GET", orgs, nil, 200); !strings.Contains(body, "Alpha") || !strings.Contains(body, "Beta") {
		t.Fatal("owner missing legacy organizations")
	}
	if body := admin("GET", "/api/networks", nil, 200); !strings.Contains(body, personal) || strings.Contains(body, first) {
		t.Fatal("incorrect personal list")
	}
	for _, id := range []string{first, second, personal} {
		admin("GET", net+id, nil, 200)
	}
	admin("POST", orgs+"/"+a.ID+"/members", map[string]string{"username": "missing"}, 404)
	admin("DELETE", nb+"/"+first, nil, 404)

	viewerToken := testAccessToken(t, e, "viewer", false)
	viewerRO := testAccessToken(t, e, "viewer", true)
	outsiderToken := testAccessToken(t, e, "outside", false)
	ownerRO := testAccessToken(t, e, "owner", true)
	ownerRW := testAccessToken(t, e, "owner", false)

	for _, tc := range []struct {
		name   string
		client *http.Client
		token  string
		member bool
	}{
		{"legacy admin", viewer, "", true}, {"viewer token", nil, viewerToken, true}, {"viewer read-only token", nil, viewerRO, true},
		{"no membership", outside, "", false}, {"outsider token", nil, outsiderToken, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := func(method, path string, code int) string {
				t.Helper()
				var resp *http.Response
				fields := map[string]any{"name": "changed", "authorized": false, "username": "outside", "password": "example-password"}
				if tc.client != nil {
					resp = doJSON(t, tc.client, method, e.url(path), fields)
				} else {
					resp = doBearer(t, tc.token, method, e.url(path), fields)
				}
				body := expectAccess(t, resp, code)
				if strings.Contains(body, "private-field") || strings.Contains(body, second) || strings.Contains(body, personal) || strings.Contains(body, "someone-else") {
					t.Fatal("out-of-scope data in " + path)
				}
				return body
			}
			if request("GET", "/api/networks", 200) != "[]" {
				t.Fatal("personal list exposed")
			}
			visible := request("GET", orgs, 200)
			if strings.Contains(visible, "Alpha") != tc.member || strings.Contains(visible, "Beta") || strings.Contains(visible, "viewer") {
				t.Fatal("organization scope or roster")
			}
			want := 403
			if tc.member {
				want = 200
			}
			request("GET", orgs+"/"+a.ID, want)
			request("PATCH", orgs+"/"+a.ID, 403)
			if strings.Contains(request("GET", na, want), first) != tc.member {
				t.Fatal("network list scope")
			}
			for _, suffix := range []string{"", "/members", "/members/" + node} {
				body := request("GET", net+first+suffix, want)
				if tc.member && suffix == "/members" && (!strings.Contains(body, "device") || !strings.Contains(body, "latency") || !strings.Contains(body, "active")) {
					t.Fatal("missing device status")
				}
				request("GET", net+second+suffix, 403)
				request("GET", net+personal+suffix, 403)
			}
			for _, path := range []string{nb, orgs + "/" + b.ID, "/api/status", "/api/users", "/api/gateway", "/api/moons", "/api/activity", "/api/tokens", "/api/subnet-suggestion"} {
				request("GET", path, 403)
			}
			for _, path := range []string{"/api/networks", orgs, orgs + "/" + a.ID + "/members", nb + "/" + first, na + "/" + second, "/api/users", "/api/users/owner/password", "/api/tokens", "/api/gateway"} {
				request("POST", path, 403)
			}
			for _, path := range []string{net + first, net + second, net + personal, net + first + "/members/" + node, net + second + "/members/" + node} {
				request("PATCH", path, 403)
				request("DELETE", path, 403)
			}
			for _, path := range []string{orgs + "/" + a.ID, orgs + "/" + a.ID + "/members/viewer", na + "/" + first, nb + "/" + second, "/api/users/owner"} {
				request("DELETE", path, 403)
			}
		})
	}

	for _, tc := range []struct {
		token   string
		allowed bool
		owner   bool
	}{
		{viewerToken, true, false}, {viewerRO, true, false}, {outsiderToken, false, false}, {ownerRO, true, true},
	} {
		tools := mcpCall(t, e, tc.token, 1, "tools/list", nil)
		list, _ := json.Marshal(tools["result"])
		if strings.Contains(string(list), "update_member") || strings.Contains(string(list), "get_activity") != tc.owner {
			t.Fatal("incorrect MCP catalog")
		}
		for _, tool := range []string{"get_network", "list_members", "get_member", "list_organization_networks", "get_organization", "get_activity", "create_network", "update_network", "delete_network", "update_member", "delete_member"} {
			for _, pair := range []struct{ org, id string }{{a.ID, first}, {b.ID, second}} {
				args := map[string]any{"organization_id": pair.org, "network_id": pair.id, "address": node, "fields": map[string]any{"name": "changed"}}
				out := mcpCall(t, e, tc.token, 1, "tools/call", map[string]any{"name": tool, "arguments": args})
				text, isErr := toolCallResultText(t, out)
				allow := !mcpMutatingTools[tool] && (tc.owner || tc.allowed && pair.id == first && tool != "get_activity")
				if isErr == allow || strings.Contains(text, "private-field") {
					t.Fatalf("MCP %s owner=%v member=%v first=%v error=%v", tool, tc.owner, tc.allowed, pair.id == first, isErr)
				}
			}
		}
	}
	expectAccess(t, doBearer(t, ownerRO, "PATCH", e.url(net+first), map[string]string{"name": "changed"}), 403)
	expectAccess(t, doJSONWithHeaders(t, owner, "DELETE", e.url(net+first), nil, map[string]string{"Authorization": "Bearer " + viewerToken}), 403)
	for id, org := range map[string]string{first: a.ID, second: b.ID, personal: ""} {
		original, err := e.server.orgs.OrgForNetwork(id)
		if err != nil || original != org || e.controller.networks[id]["name"] != "same" || e.controller.members[id][node]["authorized"] != true {
			t.Fatal("refusal changed data or bindings")
		}
	}
	admin("PATCH", orgs+"/"+a.ID, map[string]string{"name": "   "}, 400)
	admin("PATCH", orgs+"/"+a.ID, map[string]string{"name": " Renamed "}, 200)
	if !strings.Contains(admin("GET", orgs+"/"+a.ID, nil, 200), `"name":"Renamed"`) {
		t.Fatal("rename failed")
	}
	expectAccess(t, doJSON(t, viewer, "GET", e.url(net+first), nil), 200)
	admin("POST", nb+"/"+first+"?from=", nil, 409)
	admin("POST", orgs, map[string]string{"name": "Conflict", "networkId": first}, 409)
	if strings.Contains(admin("GET", orgs, nil, 200), "Conflict") {
		t.Fatal("failed assignment left an empty group")
	}
	// Moving a network or removing membership must affect the very next request.
	admin("POST", nb+"/"+first+"?from="+a.ID, nil, 200)
	admin("POST", na+"/"+first+"?from="+a.ID, nil, 409)
	expectAccess(t, doJSON(t, viewer, "GET", e.url(net+first), nil), 403)
	expectAccess(t, doBearer(t, viewerToken, "GET", e.url(net+first), nil), 403)
	admin("POST", orgs+"/"+b.ID+"/members", map[string]string{"username": "viewer", "role": "ADMIN"}, 200)
	if role, err := e.server.orgs.MemberRole(b.ID, "viewer"); err != nil || role != orgsvc.RoleUser {
		t.Fatal("new member should be a viewer")
	}
	expectAccess(t, doJSON(t, viewer, "GET", e.url(net+first), nil), 200)
	admin("DELETE", orgs+"/"+b.ID+"/members/viewer", nil, 200)
	expectAccess(t, doJSON(t, viewer, "GET", e.url(net+first), nil), 403)
	out := mcpCall(t, e, viewerToken, 1, "tools/call", map[string]any{"name": "get_network", "arguments": map[string]string{"network_id": first}})
	if _, isErr := toolCallResultText(t, out); !isErr {
		t.Fatal("MCP kept revoked access")
	}
	expectAccess(t, doBearer(t, ownerRW, "PATCH", e.url(net+first), map[string]string{"name": "allowed"}), 200)
	expectAccess(t, doBearer(t, ownerRW, "PATCH", e.url(orgs+"/"+a.ID), map[string]string{"name": "allowed"}), 403)
	admin("DELETE", net+first, nil, 200)
	if id, err := e.server.orgs.OrgForNetwork(first); err != nil || id != "" {
		t.Fatal("deleted network kept binding")
	}
}

func TestAccountAccessLifetime(t *testing.T) {
	e := newTestEnv(t)
	owner := e.loginAs(t, "owner", "example-password")
	admin := func(method, path string, body any, code int) string {
		t.Helper()
		return expectAccess(t, doJSON(t, owner, method, e.url(path), body), code)
	}
	create := func() {
		admin("POST", "/api/users", map[string]string{"name": "newuser", "password": "temporary-password"}, 201)
	}
	create()
	org := createOrg(t, e, owner, "Shared")
	admin("POST", "/api/organizations/"+toString(org["id"])+"/members", map[string]string{"username": "newuser"}, 200)
	user := e.loginAs(t, "newuser", "temporary-password")
	original := e.loginAs(t, "newuser", "temporary-password")
	oldToken := testAccessToken(t, e, "newuser", false)
	me := e.url("/api/me")
	if !strings.Contains(expectAccess(t, doJSON(t, user, "GET", me, nil), 200), "mustChangePassword") {
		t.Fatal("missing password change requirement")
	}
	expectAccess(t, doJSON(t, user, "GET", e.url("/api/organizations"), nil), 403)
	expectAccess(t, doBearer(t, oldToken, "GET", me, nil), 401)
	expectAccess(t, doJSON(t, user, "POST", me+"/password", map[string]string{"currentPassword": "temporary-password", "newPassword": "changed-password"}), 200)
	expectAccess(t, doJSON(t, original, "GET", me, nil), 401)
	expectAccess(t, doJSON(t, user, "GET", e.url("/api/organizations"), nil), 200)
	admin("POST", "/api/users/newuser/password", map[string]any{"password": "reset-password", "mustChangePassword": false}, 200)
	expectAccess(t, doJSON(t, user, "GET", me, nil), 401)
	expectAccess(t, doBearer(t, oldToken, "GET", me, nil), 401)
	user = e.loginAs(t, "newuser", "reset-password")
	token := testAccessToken(t, e, "newuser", true)
	admin("DELETE", "/api/users/newuser", nil, 200)
	expectAccess(t, doJSON(t, user, "GET", me, nil), 401)
	expectAccess(t, doBearer(t, token, "GET", me, nil), 401)
	create()
	admin("POST", "/api/users/newuser/password", map[string]any{"password": "another-password", "mustChangePassword": false}, 200)
	expectAccess(t, doJSON(t, user, "GET", me, nil), 401)
	expectAccess(t, doBearer(t, token, "GET", me, nil), 401)
	fresh := e.loginAs(t, "newuser", "another-password")
	if text := expectAccess(t, doJSON(t, fresh, "GET", e.url("/api/organizations"), nil), 200); text != "[]" {
		t.Fatal("new login inherited old memberships")
	}
}
