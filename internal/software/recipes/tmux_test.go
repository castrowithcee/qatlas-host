package recipes

import (
	"bytes"
	"testing"
	"unicode/utf8"
)

func TestTmuxRecipeIsRegisteredAndItsBaseConfigIsText(t *testing.T) {
	reg, err := NewRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := reg.Get("tmux")
	if !ok || len(rec.Packages()) != 1 || rec.Packages()[0] != "tmux" {
		t.Fatalf("the tmux recipe is %+v", rec)
	}
	if b := TmuxBaseConfig(); len(b) == 0 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		t.Fatal("the base configuration is not text")
	}
}
