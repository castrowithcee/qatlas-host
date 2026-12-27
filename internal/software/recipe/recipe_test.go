package recipe

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/tui"
)

func demo() Recipe {
	return Recipe{
		Name:    "demo-tool",
		Title:   Text{EN: "Demo", DE: "Demo"},
		Summary: Text{EN: "Demo.", DE: "Demo."},
		Settings: []Setting{
			{Key: "name", Kind: tui.FieldText, Default: "x", Label: Text{"L", "L"}, Help: Text{"H", "H"}},
			{Key: "dir", Kind: tui.FieldPath, Label: Text{"L", "L"}, Help: Text{"H", "H"}},
			{Key: "mode", Kind: tui.FieldChoice, Choices: []string{"a", "b"}, Default: "a", Label: Text{"L", "L"}, Help: Text{"H", "H"}},
			{Key: "secret", Kind: tui.FieldMasked, Required: true, Label: Text{"L", "L"}, Help: Text{"H", "H"}},
		},
		Steps:     []Step{Package{Names: []string{"demo-tool"}}, File{Path: "/etc/demo.conf", Template: "t"}},
		Templates: fstest.MapFS{"t": {Data: []byte("{{.name}} {{.mode}}")}},
	}
}

func TestValidateAcceptsADemoRecipe(t *testing.T) {
	if err := demo().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRefusesBadBlocks(t *testing.T) {
	for name, edit := range map[string]func(*Recipe){
		"option-like package":    func(r *Recipe) { r.Steps = []Step{Package{Names: []string{"-oAPT::Foo=1"}}} },
		"no package":             func(r *Recipe) { r.Steps = []Step{File{Path: "/etc/demo.conf", Template: "t"}} },
		"path outside etc":       func(r *Recipe) { r.Steps = append(r.Steps, File{Path: "/usr/bin/x", Template: "t"}) },
		"path with dotdot":       func(r *Recipe) { r.Steps = append(r.Steps, File{Path: "/etc/../usr/x", Template: "t"}) },
		"denied path":            func(r *Recipe) { r.Steps = append(r.Steps, File{Path: "/etc/sudoers.d/x", Template: "t"}) },
		"qhost own path":         func(r *Recipe) { r.Steps = append(r.Steps, File{Path: "/etc/qhost/recipes.json", Template: "t"}) },
		"template path":          func(r *Recipe) { r.Steps = append(r.Steps, File{Path: "/etc/b.conf", Template: "../t"}) },
		"same file twice":        func(r *Recipe) { r.Steps = append(r.Steps, File{Path: "/etc/demo.conf", Template: "t"}) },
		"template with secret":   func(r *Recipe) { r.Templates = fstest.MapFS{"t": {Data: []byte("{{.secret}}")}} },
		"template unknown key":   func(r *Recipe) { r.Templates = fstest.MapFS{"t": {Data: []byte("{{.nope}}")}} },
		"template missing":       func(r *Recipe) { r.Templates = fstest.MapFS{} },
		"bad unit":               func(r *Recipe) { r.Steps = append(r.Steps, Service{Unit: "x; rm"}) },
		"secret with default":    func(r *Recipe) { r.Settings[3].Default = "d" },
		"field kind not offered": func(r *Recipe) { r.Settings[0].Kind = tui.FieldKey },
		"setting twice":          func(r *Recipe) { r.Settings = append(r.Settings, r.Settings[0]) },
		"no German text":         func(r *Recipe) { r.Title.DE = "" },
	} {
		r := demo()
		edit(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestCheckFillsDefaultsAndRefusesBadValues(t *testing.T) {
	r := demo()
	got, err := r.Check(map[string]string{"dir": "/srv/demo"})
	if err != nil || got["name"] != "x" || got["mode"] != "a" || got["dir"] != "/srv/demo" {
		t.Fatalf("%v %v", got, err)
	}
	for name, v := range map[string]map[string]string{
		"unknown key":      {"color": "red"},
		"bad choice":       {"mode": "c"},
		"relative path":    {"dir": "srv"},
		"path with dotdot": {"dir": "/srv/../etc"},
		"newline in text":  {"name": "a\nb"},
		"too long":         {"name": strings.Repeat("x", MaxValueBytes+1)},
	} {
		if _, err := r.Check(v); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := r.RequireSecrets(nil); err == nil {
		t.Error("a missing required secret was accepted")
	}
	if err := r.RequireSecrets(map[string]string{"secret": "x"}); err != nil {
		t.Error(err)
	}
}

type fakeStore map[string]string

func (f fakeStore) Set(n, v string) error { f[n] = v; return nil }
func (f fakeStore) Value(n string) (string, error) {
	if v, ok := f[n]; ok {
		return v, nil
	}
	return "", errors.New("not found")
}

func TestSecretsGoToTheVaultOnly(t *testing.T) {
	r := demo()
	plain, secret := r.SplitSecrets(map[string]string{"name": "n", "secret": "x"})
	if _, ok := plain["secret"]; ok || secret["secret"] != "x" || plain["name"] != "n" {
		t.Fatalf("%v %v", plain, secret)
	}
	store := fakeStore{}
	if err := r.StoreSecrets(store, secret); err != nil || store[SecretName("demo-tool", "secret")] != "x" || len(store) != 1 {
		t.Fatalf("%v %v", store, err)
	}
}

func TestSourceRendersRepoFileWithTheKeyAndRefusesBadInput(t *testing.T) {
	key := "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nQUJD\n-----END PGP PUBLIC KEY BLOCK-----\n"
	s := Source{Name: "demo", RPMBaseURL: "https://repo.example.test/el/$releasever/$basearch", RPMKey: key}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	files, err := s.render(Recipe{}, "dnf", nil)
	if err != nil || len(files) != 2 || files[0].Path != "/etc/yum.repos.d/qhost-demo.repo" || files[1].Path != "/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-demo" {
		t.Fatalf("%v %v", files, err)
	}
	want := Head + "[qhost-demo]\nname=qhost demo\nbaseurl=https://repo.example.test/el/$releasever/$basearch\nenabled=1\ngpgcheck=1\ngpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-demo\n"
	if string(files[0].Content) != want || string(files[1].Content) != key {
		t.Fatalf("%q", files[0].Content)
	}
	if _, err := s.render(Recipe{}, "apt", nil); !errors.Is(err, ErrNoSource) {
		t.Errorf("a dnf-only source rendered for apt: %v", err)
	}
	for name, edit := range map[string]func(*Source){
		"credentials": func(s *Source) { s.RPMBaseURL = "https://user:pw@localhost/el" },
		"extra line":  func(s *Source) { s.RPMBaseURL = "https://repo.example.test/x\ngpgcheck=0" },
		"carriage":    func(s *Source) { s.RPMBaseURL = "https://repo.example.test/x\rgpgcheck=0" },
		"no key":      func(s *Source) { s.RPMKey = "" },
		"bad key":     func(s *Source) { s.RPMKey = key + "rm -rf /\n" },
		"bad name":    func(s *Source) { s.Name = "a\nb" },
	} {
		bad := s
		edit(&bad)
		if bad.validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := (Source{Name: "demo"}).validate(); err == nil {
		t.Error("an empty source was accepted")
	}
}

func TestSourceRendersDeb822WithTheKeyAndRefusesBadInput(t *testing.T) {
	key := "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nQUJD\n-----END PGP PUBLIC KEY BLOCK-----\n"
	s := Source{Name: "demo", URIs: []string{"https://repo.example.test/debian"}, Suites: []string{"bookworm"}, Components: []string{"stable"}, Key: key}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	files, err := s.render(Recipe{}, "apt", nil)
	if err != nil || len(files) != 2 || files[0].Path != "/etc/apt/sources.list.d/qhost-demo.sources" || files[1].Path != "/etc/apt/keyrings/qhost-demo.asc" {
		t.Fatalf("%v %v", files, err)
	}
	want := Head + "Types: deb\nURIs: https://repo.example.test/debian\nSuites: bookworm\nComponents: stable\nSigned-By: /etc/apt/keyrings/qhost-demo.asc\n"
	if string(files[0].Content) != want || string(files[1].Content) != key {
		t.Fatalf("%q", files[0].Content)
	}
	for name, edit := range map[string]func(*Source){
		"file address":     func(s *Source) { s.URIs = []string{"file:///x"} },
		"credentials":      func(s *Source) { s.URIs = []string{"https://user@localhost/debian"} },
		"suite with space": func(s *Source) { s.Suites = []string{"a b"} },
		"extra line":       func(s *Source) { s.Suites = []string{"a\nSigned-By: /x"} },
		"not a key":        func(s *Source) { s.Key = "hello" },
		"key with garbage": func(s *Source) { s.Key = key + "rm -rf /\n" },
	} {
		bad := s
		edit(&bad)
		if bad.validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestRegistryRefusesDuplicatesAndInvalidRecipes(t *testing.T) {
	if _, err := NewRegistry(demo(), demo()); err == nil {
		t.Error("a duplicate recipe was accepted")
	}
	bad := demo()
	bad.Name = "Bad Name"
	if _, err := NewRegistry(bad); err == nil {
		t.Error("an invalid recipe was accepted")
	}
	reg, err := NewRegistry(demo())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Get("demo-tool"); !ok || len(reg.Names()) != 1 || reg.Unknown("x") == nil {
		t.Error("the registry does not answer")
	}
}

func TestStateRoundTripAndRefusals(t *testing.T) {
	st := NewState().With("demo-tool", &Entry{Origin: OriginInstalled, Version: "1", Settings: map[string]string{"a": "b"}})
	data, err := st.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseState(data)
	if err != nil || back.Recipes["demo-tool"].Settings["a"] != "b" {
		t.Fatalf("%v %v", back, err)
	}
	if s, err := ParseState(nil); err != nil || len(s.Recipes) != 0 {
		t.Fatalf("empty file: %v %v", s, err)
	}
	for name, doc := range map[string]string{
		"newer format":  `{"format": 4, "recipes": {}}`,
		"bad schedule":  `{"format": 3, "recipes": {"demo-tool": {"origin": "installed", "unscheduled": [{"timer": "x.service"}]}}}`,
		"unknown field": `{"format": 1, "recipes": {}, "extra": 1}`,
		"bad origin":    `{"format": 1, "recipes": {"demo-tool": {"origin": "root"}}}`,
		"bad name":      `{"format": 1, "recipes": {"../x": {"origin": "installed"}}}`,
		"relative file": `{"format": 2, "recipes": {}, "files": {"x": {"sha256": "` + sum(nil) + `"}}}`,
		"bad file hash": `{"format": 2, "recipes": {}, "files": {"/etc/x": {"sha256": "1"}}}`,
		"not json":      `nope`,
	} {
		if _, err := ParseState([]byte(doc)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

type fakeReader map[string]string

func (f fakeReader) Installed(_ context.Context, names []string) (map[string]string, error) {
	out := map[string]string{}
	for _, n := range names {
		if v, ok := f[n]; ok {
			out[n] = v
		}
	}
	return out, nil
}

func TestDetectReadsLive(t *testing.T) {
	r := demo()
	r.Steps = []Step{Package{Names: []string{"demo-tool", "demo-extra"}}}
	led := NewState().With("demo-tool", &Entry{Origin: OriginTakenOver})
	for name, tc := range map[string]struct {
		host  fakeReader
		state State
		want  Status
		stale bool
	}{
		"missing":            {fakeReader{}, NewState(), Missing, false},
		"foreign":            {fakeReader{"demo-tool": "1", "demo-extra": "1"}, NewState(), Foreign, false},
		"partly there":       {fakeReader{"demo-tool": "1"}, NewState(), Partial, false},
		"taken over":         {fakeReader{"demo-tool": "1", "demo-extra": "1"}, led, TakenOver, false},
		"listed but gone":    {fakeReader{}, led, Missing, true},
		"listed and partial": {fakeReader{"demo-tool": "1"}, led, Partial, false},
	} {
		d, err := Detect(context.Background(), tc.host, r, tc.state)
		if err != nil || d.Status != tc.want || d.Stale != tc.stale {
			t.Errorf("%s: %+v %v", name, d, err)
		}
	}
}

func TestDetectKnowsAnotherBuildOfTheTool(t *testing.T) {
	r := Recipe{Name: "demo-tool", Steps: []Step{Package{Names: []string{"demo-ce", "demo-cli"}}}, Others: [][]string{{"demo-distro"}}}
	for name, c := range map[string]struct {
		have map[string]string
		want Status
	}{
		"missing":        {nil, Missing},
		"other build":    {map[string]string{"demo-distro": "1"}, Foreign},
		"own build":      {map[string]string{"demo-ce": "1", "demo-cli": "1"}, Foreign},
		"part of own":    {map[string]string{"demo-ce": "1"}, Partial},
		"other and part": {map[string]string{"demo-distro": "1", "demo-ce": "1"}, Foreign},
	} {
		if d, err := Detect(context.Background(), fakeReader(c.have), r, NewState()); err != nil || d.Status != c.want {
			t.Errorf("%s: %+v %v", name, d, err)
		}
	}
	st := NewState().With("demo-tool", &Entry{Origin: OriginTakenOver})
	if d, _ := Detect(context.Background(), fakeReader{"demo-distro": "1"}, r, st); d.Status != TakenOver {
		t.Errorf("taken over: %+v", d)
	}
}

func TestMinVersionIsDetected(t *testing.T) {
	r := Recipe{Name: "demo", Steps: []Step{Package{Names: []string{"demo"}}}, MinVersions: map[string]string{"demo": "0.12.0"}}
	for ver, old := range map[string]bool{
		"0.14.0-1": false, "0.12.0": false, "0.11.9-3": true, "1:0.16.4-2ubuntu0.24.04.3": false,
		"0.9": true, "1.0": false, "0.12": false, "garbage": true, "": true, "99999999999999999999.1": false,
		"0.12.0~rc1": false, "0:0.11.0-1": true,
	} {
		d, err := Detect(context.Background(), fakeReader{"demo": ver}, r, NewState())
		if err != nil {
			t.Fatal(err)
		}
		if _, got := d.TooOld["demo"]; got != old {
			t.Errorf("version %q: too old is %v, want %v", ver, got, old)
		}
	}
	ok := Recipe{Name: "demo", Title: Text{"D", "D"}, Summary: Text{"D", "D"}, Steps: r.Steps, MinVersions: r.MinVersions}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{{"other": "1.0"}, {"demo": "1.x"}, {"demo": ""}} {
		ok.MinVersions = bad
		if err := ok.Validate(); err == nil {
			t.Errorf("minimum %v was accepted", bad)
		}
	}
}
