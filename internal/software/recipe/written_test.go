package recipe

import (
	"strings"
	"testing"
)

func TestStateOfThePreviousReleaseIsReadAndWrittenInTheNewForm(t *testing.T) {
	old := `{"format": 1, "recipes": {"demo-tool": {"origin": "installed", "settings": {"a": "b"}}}}`
	st, err := ParseState([]byte(old))
	if err != nil || st.Recipes["demo-tool"].Settings["a"] != "b" || st.Files != nil {
		t.Fatalf("%+v %v", st, err)
	}
	st.Files = map[string]Written{"/etc/demo.conf": Images{}.Mark("/etc/demo.conf", []byte("x\n"))}
	data, err := st.Marshal()
	if err != nil || !strings.Contains(string(data), `"format": 2`) {
		t.Fatalf("%s %v", data, err)
	}
	back, err := ParseState(data)
	if err != nil || back.Files["/etc/demo.conf"].SHA256 != sum([]byte("x\n")) {
		t.Fatalf("%+v %v", back, err)
	}
}

func TestStateKeepsTheFilesOfARemovedPackageAndDropsThoseOfAStack(t *testing.T) {
	st := NewState()
	st.Files = map[string]Written{"/etc/demo.conf": {}, StackDir("demo-box") + "/compose.yaml": {}, StackDir("demo-box2") + "/compose.yaml": {}}
	if got := st.With("demo-tool", nil).With("demo-box", nil).Files; len(got) != 2 || len(st.Files) != 3 {
		t.Errorf("%v, before %v", got, st.Files)
	}
}

func TestFormsAreTheHeadsOfEarlierReleases(t *testing.T) {
	const body = "x = 1\n"
	want := map[string]bool{
		Head + body:                    true,
		"# Written by qhost.\n" + body: true,
		"# Written by qhost. Changes here are overwritten the next time qhost applies its settings.\n" + body: true,
		body: true,
	}
	for _, f := range Forms([]byte(Head + body)) {
		if !want[string(f)] {
			t.Errorf("unexpected form %q", f)
		}
		delete(want, string(f))
	}
	if len(want) != 0 || len(Forms([]byte(body))) != 1 {
		t.Errorf("missing forms %v", want)
	}
}
