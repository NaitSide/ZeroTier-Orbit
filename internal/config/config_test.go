package config

import "testing"

func TestOrbitEnvironment(t *testing.T) {
	for _, key := range []string{"LISTEN", "ZT_URL", "ZT_AUTHTOKEN", "DATA_DIR"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv("ORBIT_"+key, "")
			t.Setenv("ZTPANEL_"+key, "previous")
			if got := getenv("ORBIT_"+key, "default"); got != "previous" {
				t.Fatalf("previous installation: got %q", got)
			}
			t.Setenv("ORBIT_"+key, "current")
			if got := getenv("ORBIT_"+key, "default"); got != "current" {
				t.Fatalf("Orbit override: got %q", got)
			}
		})
	}
}
