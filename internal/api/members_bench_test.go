package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/antonio-damaso/ztpanel/internal/ztapi"
)

// Measure one complete list, including loopback HTTP, decoding and the final
// JSON response. Dataset setup and browser rendering are measured separately.
func BenchmarkMemberList(b *testing.B) {
	for _, size := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			const network = "abc123def0000001"
			ctrl := newFakeController()
			ctrl.members[network] = make(map[string]map[string]any, size)
			for i := 0; i < size; i++ {
				id := fmt.Sprintf("%010x", i+1)
				ctrl.members[network][id] = map[string]any{
					"name": fmt.Sprintf("Device %d", i+1), "address": id,
					"authorized": true, "activeBridge": false,
					"ipAssignments": []string{fmt.Sprintf("10.0.%d.%d", i/250, 2+i%250)},
				}
				ctrl.peers = append(ctrl.peers, map[string]any{
					"address": id, "versionMajor": 1, "latency": 1 + i%75,
					"paths": []map[string]bool{{"active": true, "expired": false}},
				})
			}
			token := filepath.Join(b.TempDir(), "test-token")
			if err := os.WriteFile(token, []byte("fixture"), 0600); err != nil {
				b.Fatal(err)
			}
			client, err := ztapi.New(ctrl.start(b).URL, token)
			if err != nil {
				b.Fatal(err)
			}
			s := &Server{zt: client}
			req := httptest.NewRequest(http.MethodGet, "/api/networks/"+network+"/members", nil)
			req.SetPathValue("id", network)
			var last *httptest.ResponseRecorder
			for b.Loop() {
				last = httptest.NewRecorder()
				s.handleListMembers(last, req)
				if last.Code != http.StatusOK {
					b.Fatal(last.Code)
				}
			}
			var records []map[string]any
			if err := json.Unmarshal(last.Body.Bytes(), &records); err != nil || len(records) != size {
				b.Fatalf("expected %d devices, got %d: %v", size, len(records), err)
			}
		})
	}
}
