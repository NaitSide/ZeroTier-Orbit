package api

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoonExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "current.json")
	if moons, err := readMoons(path); err != nil || len(moons) != 0 {
		t.Fatal(moons, err)
	}
	for _, test := range []struct {
		body  string
		valid bool
	}{
		{`{"id":"abcdef0123","endpoint":"192.0.2.1/9993","file":"YWJj"}`, true},
		{`{"id":"../private","endpoint":"192.0.2.1/9993","file":"YWJj"}`, false},
		{`{"id":"abcdef0123","endpoint":"invalid","file":"YWJj"}`, false},
		{`{"id":"abcdef0123","endpoint":"192.0.2.1/9993","signingKey_SECRET":"example"}`, false},
	} {
		if err := os.WriteFile(path, []byte(test.body), 0600); err != nil {
			t.Fatal(err)
		}
		moons, err := readMoons(path)
		if (err == nil) != test.valid || test.valid && (len(moons) != 1 || string(moons[0].File) != "abc") {
			t.Fatal(moons, err)
		}
	}
}
