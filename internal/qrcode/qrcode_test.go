package qrcode

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func rows(c Code) string {
	var b strings.Builder
	for y := range c.Size {
		if y > 0 {
			b.WriteByte('\n')
		}
		for x := range c.Size {
			if c.Dark(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
	}
	return b.String()
}

// The expected codes were made with another, independent encoder from the same text, level L, byte mode, version and
// mask.
func TestEncodeMatchesAnIndependentEncoder(t *testing.T) {
	hello := "111111101011101111111\n100000100011001000001\n101110101101001011101\n101110101100101011101\n" +
		"101110101001001011101\n100000100111101000001\n111111101010101111111\n000000000001100000000\n111100101111110011101\n" +
		"100011001010110011101\n011011100111010100011\n101111001111000011010\n001111101000101100001\n000000001001110010101\n" +
		"111111100110001010000\n100000100100110101110\n101110100110010111110\n101110101000110001110\n101110101001101100100\n" +
		"100000101011011110001\n111111101011111100100"
	if got := rows(encode([]byte("Hello, world!"), 1, 3)); got != hello {
		t.Errorf("version 1, mask 3:\n%s", got)
	}
	conf := "[Interface]\nAddress = 10.99.0.3/24\nPrivateKey = " + strings.Repeat("A", 43) + "=\n\n[Peer]\nPublicKey = " +
		strings.Repeat("B", 43) + "=\nEndpoint = vpn.example.org:51820\nAllowedIPs = 10.99.0.0/24\nPersistentKeepalive = 25\n"
	for _, c := range []struct {
		text       string
		v, mask    int
		wantSHA256 string
	}{
		{conf, 10, 5, "975df5e3c0897facb9c84e7dcb19d88bfaa8f485678849d29853d6d9f04f51f6"},
		{strings.Repeat("y", 600), 17, 7, "8d6da38b0147f258743f4e1a5a9589fce200f284c8b4e7028ded2b61b7d913df"},
	} {
		sum := sha256.Sum256([]byte(rows(encode([]byte(c.text), c.v, c.mask))))
		if hex.EncodeToString(sum[:]) != c.wantSHA256 {
			t.Errorf("version %d, mask %d differs from the independent encoder", c.v, c.mask)
		}
	}
}

func TestEncodeTakesTheSmallestVersion(t *testing.T) {
	for _, c := range []struct{ n, size int }{{17, 21}, {18, 25}, {271, 57}, {272, 61}, {2953, 177}} {
		code, err := Encode([]byte(strings.Repeat("x", c.n)))
		if err != nil || code.Size != c.size {
			t.Errorf("%d bytes: size %d, %v; want %d", c.n, code.Size, err, c.size)
		}
	}
	if _, err := Encode([]byte(strings.Repeat("x", 2954))); !errors.Is(err, ErrTooLong) {
		t.Errorf("2954 bytes: %v", err)
	}
}

func TestTerminalDrawsLightModulesInsideAQuietZone(t *testing.T) {
	code, err := Encode([]byte("Hello, world!"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(code.Terminal(), "\n"), "\n")
	if len(lines) != (code.Size+8+1)/2 {
		t.Fatalf("%d lines for size %d", len(lines), code.Size)
	}
	for _, l := range lines {
		if utf8.RuneCountInString(l) != code.Size+8 {
			t.Fatalf("line %q is not %d wide", l, code.Size+8)
		}
	}
	// The quiet zone is light, two full lines on top and bottom; the third line shows the dark top of the finder.
	full := strings.Repeat("█", code.Size+8)
	if lines[0] != full || lines[1] != full || !strings.HasPrefix(lines[2], "████ ▄▄▄▄▄ █") || lines[len(lines)-1] != full || lines[len(lines)-2] != full {
		t.Errorf("drawing:\n%s", code.Terminal())
	}
}
