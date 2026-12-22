package recipe

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"strings"
)

// Written is what qhost last wrote to a file of a recipe, so that a later change by hand is told from it. It holds no
// content.
type Written struct {
	SHA256 string `json:"sha256"`
	// Images are the images in the file, by service or variable: a run that raises one makes no change by hand.
	Images map[string]string `json:"images,omitempty"`
}

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Valid says w is usable as the entry of path.
func (w Written) Valid(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && sha256Hex.MatchString(w.SHA256)
}

func sum(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

const (
	// Head starts every file a recipe writes that can hold a comment, some with more about the file before ChangeNotice.
	Head = "# Written by qhost.\n" + ChangeNotice
	// ChangeNotice says in the file what qhost does with a change by hand.
	ChangeNotice = "# If you change this file by hand, qhost shows the difference and asks before it replaces or removes it.\n"
	// overwriteHead is the head of the fail2ban files of releases before ChangeNotice.
	overwriteHead = "# Written by qhost. Changes here are overwritten the next time qhost applies its settings.\n"
)

// Forms are the content and how releases before ChangeNotice wrote the same file: without the notice, with the head
// that fail2ban files had, or, for a package source, without a head.
func Forms(content []byte) [][]byte {
	out := [][]byte{content}
	if !bytes.Contains(content, []byte(ChangeNotice)) {
		return out
	}
	for _, r := range []*strings.Replacer{
		strings.NewReplacer(ChangeNotice, ""),
		strings.NewReplacer(Head, overwriteHead),
		strings.NewReplacer(Head, ""),
	} {
		out = append(out, []byte(r.Replace(string(content))))
	}
	return out
}
