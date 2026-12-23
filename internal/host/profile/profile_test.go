package profile

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
	"golang.org/x/crypto/ssh"
)

// testKey makes a fresh public key at run time, so no key text is kept in the repository.
func testKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

func statuses(r Report) map[string]Status {
	m := map[string]Status{}
	for _, e := range r.Entries {
		m[e.Name] = e.Status
	}
	return m
}

func TestValidEntriesOfBlocksWithoutPlannerAreNotSupportedYet(t *testing.T) {
	doc := "format: 1\nadmin:\n  user: alice\n  keys: [\"" + testKey(t) + "\"]\nssh:\n  harden: true\n  port: random\n" +
		"firewall:\n  ports:\n    - {port: 443, reason: web}\nupdates:\n  automatic: true\nrecipes: [example-recipe]\nareas: [deploy]\n"
	r, err := Check([]byte(doc), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Entries) != 6 || !r.Fits() {
		t.Fatalf("report = %+v", r)
	}
	for _, e := range r.Entries {
		want := StatusUnsupported
		if e.Name == "updates" || e.Name == "recipes" || e.Name == "areas" {
			want = StatusFits
		}
		if e.Status != want {
			t.Errorf("%s: %s %s", e.Name, e.Status, e.Message)
		}
	}
}

func TestInvalidEntriesAreNamedWithoutTheirValues(t *testing.T) {
	secret := "hunter2-example-only"
	doc := "format: 1\nadmin:\n  user: Not Valid\n  keys: [" + secret + "]\n  extra: " + secret + "\nssh:\n  port: 0\n" +
		"firewall:\n  ports:\n    - {port: 70000}\nupdates: " + secret + "\nunknown: 1\nareas: [" + secret + "]\n"
	r, err := Check([]byte(doc), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Fits() {
		t.Fatal("must not fit")
	}
	for name, s := range statuses(r) {
		if s != StatusInvalid {
			t.Errorf("%s: %s", name, s)
		}
	}
	for _, e := range r.Entries {
		if strings.Contains(e.Message, secret) || strings.Contains(e.Name, secret) {
			t.Errorf("value in message: %q", e.Message)
		}
	}
}

func TestPasswordOnlyInASetupFileAndNeverEchoed(t *testing.T) {
	pw := "correct-horse-example-only"
	doc := "format: 1\nadmin:\n  user: alice\n  keys: [\"" + testKey(t) + "\"]\n  password: " + pw + "\n"
	plain, err := Check([]byte(doc), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if plain.Entries[0].Status != StatusInvalid || !strings.Contains(plain.Entries[0].Message, "setup file") {
		t.Fatalf("plain: %+v", plain.Entries[0])
	}
	setup, err := Check([]byte(doc), Options{Setup: true})
	if err != nil || setup.Entries[0].Status != StatusUnsupported {
		t.Fatalf("setup: %+v %v", setup, err)
	}
	for _, r := range []Report{plain, setup} {
		if strings.Contains(r.Entries[0].Message, pw) {
			t.Fatal("password in output")
		}
	}
	// A wrong-typed password and a broken file must not quote it either.
	for _, d := range []string{"format: 1\nadmin:\n  password: [" + pw + "]\n", "format: 1\nadmin: [" + pw + ", {\n", "format: " + pw + "\n"} {
		r, err := Check([]byte(d), Options{Setup: true})
		var text string
		if err != nil {
			text = err.Error()
		}
		for _, e := range r.Entries {
			text += e.Message
		}
		if strings.Contains(text, pw) {
			t.Fatalf("password echoed for %q: %s", d, text)
		}
	}
}

func TestFormatVersionIsChecked(t *testing.T) {
	for doc, want := range map[string]string{
		"admin: {}\n":            "no format version",
		"format: 2\n":            "newer",
		"format: 0\n":            "whole number",
		"format: one\n":          "whole number",
		"- a\n":                  "mapping",
		"format: 1\n---\na: b\n": "more than one",
		"format: 1\na: &x 1\n":   "anchors",
		"":                       "not valid YAML",
	} {
		_, err := Check([]byte(doc), Options{})
		if !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", doc, err, want)
		}
	}
	if _, err := Check([]byte("format: 1\n"), Options{}); err != nil {
		t.Fatal(err)
	}
}

func TestOversizedFileIsRefused(t *testing.T) {
	_, err := Check([]byte("format: 1\n#"+strings.Repeat("x", MaxBytes)), Options{})
	if !errors.Is(err, ErrFormat) || !strings.Contains(err.Error(), "larger") {
		t.Fatal(err)
	}
}

func TestDuplicateEntryAndFieldAreInvalid(t *testing.T) {
	r, err := Check([]byte("format: 1\nupdates: {automatic: true}\nupdates: {automatic: false}\nssh: {harden: true, harden: false}\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := statuses(r); got["updates"] != StatusInvalid || got["ssh"] != StatusInvalid {
		t.Fatalf("%+v", r)
	}
}

func TestTemplatesAreFillableInBothLanguages(t *testing.T) {
	for _, lang := range Languages {
		text, err := Template(lang)
		if err != nil {
			t.Fatal(err)
		}
		// Unfilled, the placeholder key is refused.
		if r, err := Check([]byte(text), Options{}); err != nil || r.Fits() {
			t.Fatalf("%s: unfilled template: %+v %v", lang, r, err)
		}
		i := strings.Index(text, `"<`)
		j := strings.Index(text[i:], "\n")
		filled := text[:i] + `"` + testKey(t) + `"` + text[i+j:]
		r, err := Check([]byte(filled), Options{})
		if err != nil || !r.Fits() {
			t.Fatalf("%s: filled template: %+v %v", lang, r, err)
		}
		// The password line, uncommented, fits only as a setup file.
		withPw := strings.Replace(filled, "# password:", "password:", 1)
		if r, _ := Check([]byte(withPw), Options{}); r.Fits() {
			t.Fatalf("%s: password accepted outside a setup file", lang)
		}
		if r, _ := Check([]byte(withPw), Options{Setup: true}); !r.Fits() {
			t.Fatalf("%s: password refused in a setup file: %+v", lang, r)
		}
	}
	if _, err := Template("fr"); err == nil {
		t.Fatal("unknown language accepted")
	}
}

func TestTemplatesNameEveryBlock(t *testing.T) {
	for _, lang := range Languages {
		text, _ := Template(lang)
		for _, n := range BlockNames() {
			if !strings.Contains(text, n+":") {
				t.Errorf("%s template lacks %s", lang, n)
			}
		}
	}
}

type fakeBlock struct{ adminBlock }

func (fakeBlock) Name() string                           { return "fake" }
func (fakeBlock) Read(context.Context, Env) (any, error) { return nil, nil }
func (fakeBlock) Compare(*yaml.Node, any) []string       { return nil }
func (fakeBlock) Plan(context.Context, Env, *yaml.Node, any) ([]Step, error) {
	return nil, nil
}

func TestBlockWithPlannerFits(t *testing.T) {
	root, err := parseRoot([]byte("fake: {user: alice, keys: [" + testKey(t) + "]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	e := readBlocks(root, Options{}, []Block{fakeBlock{}})
	if len(e) != 1 || e[0].Status != StatusFits {
		t.Fatalf("%+v", e)
	}
}

func TestUnknownRecipeIsRefusedOnlyWhereAsked(t *testing.T) {
	data := []byte("format: 1\nrecipes: [docker, demo-tool]\n")
	r, err := Check(data, Options{KnownRecipes: true})
	if err != nil || r.Fits() || !strings.Contains(r.Entries[0].Message, `recipes[1]: "demo-tool" is not a recipe`) {
		t.Fatalf("%v %+v", err, r.Entries)
	}
	if r, err = Check(data, Options{}); err != nil || !r.Fits() {
		t.Fatalf("a stored profile: %v %+v", err, r.Entries)
	}
}
