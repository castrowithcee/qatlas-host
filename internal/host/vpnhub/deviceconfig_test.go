package vpnhub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeviceConfigOfCutsTheConfigurationOutOfTheOutput(t *testing.T) {
	conf := "[Interface]\nAddress = 10.99.0.4/24\n\n[Peer]\nPersistentKeepalive = 25\n"
	if got := string(DeviceConfigOf([]byte("reload ok\n" + conf + "done\n"))); got != conf {
		t.Errorf("got %q", got)
	}
	if DeviceConfigOf([]byte("[Interface]\nno end\n")) != nil || DeviceConfigOf([]byte("nothing")) != nil {
		t.Error("found a configuration where there is none")
	}
}

func TestWriteConfigFileNeverOverwritesAndKeepsMode0600(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.conf")
	if err := CheckConfigPath(path); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfigFile(path, []byte("x"), 0, 0); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	if err := WriteConfigFile(path, []byte("y"), 0, 0); err == nil || CheckConfigPath(path) == nil {
		t.Error("overwrote or accepted an existing file")
	}
	if err := CheckConfigPath(filepath.Join(path, "no", "x")); err == nil || !strings.Contains(err.Error(), "folder") && !strings.Contains(err.Error(), "exists") {
		t.Errorf("err %v", err)
	}
}
