package cli

import (
	"context"
	"os"
	"testing"
)

func TestTUIBackendDisplayNameReadsTheFile(t *testing.T) {
	file := useDisplayName(t, 0)
	newChangeFixture(t, 0)
	b := &engineBackend{}
	ctx := context.Background()
	if got, err := b.DisplayName(ctx); err != nil || got.Name != "" || got.Problem != "" {
		t.Fatalf("missing file: %+v, %v", got, err)
	}
	// The interface changes the name with exactly these arguments, the name behind --.
	if code, _, stderr := run(t, "host", "display-name", "set", "--output", "json", "--", "-Shop production"); code != 0 {
		t.Fatalf("set: %d %s", code, stderr)
	}
	if got, err := b.DisplayName(ctx); err != nil || got.Name != "-Shop production" {
		t.Fatalf("after set: %+v, %v", got, err)
	}
	if err := os.WriteFile(file, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := b.DisplayName(ctx); err != nil || got.Name != "" || got.Problem == "" {
		t.Fatalf("unusable file: %+v, %v", got, err)
	}
}
