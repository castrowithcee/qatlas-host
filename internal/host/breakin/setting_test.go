package breakin

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSettingIsOffUntilRootSwitchesItOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "etc", "break-in-reaction.json")
	uid := uint32(os.Getuid())
	want := func(name string, on bool, long time.Duration, fails bool) {
		t.Helper()
		s, err := ReadSetting(path, uid)
		if s.On != on || s.BlockTime != long || (err != nil) != fails {
			t.Errorf("%s: %+v, %v", name, s, err)
		}
	}
	want("no folder", false, DefaultBlockTime, false)
	if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	want("no file", false, DefaultBlockTime, false)
	write := func(content string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	on := string(Setting{On: true, BlockTime: 2 * time.Hour}.Content())
	write(on, 0o640)
	want("on", true, 2*time.Hour, false)
	write(on, 0o660)
	want("writable by the group", false, DefaultBlockTime, true)
	for name, content := range map[string]string{
		"above the limit":  `{"format":1,"enabled":true,"block_seconds":86401}`,
		"overflow":         `{"format":1,"enabled":true,"block_seconds":9223372036854775807}`,
		"no time":          `{"format":1,"enabled":true}`,
		"negative":         `{"format":1,"enabled":true,"block_seconds":-60}`,
		"a newer format":   `{"format":2,"enabled":true,"block_seconds":3600}`,
		"an unknown field": `{"format":1,"enabled":true,"block_seconds":3600,"command":"x"}`,
		"no JSON":          `on`,
	} {
		write(content, 0o640)
		want(name, false, DefaultBlockTime, true)
	}
	if err := os.Rename(path, path+".real"); err != nil {
		t.Fatal(err)
	}
	write(on, 0o640)
	if _, err := ReadSetting(path, uid+1); err == nil {
		t.Error("a file of another user counts")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".real", path); err != nil {
		t.Fatal(err)
	}
	want("a link", false, DefaultBlockTime, true)
}
