package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOriginOfTheProfileSourceStaysFormat1(t *testing.T) {
	dir := t.TempDir()
	source := Origin{Path: "role.yaml", Commit: strings.Repeat("a", 40)}
	if got := string(source.Encode()); !strings.HasPrefix(got, `{"schema":1,`) || strings.Contains(got, "station") {
		t.Fatalf("record = %s", got)
	}
	for _, want := range []Origin{source, {Station: "laptop"}} {
		if err := os.WriteFile(filepath.Join(dir, LayerRole.OriginFile()), want.Encode(), 0o600); err != nil {
			t.Fatal(err)
		}
		got, ok, err := ReadOrigin(dir, LayerRole)
		if err != nil || !ok || got != want {
			t.Fatalf("read %+v, %v, %v", got, ok, err)
		}
	}
	for _, bad := range []string{`{"schema":1,"station":"laptop"}`, `{"schema":2,"path":"a.yaml","commit":"` + source.Commit + `"}`} {
		if err := os.WriteFile(filepath.Join(dir, LayerRole.OriginFile()), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ReadOrigin(dir, LayerRole); err == nil {
			t.Errorf("%s was read", bad)
		}
	}
}
