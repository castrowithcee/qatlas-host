package service

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCutEncodedKeepsWholeCharactersAndEscapes(t *testing.T) {
	in := "a<\"é \n\\世&z"
	for budget := 0; budget < 60; budget++ {
		got, cut := cutEncoded(in, budget)
		enc, _ := json.Marshal(got)
		if len(enc)-2 > budget || !utf8.ValidString(got) || !strings.HasPrefix(in, got) {
			t.Fatalf("budget %d: %q encodes to %d bytes", budget, got, len(enc)-2)
		}
		if cut != (got != in) {
			t.Fatalf("budget %d: cut = %v for %q", budget, cut, got)
		}
		if !cut {
			continue
		}
		// the next character must not fit, so the cut is as late as possible
		next, _ := utf8.DecodeRuneInString(in[len(got):])
		more, _ := json.Marshal(got + string(next))
		if len(more)-2 <= budget {
			t.Fatalf("budget %d: %q could keep %q", budget, got, next)
		}
	}
}
