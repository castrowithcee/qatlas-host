package stacks

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReachablePortsLeaveOutLoopbackBindings(t *testing.T) {
	dir := t.TempDir()
	compose := `services:
  web:
    image: example/web
    ports:
      - "8080:80"
      - "127.0.0.1:8081:80"
      - "[::1]:8082:80"
      - "0.0.0.0:8083:80"
      - "192.0.2.10:8084:80"
      - target: 80
        published: 8085
        host_ip: 127.0.0.1
      - target: 80
        published: 8086
`
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}
	ps := readServicePorts(dir, []string{"compose.yaml"})
	if len(ps) != 1 {
		t.Fatalf("services: %+v", ps)
	}
	if want := []int{8080, 8081, 8082, 8083, 8084, 8085, 8086}; !slices.Equal(ps[0].Host, want) {
		t.Errorf("Host = %v, want %v", ps[0].Host, want)
	}
	if want := []int{8080, 8083, 8084, 8086}; !slices.Equal(ps[0].Reachable, want) {
		t.Errorf("Reachable = %v, want %v", ps[0].Reachable, want)
	}
}
