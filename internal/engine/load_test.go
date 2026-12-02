package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func writeProcFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProcBusyJudgesThePressureValues(t *testing.T) {
	for _, c := range []struct{ cpu, io, memory, want string }{
		{"0.94", "0.00", "0.00", ""},
		{"20.00", "20.00", "10.00", ""},
		{"25.40", "3.00", "0.00", "cpu pressure 25%"},
		{"1.00", "61.00", "12.00", "io pressure 61%, memory pressure 12%"},
	} {
		dir := fakeProc(t, c.cpu, c.io, c.memory)
		// the fallback values would call the host busy; they are not read while pressure values exist
		writeProcFile(t, dir, "loadavg", "9.00 9.00 9.00 1/100 1234\n")
		if got := procBusy(dir)(); got != c.want {
			t.Errorf("cpu %s io %s memory %s: %q, want %q", c.cpu, c.io, c.memory, got, c.want)
		}
	}
}

func TestProcBusyFallsBackToLoadAndMemoryWithoutPressureValues(t *testing.T) {
	stat := "cpu  1 2 3 4 5 6 7 8\ncpu0 1 2 3 4 5 6 7 8\ncpu1 1 2 3 4 5 6 7 8\nintr 1\n"
	for _, c := range []struct{ load, avail, pressure, want string }{
		{"1.50", "200000", "", ""},
		{"2.50", "200000", "", "load 2.50 on 2 CPUs"},
		{"0.10", "50000", "", "memory available 5%"},
		// a kernel without pressure values, or a malformed file, leaves the fallback
		{"2.50", "50000", "some avg10=x avg60=0.00 avg300=0.00 total=0\n", "load 2.50 on 2 CPUs, memory available 5%"},
	} {
		dir := t.TempDir()
		writeProcFile(t, dir, "stat", stat)
		writeProcFile(t, dir, "loadavg", c.load+" 1.00 1.00 1/100 1234\n")
		writeProcFile(t, dir, "meminfo", "MemTotal:        1000000 kB\nMemFree:          10000 kB\nMemAvailable:   "+c.avail+" kB\n")
		if c.pressure != "" {
			for _, name := range []string{"cpu", "io", "memory"} {
				writeProcFile(t, dir, "pressure/"+name, c.pressure)
			}
		}
		if got := procBusy(dir)(); got != c.want {
			t.Errorf("load %s available %s: %q, want %q", c.load, c.avail, got, c.want)
		}
	}
}

func TestProcBusyCallsAHostWithoutValuesCalm(t *testing.T) {
	if got := procBusy(t.TempDir())(); got != "" {
		t.Fatalf("busy = %q", got)
	}
}
