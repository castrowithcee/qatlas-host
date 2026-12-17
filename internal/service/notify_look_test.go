package service_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestChannelLogoIsStoredReplacedAndRemovedWithTheChannel(t *testing.T) {
	rcv := newReceiver(t)
	h := startWith(t, nil, withNotify(rcv))
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	addr := "qhost" + "@example.test"
	add := control.NotifyAddArgs{Name: "mail", Type: control.NotifySMTP, Host: "mail.example.test", From: addr, To: []string{addr},
		SenderName: "Example Ops", Logo: b.Bytes()}
	if err := h.call(control.NotifyAddCommand, add, nil); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(h.state, "notify-logos", "mail.img")
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("logo file: %v, %v", info, err)
	}
	if c := listChannel(t, h, "mail"); !c.HasLogo || c.SenderName != "Example Ops" {
		t.Fatalf("channel %+v", c)
	}
	empty := ""
	if c := notifySet(t, h, control.NotifySetArgs{Name: "mail", SenderName: &empty, ClearLogo: true}); c.HasLogo || c.SenderName != "" {
		t.Fatalf("channel %+v", c)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the cleared logo is still stored: %v", err)
	}
	if err := h.call(control.NotifySetCommand, control.NotifySetArgs{Name: "mail", Logo: []byte("not an image")}, nil); err == nil {
		t.Fatal("a bad logo was accepted")
	}
	if err := h.call(control.NotifySetCommand, control.NotifySetArgs{Name: "mail", Logo: b.Bytes()}, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.call(control.NotifyRemoveCommand, control.NotifyNameArgs{Name: "mail"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the logo outlived its channel: %v", err)
	}
}
