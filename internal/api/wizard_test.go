package api

import (
	"net/http"
	"sort"
	"strings"
	"testing"
)

func TestWizardRepeatedNamesAcrossLists(t *testing.T) {
	e := newTestEnv(t)
	c := e.loginAs(t, "owner", "demo-password")
	base := e.url("/api/networks")
	org := createOrg(t, e, c, "Lab")
	group := e.url("/api/organizations/" + toString(org["id"]) + "/networks")
	seen := map[string]bool{}
	for i, path := range []string{base, group} {
		var net map[string]any
		resp := doJSON(t, c, "POST", base, map[string]string{"name": "orbit_net"})
		decodeBody(t, resp, &net)
		id := toString(net["nwid"])
		if id == "" || seen[id] {
			t.Fatalf("expected a distinct network ID, got %q", id)
		}
		seen[id] = true
		if path == group {
			r := doJSON(t, c, "POST", group+"/"+id, nil)
			r.Body.Close()
			if r.StatusCode != http.StatusOK {
				t.Fatalf("assignment: %s", r.Status)
			}
		}
		var list []map[string]any
		decodeBody(t, doJSON(t, c, "GET", path, nil), &list)
		if len(list) != 1 || list[0]["nwid"] != id || list[0]["name"] != "orbit_net" {
			t.Fatalf("list %d: %+v", i, list)
		}
		var detail map[string]any
		decodeBody(t, doJSON(t, c, "GET", base+"/"+id, nil), &detail)
		for _, row := range []map[string]any{list[0], detail} {
			r := row["routes"].([]any)[0].(map[string]any)
			if r["target"] != []string{"10.0.77.0/24", "10.0.78.0/24"}[i] || r["via"] != nil {
				t.Fatalf("route: %+v", r)
			}
		}
	}
}

func TestWizardConcurrentOverlap(t *testing.T) {
	e := newTestEnv(t)
	c := e.loginAs(t, "owner", "demo-password")
	result := make(chan int, 2)
	start := make(chan struct{})
	for _, cidr := range []string{"10.0.76.0/23", "10.0.77.0/24"} {
		go func() {
			<-start
			body := strings.NewReader(`{"name":"orbit_net","subnet":"` + cidr + `"}`)
			r, err := c.Post(e.url("/api/networks"), "application/json", body)
			if err != nil {
				t.Error(err)
				result <- 0
				return
			}
			r.Body.Close()
			result <- r.StatusCode
		}()
	}
	close(start)
	codes := []int{<-result, <-result}
	sort.Ints(codes)
	if codes[0] != http.StatusCreated || codes[1] != http.StatusConflict || len(e.controller.networks) != 1 {
		t.Fatalf("expected one creation and one conflict, got %v", codes)
	}
}
