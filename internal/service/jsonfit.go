package service

import (
	"encoding/json"
	"unicode/utf8"
)

// encodedLen is the size of v in a frame: its JSON plus the line break WriteFrame adds.
func encodedLen(v any) int {
	b, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	return len(b) + 1
}

// cutEncoded returns the longest prefix of s whose JSON string encoding, without the quotes, fits budget bytes,
// and whether it cut anything. It cuts between characters, so no UTF-8 sequence or escape is split. s must be
// valid UTF-8.
func cutEncoded(s string, budget int) (string, bool) {
	used := 0
	for i, r := range s {
		n := 1
		if r >= utf8.RuneSelf || r < ' ' || r == '"' || r == '\\' || r == '<' || r == '>' || r == '&' || r == 0x7f {
			b, _ := json.Marshal(string(r))
			n = len(b) - 2
		}
		if used += n; used > budget {
			return s[:i], true
		}
	}
	return s, false
}
