package notifier_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestReplaceChangesOneChannelOfAFormat4FileAndWritesFormat5(t *testing.T) {
	dir, path := writeFormat4(t)
	s, err := notifier.OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Get("mail")
	if err != nil {
		t.Fatal(err)
	}
	c.DigestWait = 120
	if err := s.Replace(c); err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 4 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	for _, got := range list {
		want := format4Want[got.Name].wait
		if got.Name == "mail" {
			want = 120
		}
		if got.DigestWait != want {
			t.Errorf("%s: wait %d, want %d", got.Name, got.DigestWait, want)
		}
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `"schema": 5`) {
		t.Fatalf("the file is not written in the newest format: %s", raw)
	}
}

func TestReplaceRefusesAnUnknownChannel(t *testing.T) {
	dir, _ := writeFormat4(t)
	s, _ := notifier.OpenSettings(dir)
	if err := s.Replace(notifier.Channel{Name: "missing", Type: notifier.TypeSlack}); !errors.Is(err, notifier.ErrNotFound) {
		t.Fatalf("replace of a missing channel = %v", err)
	}
}
