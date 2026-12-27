package tui

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func (m *Model) credentialForm() *settingsForm {
	return m.newSettingsForm(formCred, textTitleCred, []kittui.FormField{
		{ID: "kind", Kind: kittui.FieldChoice, Label: textFieldCredKind, Hint: textHintCredKind,
			Choices: []kittui.Choice{choice(credRegistry, textKindRegistry), choice(credGitHub, textKindGitHub)}},
		textField("host", textFieldRegistryHost, textHintRegistryHost, ""),
		textField("user", textFieldRegistryUser, textHintRegistryUser, ""),
		maskedField("token", textFieldToken, textHintToken),
	})
}

// The kinds of credential the form offers: the two names qhost reads.
const (
	credRegistry = "registry"
	credGitHub   = "github"
	// githubCredential is the name of the token for the changelogs.
	githubCredential = "github.com"
)

// dockerHubHosts are the names under which Docker Hub is entered; its credential is registry.docker.io.
var dockerHubHosts = map[string]bool{"docker.io": true, "index.docker.io": true, "registry-1.docker.io": true}

var registryHostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$`)

// registryCredentialName is the name of the credential that holds the login for a registry host: "registry."
// and the host in lower case, a port colon written as '-'; Docker Hub is registry.docker.io. ok is false for
// text that is no host.
func registryCredentialName(host string) (name string, ok bool) {
	host = strings.ToLower(strings.TrimSpace(host))
	if !registryHostRe.MatchString(host) {
		return "", false
	}
	if dockerHubHosts[host] {
		host = "docker.io"
	}
	name = "registry." + strings.ReplaceAll(host, ":", "-")
	return name, validCredentialName(name)
}

// credentialValue is the name and value to store for the form. The registry login is "<user>:<token>", which
// is split at the first colon, so a user name holds none.
func credentialFor(kind, host, user, token string) (name, value string, ok bool) {
	switch kind {
	case credGitHub:
		return githubCredential, token, true
	default:
		name, ok = registryCredentialName(host)
		return name, user + ":" + token, ok
	}
}

func (m *Model) submitCredential(f *settingsForm, kind, host, user, token string) tea.Cmd {
	var ps []kittui.FormProblem
	name, value, ok := credentialFor(kind, host, user, token)
	if kind == credRegistry {
		if !ok {
			ps = append(ps, m.bad("host", textProblemHost))
		}
		if user == "" || strings.Contains(user, ":") {
			ps = append(ps, m.bad("user", textProblemUser))
		}
	}
	if token == "" || !validCredentialValue(value) {
		ps = append(ps, m.bad("token", textProblemSecret))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	ctx := m.settingsCtx()
	m.askSetting(settingChange{title: textTitleCred, question: m.text.Lookup(textAskCredSet, name),
		consequence: m.text.Lookup(textWhatCredSet), op: opCredSet, name: name,
		direct: func(b Backend) (any, error) { return nil, b.CredentialSet(ctx, name, value) },
		args:   m.settingsArgs([]string{"credential", "set", "--output", "json", "--", name}),
		input:  secretInput(value),
		decode: decodeFlag("stored")})
	return nil
}

// The limits of a stored credential, as the service enforces them; the form checks them early so a refusal
// never has to quote a value.
const (
	minCredentialValue = 4
	maxCredentialValue = 8 << 10
)

var credentialNameRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

func validCredentialName(name string) bool { return credentialNameRe.MatchString(name) }

func validCredentialValue(v string) bool {
	return len(v) >= minCredentialValue && len(v) <= maxCredentialValue && utf8.ValidString(v) &&
		strings.IndexFunc(v, unicode.IsControl) < 0
}
