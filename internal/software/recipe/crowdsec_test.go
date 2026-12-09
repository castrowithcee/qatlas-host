package recipe

import (
	"crypto/rand"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/tui"
)

func crowdsecDemo() Recipe {
	r := demo()
	r.Settings = append(r.Settings, Setting{Key: "watch", Kind: tui.FieldChoice, Choices: []string{"ssh"}, Default: "ssh", Label: Text{"L", "L"}, Help: Text{"H", "H"}})
	r.Steps = append(r.Steps, CrowdSecCollections{Setting: "watch"}, CrowdSecReader{})
	return r
}

func TestCrowdSecStepsValidateAgainstTheSettings(t *testing.T) {
	if err := crowdsecDemo().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*Recipe){
		"no setting":         func(r *Recipe) { r.Steps = append(r.Steps, CrowdSecCollections{Setting: "nope"}) },
		"not a choice":       func(r *Recipe) { r.Steps = append(r.Steps, CrowdSecCollections{Setting: "name"}) },
		"choice not in list": func(r *Recipe) { r.Settings[4].Choices = []string{"ssh", "web"} },
	} {
		r := crowdsecDemo()
		edit(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if got := (CrowdSecCollections{Setting: "watch"}).Collections(map[string]string{"watch": "ssh"}); !slices.Equal(got, []string{"crowdsecurity/sshd"}) {
		t.Fatalf("collections %v", got)
	}
	if !IsCrowdSecCollection("crowdsecurity/sshd") || IsCrowdSecCollection("crowdsecurity/other") {
		t.Fatal("the table of collections is not what the check reads")
	}
}

func TestMadeSecretsGoToTheVaultButAreNoSettings(t *testing.T) {
	r := crowdsecDemo()
	key := rand.Text()
	if !slices.Equal(r.MadeSecrets(), []string{CrowdSecReaderKey}) || !r.IsVaultKey(CrowdSecReaderKey) || !r.IsVaultKey("secret") || r.IsVaultKey("name") {
		t.Fatalf("made secrets %v", r.MadeSecrets())
	}
	// A person never gives a made secret: the check of the given settings refuses it.
	if err := r.CheckSecrets(map[string]string{CrowdSecReaderKey: key}); err == nil {
		t.Fatal("a made secret was taken as a setting")
	}
	if err := r.CheckStoredSecrets(map[string]string{CrowdSecReaderKey: key, "secret": "x"}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{{CrowdSecReaderKey: ""}, {CrowdSecReaderKey: "a\nb"}, {"name": "x"}} {
		if err := r.CheckStoredSecrets(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	store := fakeStore{}
	if err := r.StoreSecrets(store, map[string]string{CrowdSecReaderKey: key, "name": "x"}); err != nil ||
		store[SecretName("demo-tool", CrowdSecReaderKey)] != key || len(store) != 1 {
		t.Fatalf("%d entries, %v", len(store), err)
	}
}
