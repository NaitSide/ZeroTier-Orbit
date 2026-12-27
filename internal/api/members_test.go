package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/antonio-damaso/ztpanel/internal/ztapi"
)

func memberTestServer(t *testing.T, handler http.Handler) *Server {
	t.Helper()
	controller := httptest.NewServer(handler)
	t.Cleanup(controller.Close)
	token := filepath.Join(t.TempDir(), "test-token")
	if err := os.WriteFile(token, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	client, err := ztapi.New(controller.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	return &Server{zt: client}
}

func TestMemberSnapshots(t *testing.T) {
	const network = "abc123def0000001"
	const path = "/controller/network/" + network + "/member"
	const first = "0000000001"
	const second = "0000000002"
	for _, tc := range []struct {
		name               string
		override           string
		status             int
		body               string
		wantCode, wantRows int
		unavailable        bool
	}{
		{"one visible", "", 0, "", 200, 2, false},
		{"fresh empty peers", "/peer", 200, "[]", 200, 2, false},
		{"null peers", "/peer", 200, "null", 200, 2, true},
		{"invalid peers", "/peer", 200, "[{}]", 200, 2, true},
		{"invalid JSON", "/peer", 200, "[", 200, 2, true},
		{"peers unauthorized", "/peer", 401, "", 200, 2, true},
		{"peers unavailable", "/peer", 503, "", 200, 2, true},
		{"empty network", path, 200, "{}", 200, 0, false},
		{"missing list", path, 200, "null", 502, 0, false},
		{"list forbidden", path, 403, "", 502, 0, false},
		{"list unavailable", path, 503, "", 502, 0, false},
		{"deleted in flight", path + "/" + second, 404, "", 200, 1, false},
		{"record unavailable", path + "/" + second, 503, "", 502, 0, false},
		{"invalid record", path + "/" + second, 200, "{}", 502, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := memberTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tc.override {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
					return
				}
				switch r.URL.Path {
				case path:
					writeJSON(w, 200, map[string]int{second: 2, first: 1})
				case path + "/" + first, path + "/" + second:
					writeJSON(w, 200, map[string]any{"address": filepath.Base(r.URL.Path), "authorized": true})
				case "/peer":
					writeJSON(w, 200, []map[string]any{{"address": first, "latency": 4}})
				default:
					t.Errorf("unexpected request %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			req := httptest.NewRequest(http.MethodGet, "/api/networks/"+network+"/members", nil)
			req.SetPathValue("id", network)
			rec := httptest.NewRecorder()
			s.handleListMembers(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("got %d, want %d: %s", rec.Code, tc.wantCode, rec.Body)
			}
			if rec.Code != 200 {
				return
			}
			var rows []map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || rows == nil || len(rows) != tc.wantRows {
				t.Fatalf("want %d rows, got %s: %v", tc.wantRows, rec.Body, err)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Error("member snapshots must not be cached")
			}
			for i, row := range rows {
				_, peer := row["peer"]
				if row["address"] != []string{first, second}[i] || row["authorized"] != true ||
					(row["peerUnavailable"] == true) != tc.unavailable || peer != (i == 0 && tc.override != "/peer") {
					t.Fatalf("unexpected row %d: %v", i, row)
				}
			}
		})
	}
}

func TestMemberReadCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := memberTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/controller/network/test/member" {
			writeJSON(w, 200, map[string]int{"0000000001": 1})
			return
		}
		cancel()
		<-r.Context().Done()
	}))
	rows, err := s.loadMembers(ctx, "test")
	if rows != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, %v, want cancellation without partial data", rows, err)
	}
}
