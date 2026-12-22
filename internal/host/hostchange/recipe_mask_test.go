package hostchange

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// maskValue is a made-up value that looks like nothing in particular, so only its place gives it away.
func maskValue(name string) string {
	return "v" + strings.ReplaceAll(sha256Hex([]byte(name)), "0", "x")[:9]
}

func TestMaskHidesWhatMayBeSecret(t *testing.T) {
	v, long := maskValue(t.Name()), sha256Hex([]byte(t.Name()))
	for name, tc := range map[string]struct{ path, text string }{
		"secret name":          {"/etc/x.conf", "db_password = " + v},
		"name after the value": {"/etc/x.conf", "x: " + v + " # password"},
		"no separator":         {"/etc/x.conf", v + " is the token"},
		"argument":             {"/x/compose.yaml", "    command: [\"--token\", \"" + v + "\"]"},
		"block":                {"/x/compose.yaml", "    secret: |\n      line = " + v + "\n\n      " + v},
		"environment list":     {"/x/compose.yaml", "    environment:\n      - PLAIN=" + v},
		"environment map":      {"/x/compose.yaml", "    environment:\n      PLAIN: " + v},
		"env variable":         {"/x/.env", "PLAIN=" + v},
		"env comment":          {"/x/.env", "# was " + v},
		"env continued":        {"/x/demo.env", "PLAIN=\"a\n" + v + "\""},
		"login in a URL":       {"/x/.env", "KNOWN=https://demo:" + v + "@example.test/"},
		"private key":          {"/etc/x.conf", "-----BEGIN DEMO " + "PRIVATE KEY-----\n" + v + "\n-----END DEMO " + "PRIVATE KEY-----"},
		"long token":           {"/etc/x.conf", "x " + long},
		"known secret":         {"/etc/x.conf", "x " + strings.ToUpper(v)},
	} {
		got := strings.Join(maskLines(tc.path, []byte(tc.text), []byte("KNOWN=1\n"), []string{strings.ToUpper(v)}), "\n")
		if strings.Contains(strings.ToLower(got), v) || strings.Contains(got, long) || !strings.Contains(got, hiddenValue) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestMaskShowsWhatIsNotSecret(t *testing.T) {
	const ours = "# the token stays in secrets.env\n  token: none\n"
	text := ours + "limit = 7\n    image: acme/app:1.2.0@sha256:" + sha256Hex(nil) + "\n    - /srv/demo/data-2030/of/the/app:/data\n"
	if got := strings.Join(maskLines("/x/compose.yaml", []byte(text), []byte(ours), nil), "\n"); got != text {
		t.Errorf("%s", got)
	}
	if got := maskLines("/x/.env", []byte("URL=https://example.test"), []byte("URL=https://example.org\n"), nil); got[0] != "URL=https://example.test" {
		t.Errorf("a variable of qhost: %v", got)
	}
}

func TestASecretEnteredByHandShowsNowhere(t *testing.T) {
	const box, env = "srv/stacks/image-box/", "srv/stacks/image-box/.env"
	v, other := maskValue("entered"), maskValue("stored")
	w := newImageWorld(t)
	w.write(box+"secrets.env", "TOKEN='"+other+"'\n")
	w.write(env, w.file(env)+"PLAIN="+v+"\n")
	w.write(box+"compose.yaml", w.file(box+"compose.yaml")+"# "+other+"\n")
	_, err := w.apply(ActionRecipeConfigure, imageStack)
	var ref *RefusedError
	if !errors.As(err, &ref) || len(ref.Changed) != 2 {
		t.Fatalf("%v", err)
	}
	report, _ := json.Marshal(ref)
	args := []string{imageStack, "mode=loud", ref.Changed[0].Option(), ref.Changed[1].Option()}
	w.runner.Exec = &meddler{w: w, step: stepFileWrite, do: func() { w.write(env, w.file(env)+"MORE="+v+"\n") }}
	failed, err := w.apply(ActionRecipeConfigure, args...)
	if err != nil || failed.Entry.Result == ResultApplied {
		t.Fatalf("%v %+v", err, failed.Entry)
	}
	failed.Entry.Previous = nil // the content is in the journal, which only root reads
	entry, _ := json.Marshal(failed.Entry)
	state, _ := os.ReadFile(recipeStatePath)
	preview, err := w.runner.Registry.Preview(ActionRecipeConfigure, args)
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"refusal": string(report), "error": ref.Error(), "entry": string(entry), "state": string(state),
		"preview": preview.Sentence + commandLines(preview)} {
		if strings.Contains(text, v) || strings.Contains(text, other) {
			t.Errorf("the %s shows a secret: %s", name, text)
		}
	}
}
