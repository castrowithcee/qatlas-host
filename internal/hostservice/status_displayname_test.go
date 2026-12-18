package hostservice

import (
	"net"
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The status carries the display name read afresh from its file, and nothing without one.
func TestStatusCarriesTheDisplayName(t *testing.T) {
	var file string
	e := startCfg(t, func(net.Conn) (uint32, error) { return 4100, nil }, func(_ string, cfg *Config) { file = cfg.DisplayNameFile })
	read := func() string {
		var res StatusResult
		if err := e.do(control.StatusCommand, nil, &res); err != nil {
			t.Fatal(err)
		}
		return res.DisplayName
	}
	if got := read(); got != "" {
		t.Fatalf("display name without a file = %q", got)
	}
	// The file is written as the root-owned original is; Write refuses a folder that is not root's.
	if err := os.WriteFile(file, []byte(`{"schema":1,"name":"Shop production"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "Shop production" {
		t.Fatalf("display name = %q", got)
	}
}
