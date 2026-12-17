package cli

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNotifyOwnLookIsSetChangedAndRemoved(t *testing.T) {
	startService(t, allow)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	logo := filepath.Join(t.TempDir(), "logo.png")
	if err := os.WriteFile(logo, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	addr := "qhost" + "@example.test"
	add := []string{"notify", "add", "--engine", "system", "mail", "--type", "smtp", "--host", "mail.example.test", "--from", addr, "--to", addr}
	if code, _, stderr := run(t, append(add, "--sender-name", "Example Ops", "--accent-color", "#1A73E8", "--footer", "Example Corp", "--logo", logo)...); code != 0 {
		t.Fatalf("add: code %d, stderr %q", code, stderr)
	}
	_, listed, _ := run(t, "notify", "list", "--engine", "system")
	for _, want := range []string{`sender_name="Example Ops"`, "accent_color=#1a73e8", `footer="Example Corp"`, "logo=yes"} {
		if !strings.Contains(listed, want) {
			t.Errorf("list lacks %q: %s", want, listed)
		}
	}
	if code, _, stderr := run(t, "notify", "set", "--engine", "system", "mail", "--footer", "", "--logo="); code != 0 {
		t.Fatalf("set: code %d, stderr %q", code, stderr)
	}
	_, listed, _ = run(t, "notify", "list", "--engine", "system")
	if strings.Contains(listed, "footer=") || strings.Contains(listed, "logo=yes") || !strings.Contains(listed, "sender_name=") {
		t.Fatalf("list = %s", listed)
	}
}

func TestNotifyOwnLookIsRefusedWhenItIsNotValid(t *testing.T) {
	startService(t, allow)
	hook := newReceiver(t, 204)
	text := filepath.Join(t.TempDir(), "logo.png")
	if err := os.WriteFile(text, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr := "qhost" + "@example.test"
	smtp := []string{"notify", "add", "--engine", "system", "mail", "--type", "smtp", "--host", "mail.example.test", "--from", addr, "--to", addr}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"color":      {append(smtp, "--accent-color", "red"), "accent color"},
		"logo file":  {append(smtp, "--logo", text), "PNG or JPEG"},
		"no file":    {append(smtp, "--logo", filepath.Join(t.TempDir(), "gone.png")), "cannot be read"},
		"not smtp":   {[]string{"notify", "add", "--engine", "system", "chat", "--type", "slack", "--footer", "x"}, "smtp channel only"},
		"name break": {append(smtp, "--sender-name", "a\nb"), "sender name"},
	} {
		code, _, stderr := runWithStdin(t, hook.URL+"/x\n", c.args...)
		if code == 0 || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: code %d, stderr %q", name, code, stderr)
		}
	}
}
