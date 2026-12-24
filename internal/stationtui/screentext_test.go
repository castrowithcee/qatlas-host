package stationtui

import (
	"strings"
	"testing"
)

// No screen text joins statements with a semicolon.
func TestScreenTextHasNoSemicolon(t *testing.T) {
	for lang, texts := range catalog() {
		for id, s := range texts {
			if strings.Contains(s, "; ") || strings.HasSuffix(strings.TrimSpace(s), ";") {
				t.Errorf("%s (%v) has a semicolon: %q", id, lang, s)
			}
		}
	}
}
