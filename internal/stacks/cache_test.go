package stacks

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// cacheTree is a working copy whose stack shop uses every kind of file a reading rests on.
func cacheTree(t *testing.T) (root string, write func(rel, text string)) {
	t.Helper()
	root = t.TempDir()
	write = func(rel, text string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("blog/compose.yaml", "services:\n  app:\n    image: demo/blog:1.0.0\n")
	write("shop/compose.yaml", "include:\n  - parts/db.yaml\nservices:\n  web:\n    image: demo/shop:${V}\n    volumes:\n      - ./data/web:/data\n      - ../shared:/shared:ro\n")
	write("shop/.env", "V=1.0.0\n")
	write("shop/parts/db.yaml", "services:\n  db:\n    image: demo/db:1.0.0\n    env_file: one.env\n")
	return root, write
}

// late is a cache on a clock far ahead, so that no file counts as just changed.
func late() *Cache {
	return &Cache{now: func() time.Time { return time.Now().Add(time.Hour) }}
}

func TestTheCacheSeesEveryChangeAReadingRestsOn(t *testing.T) {
	root, write := cacheTree(t)
	c := late()
	same := func(step string) {
		t.Helper()
		got, err := c.LoadKnown(root, nil)
		if err != nil {
			t.Fatal(err)
		}
		want, err := Load(root)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("after %s: %+v, want %+v, %v", step, got, want, err)
		}
	}
	same("the first reading")
	for _, step := range []struct {
		name string
		do   func()
	}{
		{"nothing", func() {}},
		{"a version", func() { write("shop/.env", "V=1.0.1\n") }},
		{"an included file", func() {
			write("shop/parts/db.yaml", "services:\n  db:\n    image: demo/db:1.0.0\n    env_file: two.env\n")
		}},
		{"a new data folder", func() { write("shop/data/web/index.html", "x") }},
		{"a new shared folder", func() { write("shared/file", "x") }},
		{"an override file", func() { write("shop/compose.override.yaml", "services:\n  web:\n    ports: [\"8080:80\"]\n") }},
		{"settings", func() { write(SettingsPath("shop"), "version: 2\nupdate:\n  mode: manual\n") }},
		{"changed settings", func() { write(SettingsPath("shop"), "version: 2\nupdate:\n  mode: automatic\n") }},
		{"settings with their own files", func() {
			write("shop/extra.yaml", "name: shop\nservices:\n  web:\n    image: demo/shop:${V}\n")
			write(SettingsPath("shop"), "version: 2\ncompose:\n  files: [extra.yaml]\n")
		}},
		{"another project name", func() { write("shop/compose.yaml", "name: store\nservices:\n  web:\n    image: demo/shop:${V}\n") }},
		{"a broken file", func() { write("shop/compose.yaml", "services: [") }},
		{"no settings", func() { _ = os.Remove(filepath.Join(root, SettingsPath("shop"))) }},
		{"a mended file", func() { write("shop/compose.yaml", "services:\n  web:\n    image: demo/shop:${V}\n") }},
		{"a removed stack", func() { _ = os.RemoveAll(filepath.Join(root, "blog")) }},
	} {
		step.do()
		same(step.name)
		same(step.name + ", read again")
	}
}

func TestTheCacheParsesAnUnchangedStackOnce(t *testing.T) {
	root, _ := cacheTree(t)
	c := late()
	for range 2 {
		if _, err := c.LoadKnown(root, nil); err != nil {
			t.Fatal(err)
		}
	}
	first := c.stacks["shop"].stack.Env
	list, err := c.LoadKnown(root, nil)
	if err != nil || len(list) != 2 || reflect.ValueOf(list[1].Env).Pointer() != reflect.ValueOf(first).Pointer() {
		t.Fatalf("the stack was read again: %v, %v", list, err)
	}
}

func TestTheCacheKeepsNoFileThatJustChanged(t *testing.T) {
	root, _ := cacheTree(t)
	var c Cache
	if _, err := c.LoadKnown(root, nil); err != nil || len(c.stacks) != 0 {
		t.Fatalf("kept %d stacks, %v", len(c.stacks), err)
	}
}
