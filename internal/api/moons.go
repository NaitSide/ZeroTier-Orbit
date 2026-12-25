package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type publicMoon struct {
	ID       string `json:"id"`
	Endpoint string `json:"endpoint"`
	File     []byte `json:"file"`
}

var moonID = regexp.MustCompile("^[0-9a-f]{10}$")

func readMoons(path string) ([]publicMoon, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return []publicMoon{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("invalid Moon export")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m publicMoon
	if err = json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	host, port, ok := strings.Cut(m.Endpoint, "/")
	_, ipErr := netip.ParseAddr(host)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if !moonID.MatchString(m.ID) || len(m.File) == 0 || !ok || ipErr != nil || portErr != nil || n == 0 {
		return nil, fmt.Errorf("invalid Moon metadata")
	}
	return []publicMoon{m}, nil
}

func (s *Server) handleMoons(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	moons, err := readMoons("/orbit-moons/current.json")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Cannot read Moon export")
		return
	}
	writeJSON(w, http.StatusOK, moons)
}
