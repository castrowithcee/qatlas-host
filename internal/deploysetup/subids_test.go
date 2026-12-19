package deploysetup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

func TestTheIDsOfAnEngineMustBeThoseTheSystemGivesItsUser(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	users := "root:x:0:0::/root:/bin/sh\nalice:x:1200:1201::/home/alice:/bin/sh\nbob:x:1300:1300::/home/bob:/bin/sh\nstray:x:500005:500005::/:/bin/sh\n"
	for name, content := range map[string]string{
		"passwd": users,
		"group":  "root:x:0:\nalice:x:1201:\nbob:x:1300:\n",
		"subuid": "alice:300000:65536\n1200:400000:10\nbob:500000:65536\n",
		"subgid": "alice:300000:65536\nbob:500000:65536\n",
	} {
		if err := os.WriteFile(filepath.Join(root, "etc", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := Host{Root: root}
	check := func(user, uid, gid string) error {
		u, err1 := idmap.ParseArg(uid)
		g, err2 := idmap.ParseArg(gid)
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		return h.CheckEngineIDs(user, u, g)
	}
	const group = "0:1201:1,1:300000:65536"
	if err := check("alice", "0:1200:1,1:300000:65536,65537:400000:10", group); err != nil {
		t.Error(err)
	}
	for name, c := range map[string][3]string{
		"root of the host":       {"alice", "0:0:1", group},
		"another user":           {"alice", "0:1300:1", group},
		"a range of another":     {"alice", "0:1200:1,1:500000:10", group},
		"beyond the range":       {"alice", "0:1200:1,1:300000:65537", group},
		"an account in between":  {"alice", "0:1200:1,1:1300:1", group},
		"the user as the group":  {"alice", "0:1200:1", "0:1200:1"},
		"no such user":           {"carol", "0:1200:1", group},
		"root as the user":       {"root", "0:1200:1", group},
		"an account in subuid":   {"bob", "0:1300:1,1:500000:65536", "0:1300:1"},
		"no root in the mapping": {"alice", "1:300000:65536", group},
	} {
		if err := check(c[0], c[1], c[2]); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := check("bob", "0:1300:1,1:500000:65536", "0:1300:1"); err == nil || !strings.Contains(err.Error(), "stray") {
		t.Errorf("the account in the range is not named: %v", err)
	}
}
