package gitrepo

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func TestUnfitPathsJudgesLikeACommit(t *testing.T) {
	dir := t.TempDir()
	pem := "-----BEGIN " + "PRIVATE KEY-----\n"
	for name, text := range map[string]string{
		"web/.env": "WEB_VERSION=1.2.3\n", "web/mail.env": "MAIL_PASSWORD=example\n", "web/notes.txt": "MAIL_PASSWORD=example\n",
		"web/conf/tls.txt": pem, "web/conf/secrets.env": "", "README.md": "demo\n",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("notes.txt", filepath.Join(dir, "web/link")); err != nil {
		t.Fatal(err)
	}
	paths := []string{"web/.env", "web/mail.env", "web/notes.txt", "web/conf/tls.txt", "web/conf/secrets.env", "README.md",
		"web/link", "web/gone.txt", "gone/compose.yaml", "web/sub/"}
	for local, want := range map[bool]map[string]Unfit{
		false: {"web/mail.env": UnfitSecret, "web/conf/tls.txt": UnfitSecret, "web/conf/secrets.env": UnfitSecret,
			"web/link": UnfitNotRegular, "web/sub/": UnfitNotRegular},
		// Nothing of a local folder is pushed, so nothing is scanned.
		true: {"web/link": UnfitNotRegular, "web/sub/": UnfitNotRegular},
	} {
		r := &Repo{dir: dir, cfg: Config{Local: local}}
		if got, err := r.UnfitPaths(paths); err != nil || !maps.Equal(got, want) {
			t.Errorf("local %v: %v, %v, want %v", local, got, err, want)
		}
	}
}
