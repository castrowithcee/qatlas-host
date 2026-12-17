package profile

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	baseProfile = "format: 1\nupdates:\n  automatic: true\nfirewall:\n  ports:\n    - {port: 22, proto: tcp, reason: demo ssh}\nrecipes:\n  - demo-tool\n"
	roleProfile = "format: 1\nfirewall:\n  ports:\n    - {port: 443, proto: tcp, reason: demo web}\nareas:\n  - deploy\n"
	devProfile  = "format: 1\nrecipes:\n  - other-tool\n"
)

func sourceOf(t *testing.T, e Effective, block string) Source {
	t.Helper()
	for _, s := range e.Blocks {
		if s.Block == block {
			return s
		}
	}
	t.Fatalf("no source for %s in %+v", block, e.Blocks)
	return Source{}
}

func TestMergeHasOneOriginPerBlockAndTheHigherLayerReplacesTheBlock(t *testing.T) {
	e, err := Merge(map[Layer][]byte{LayerBase: []byte(baseProfile), LayerRole: []byte(roleProfile), LayerDeviation: []byte(devProfile)})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range e.Blocks {
		names = append(names, s.Block)
	}
	if want := []string{"firewall", "updates", "recipes", "areas"}; !reflect.DeepEqual(names, want) {
		t.Errorf("blocks %v, want %v, each once and in the order of the template", names, want)
	}
	for block, layer := range map[string]Layer{"updates": LayerBase, "firewall": LayerRole, "areas": LayerRole, "recipes": LayerDeviation} {
		if got := sourceOf(t, e, block).Layer; got != layer {
			t.Errorf("%s comes from %s, want %s", block, got, layer)
		}
	}
	// The role replaces the whole firewall block: the SSH port of the base does not stay.
	ports := sourceOf(t, e, "firewall").Value.(map[string]any)["ports"].([]any)
	if len(ports) != 1 || ports[0].(map[string]any)["port"] != 443 {
		t.Errorf("firewall ports %v, want only the port of the role", ports)
	}
	if got := sourceOf(t, e, "recipes").Value; !reflect.DeepEqual(got, []any{"other-tool"}) {
		t.Errorf("recipes %v, want the list of the deviation alone", got)
	}
}

func TestMergeWithoutAnAssignmentHasNoEffect(t *testing.T) {
	e, err := Merge(nil)
	if err != nil || len(e.Blocks) != 0 {
		t.Fatalf("%+v %v", e, err)
	}
	e, err = Load(filepath.Join(t.TempDir(), "missing"))
	if err != nil || len(e.Blocks) != 0 {
		t.Fatalf("missing folder: %+v %v", e, err)
	}
}

func TestMergeRefusesAnInvalidProfileAsAWholeNamingTheLayerButNoValue(t *testing.T) {
	for name, text := range map[string]string{
		"not yaml":         "format: [",
		"no format":        "updates:\n  automatic: true\n",
		"unknown block":    "format: 1\ndemo:\n  x: 1\n",
		"bad port":         "format: 1\nfirewall:\n  ports:\n    - {port: 99999, reason: demo}\n",
		"password":         "format: 1\nadmin:\n  user: demo-admin\n  keys: [demo-key]\n  password: demo-secret-value\n",
		"newer format":     "format: 99\n",
		"duplicate entry":  "format: 1\nupdates: {automatic: true}\nupdates: {automatic: false}\n",
		"larger than 64 K": "format: 1\n# " + strings.Repeat("x", MaxBytes) + "\n",
	} {
		_, err := Merge(map[Layer][]byte{LayerBase: []byte(baseProfile), LayerRole: []byte(text)})
		if err == nil || !strings.Contains(err.Error(), "role") {
			t.Errorf("%s: got %v, want a refusal naming the layer", name, err)
			continue
		}
		if strings.Contains(err.Error(), "demo-secret-value") {
			t.Errorf("%s: the error quotes a value: %v", name, err)
		}
	}
}

func TestLoadReadsOneFilePerLayer(t *testing.T) {
	dir := t.TempDir()
	for l, text := range map[Layer]string{LayerBase: baseProfile, LayerDeviation: devProfile} {
		if err := os.WriteFile(filepath.Join(dir, l.File()), []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	e, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := sourceOf(t, e, "recipes").Layer; got != LayerDeviation {
		t.Errorf("recipes come from %s", got)
	}
	if got := sourceOf(t, e, "updates").Layer; got != LayerBase {
		t.Errorf("updates come from %s", got)
	}
}

func TestLoadRefusesAnInvalidFileAndALink(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, LayerRole.File()), []byte("format: 1\ndemo: 1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "role") {
		t.Errorf("invalid file: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, LayerRole.File())); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, LayerBase.File()), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Error("a folder in place of the file was read")
	}
}

func TestParseLayer(t *testing.T) {
	for _, l := range Layers {
		if got, err := ParseLayer(string(l)); err != nil || got != l {
			t.Errorf("%s: %v %v", l, got, err)
		}
	}
	for _, bad := range []string{"", "Base", "../base", "roles"} {
		if _, err := ParseLayer(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestListMeaningsNameTheListsOfTheBlocks(t *testing.T) {
	if ListMeanings["firewall"] != ListExact || ListMeanings["recipes"] != ListAtLeast {
		t.Errorf("%v", ListMeanings)
	}
	for block := range ListMeanings {
		found := false
		for _, n := range BlockNames() {
			found = found || n == block
		}
		if !found {
			t.Errorf("%s is no building block", block)
		}
	}
}
