package ownermap

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveGivesTheNumbersOfTheNewHost(t *testing.T) {
	s := Shift{From: ns(t, "0:1000:1,1:100000:65536", "0:1000:1,1:200000:65536"), To: ns(t, "0:1200:1,1:300000:1000", "0:1300:1,1:400000:65536")}
	got, err := s.Move(Owners{UID: 1000, GID: 200098, ACL: namedACL(100032, 200098)})
	if err != nil || got.UID != 1200 || got.GID != 400098 || !bytes.Equal(got.ACL, namedACL(300032, 400098)) || got.DefaultACL != nil {
		t.Errorf("%+v, %v", got, err)
	}
	for want, o := range map[string]Owners{
		"user ID 0 is outside":                           {UID: 0, GID: 1000},
		"group ID 27 is outside":                         {UID: 1000, GID: 27},
		"does not fit":                                   {UID: 102000, GID: 1000},
		"user ID -1 is none":                             {UID: -1, GID: 1000},
		"user ID 7 is outside":                           {UID: 1000, GID: 1000, DefaultACL: namedACL(7, 1000)},
		"not in a form":                                  {UID: 1000, GID: 1000, ACL: []byte{0}},
		"user ID 4294967296 is none":                     {UID: 1 << 32, GID: 1000},
		"group ID 4294967295 is outside the range of th": {UID: 1000, GID: 1<<32 - 1},
	} {
		if _, err := s.Move(o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v", o, err)
		}
	}
	if err := s.From.Holds(Owners{UID: 1000, GID: 265535}); err != nil {
		t.Error(err)
	}
	if err := s.From.Holds(Owners{UID: 1001, GID: 1000}); err == nil {
		t.Error("a number of nobody in the range was held")
	}
}

func TestProblemsNameEachNumberOnceAndHowManyMore(t *testing.T) {
	n := ns(t, "0:1000:1", "0:1000:1")
	var p Problems
	for i := range 30 {
		for range 2 {
			p.Add(n.Holds(Owners{UID: 5000 + i, GID: 1000}), "stack/data")
		}
	}
	p.Add(nil, "fine")
	if l := p.List(); len(l) != maxProblems+1 || l[maxProblems] != "and 10 more" || !strings.Contains(l[0], "user ID 5000") || !strings.Contains(p.Err().Error(), "for example stack/data") {
		t.Errorf("%q", l)
	}
}

func TestStripWithdrawAndPrune(t *testing.T) {
	base := realTemp(t)
	dir := filepath.Join(base, "shop")
	for _, f := range []string{".git/config", ".qatlas/qhost/shop.yaml", "data/rows", "compose.yaml"} {
		write(t, filepath.Join(dir, f), "x", 0o600)
	}
	if err := Strip(dir); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 2 {
		t.Errorf("left: %v", left)
	}
	write(t, filepath.Join(dir+Withdrawn, "old"), "x", 0o600)
	if err := Withdraw(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); err == nil {
		t.Error("the folder still has its name")
	}
	if left, _ := os.ReadDir(dir + Withdrawn); len(left) != 2 {
		t.Errorf("withdrawn: %v", left)
	}
	if err := Withdraw(dir); err == nil {
		t.Error("a folder that is gone was withdrawn")
	}
	write(t, filepath.Join(base, "keep"), "x", 0o600)
	empty := filepath.Join(base, "a", "b")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{empty, filepath.Dir(empty), base, filepath.Join(base, "gone")} {
		if err := Prune(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := os.Lstat(filepath.Dir(empty)); err == nil {
		t.Error("an empty folder stayed")
	}
	if _, err := os.Lstat(base); err != nil {
		t.Error("a folder that is not empty went")
	}
}
