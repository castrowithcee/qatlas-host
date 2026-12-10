package hostfirewall

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

func TestReadPortsListFormatsAndUnknownField(t *testing.T) {
	dir := t.TempDir()
	read := func(content string) (PortsList, error) {
		p := filepath.Join(dir, "ports.json")
		if content != "" {
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		defer os.Remove(p)
		return ReadPortsList(p)
	}
	const port = `"ports": [{"port": 8080, "protocol": "tcp", "reason": "demo"}]`
	for name, c := range map[string]struct {
		content string
		want    ContainerFirewall
		exists  bool
	}{
		"missing file":          {"", ContainersUnknown, false},
		"format 1":              {`{"format": 1, ` + port + `}`, ContainersUnknown, true},
		"format 1 with a field": {`{"format": 1, ` + port + `, "container_firewall": true}`, ContainersUnknown, true},
		"format 2 without":      {`{"format": 2, ` + port + `}`, ContainersUnknown, true},
		"format 2 off":          {`{"format": 2, ` + port + `, "container_firewall": false}`, ContainersOff, true},
		"format 2 on":           {`{"format": 2, ` + port + `, "container_firewall": true}`, ContainersOn, true},
	} {
		l, err := read(c.content)
		if err != nil || l.Containers != c.want || l.Exists != c.exists || (c.exists && len(l.Ports) != 1) {
			t.Errorf("%s: %+v %v", name, l, err)
		}
	}
	if _, err := read(`{"format": 3, "ports": []}`); !errors.Is(err, formatnum.ErrFormat) {
		t.Errorf("format 3: %v", err)
	}
}

func TestPortsFileContentRoundTrips(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ports.json")
	for _, on := range []bool{true, false} {
		if err := os.WriteFile(p, PortsFileContent(nil, on), 0o644); err != nil {
			t.Fatal(err)
		}
		l, err := ReadPortsList(p)
		want := ContainersOff
		if on {
			want = ContainersOn
		}
		if err != nil || l.Containers != want {
			t.Errorf("%v: %+v %v", on, l, err)
		}
	}
}
