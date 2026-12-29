package tui

import (
	"errors"
	"io"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	// formKey is the deploy key page: the key of the stack folder it shows, stored or generated.
	formKey     formKind = formDataDirs + 1
	formGeneral formKind = formKey + 1
	// formHost is Settings > Host, with a number none of the kinds counted up from here reaches.
	formHost formKind = 980
)

// maxKeyBytes is the largest private key the service takes. The terminal interface may not import the
// credential store, so the limit stands here as with the credential values.
const maxKeyBytes = 16 << 10

// The values of the mode choice.
const (
	keyModeStore    = "store"
	keyModeGenerate = "generate"
)

// keyExists is the answer of a write that read the key of the stack folder and sent nothing: replace sends it
// with the replacement the person confirmed. exists says that the question is about replacing a key.
type keyExists struct {
	question, consequence string
	details               []string
	exists                bool
	replace               func() tea.Cmd
}

// keyGenerateAsk is the answer of reading the key of a folder before generating one without root: exists says
// whether the command has to replace a key.
type keyGenerateAsk struct {
	dir     string
	details []string
	exists  bool
}

// askKeyGenerate asks for the generation of a key through sudo; an existing key is replaced only with --replace,
// which the question names.
func (m *Model) askKeyGenerate(k keyGenerateAsk) {
	t := m.text
	args := []string{"key", "generate", "--dir", k.dir}
	ctx := m.engineCtx(m.folderEngineOf(k.dir))
	c := settingChange{title: textTitleKey, question: t.Lookup(textAskKeyGenerate, k.dir), consequence: t.Lookup(textWhatKeyGenerate),
		details: k.details, op: opKeyGenerate, name: k.dir,
		direct: func(b Backend) (any, error) { return b.KeyGenerate(ctx, k.dir, k.exists) },
		decode: decodeSudo[control.KeyResult](func(r control.KeyResult) bool { return r.Fingerprint != "" })}
	if k.exists {
		args = append(args, "--replace")
		c.question, c.consequence, c.danger = t.Lookup(textAskKeyReplace), t.Lookup(textWhatKeyReplace), true
	}
	c.args = m.engineArgs(m.folderEngineOf(k.dir), append(args, "--output", "json"))
	m.askSetting(c)
}

// keySetAsk is the answer of reading the key of a folder before storing one without root. The private key stays
// in the closure of the question that follows; it is never a field that is shown.
type keySetAsk struct {
	keyGenerateAsk
	key string
}

// askKeySet asks for the storing of a key through sudo, the key on standard input; an existing key is replaced
// only with --replace, which the question names.
func (m *Model) askKeySet(k keySetAsk) {
	t := m.text
	args := []string{"key", "set", "--dir", k.dir}
	ctx := m.engineCtx(m.folderEngineOf(k.dir))
	c := settingChange{title: textTitleKey, question: t.Lookup(textAskKeySet, k.dir), consequence: t.Lookup(textWhatKeySet),
		details: k.details, op: opKeySet, name: k.dir,
		direct: func(b Backend) (any, error) { return b.KeySet(ctx, k.dir, k.key, k.exists) },
		input:  secretInput(k.key),
		decode: decodeSudo[control.KeyResult](func(r control.KeyResult) bool { return r.Fingerprint != "" })}
	if k.exists {
		args = append(args, "--replace")
		c.question, c.consequence, c.danger = t.Lookup(textAskKeyReplace), t.Lookup(textWhatKeyReplace), true
	}
	c.args = m.engineArgs(m.folderEngineOf(k.dir), append(args, "--output", "json"))
	m.askSetting(c)
}

// keyPageForm is the deploy key page of the folder the key view shows: it is its form, and the key is stored or
// generated with it.
func (m *Model) keyPageForm() *settingsForm {
	return m.newSettingsForm(formKey, textTitleKey, []kittui.FormField{
		{ID: "mode", Kind: kittui.FieldChoice, Label: textFieldKeyMode, Hint: textHintKeyMode,
			Choices: []kittui.Choice{choice(keyModeStore, textKeyModeStore), choice(keyModeGenerate, textKeyModeGenerate)}},
		{ID: "key", Kind: kittui.FieldMaskedBlock, Label: textFieldKeyBlock, Hint: textHintKeyBlock},
		pathField("path", textFieldKeyPath, textHintKeyPath, kittui.PathFiles, nil),
	})
}

func (m *Model) submitKey(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	if !f.form.Changed() {
		f.problem(m.text.Lookup(textProblemKeyNone), m.text.Lookup(textFormFix))
		return nil
	}
	dir := m.set.keyFor
	pasted, path := v["key"].Text, strings.TrimSpace(v["path"].Text)
	if v["mode"].Choice == keyModeGenerate {
		if strings.TrimSpace(pasted) != "" || path != "" {
			f.problems(m.bad("mode", textProblemKeyMode))
			return nil
		}
		return m.keyWrite(dir, "", true)
	}
	key := pasted
	switch {
	case strings.TrimSpace(pasted) == "" && path == "":
		f.problems(m.bad("key", textProblemKeyNone))
		return nil
	case strings.TrimSpace(pasted) != "" && path != "":
		f.problems(m.bad("path", textProblemKeyBoth))
		return nil
	case path != "":
		text, cause := readKeyFile(path)
		if cause != "" {
			f.problems(m.bad("path", cause))
			return nil
		}
		key = text
	}
	if len(key) > maxKeyBytes {
		f.problems(m.bad(map[bool]string{true: "path", false: "key"}[path != ""], textProblemKeyTooBig))
		return nil
	}
	return m.keyWrite(dir, key, false)
}

// readKeyFile reads a key file for the form; cause is the text of the problem, never anything of the file.
func readKeyFile(path string) (text string, cause kittui.TextID) {
	file, err := os.Open(path)
	if err != nil {
		return "", textProblemKeyFile
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxKeyBytes+1))
	if err != nil {
		return "", textProblemKeyFile
	}
	if len(raw) > maxKeyBytes {
		return "", textProblemKeyTooBig
	}
	return string(raw), ""
}

// keyWrite stores the key or generates one. The key of the folder is read first, so that the question names the
// old and the new key before anything is sent; a key that appeared in between is refused by the service and
// shown at the form.
func (m *Model) keyWrite(dir, key string, generate bool) tea.Cmd {
	op := opKeySet
	if generate {
		op = opKeyGenerate
	}
	ctx := m.engineCtx(m.folderEngineOf(dir))
	send := func(b Backend, replace bool) (control.KeyResult, error) {
		if generate {
			return b.KeyGenerate(ctx, dir, replace)
		}
		return b.KeySet(ctx, dir, key, replace)
	}
	t := m.text
	return m.writeCall(op, dir, func(b Backend) (any, error) {
		current, err := b.KeyShow(ctx, dir)
		var remote *control.Error
		if err != nil && (!errors.As(err, &remote) || remote.Code != control.CodeNoSuchKey) {
			return nil, err
		}
		exists := err == nil
		// The new key is named by a fixed word: a private key is never shown, and a generated one has no value yet.
		old := t.Lookup(textModeNone)
		if exists {
			old = current.Fingerprint
		}
		details := []string{t.Lookup(textDetailKeyFolder, dir), t.Lookup(textChangeLine, t.Lookup(textKeyDeployKey), old, t.Lookup(textKeyNew))}
		if m.euid() != 0 {
			// Without root the command asks, and says whether it replaces a key; reading the key needs no root.
			ask := keyGenerateAsk{dir: dir, details: details, exists: exists}
			if generate {
				return ask, nil
			}
			return keySetAsk{keyGenerateAsk: ask, key: key}, nil
		}
		question, consequence := t.Lookup(textAskKeySet, dir), t.Lookup(textWhatKeySet)
		switch {
		case exists:
			question, consequence = t.Lookup(textAskKeyReplace), t.Lookup(textWhatKeyReplace)
		case generate:
			question, consequence = t.Lookup(textAskKeyGenerate, dir), t.Lookup(textWhatKeyGenerate)
		}
		return keyExists{question: question, consequence: consequence, details: details, exists: exists, replace: func() tea.Cmd {
			return m.writeCall(op, dir, func(b Backend) (any, error) { return send(b, exists) })
		}}, nil
	})
}

// keyProblem places a refused key at the field it came from: the pasted block, or the path when that was empty.
func (m *Model) keyProblem(f *settingsForm, msg settingMsg) (kittui.FormProblem, bool) {
	var remote *control.Error
	if f.kind != formKey || msg.op != opKeySet || !errors.As(msg.err, &remote) || remote.Code != control.CodeInvalid {
		return kittui.FormProblem{}, false
	}
	field := "path"
	if strings.TrimSpace(f.form.Values()["key"].Text) != "" {
		field = "key"
	}
	return kittui.FormProblem{Field: kittui.FieldID(field), Cause: m.serviceText(msg.err), NextStep: m.text.Lookup(textFormFix)}, true
}

// openKeyPage shows the key view of the Stacks area for exactly the folder dir.
func (m *Model) openKeyPage(dir string) tea.Cmd {
	s := m.set
	m.enter(areaStacks)
	s.keyOpen, s.keyFor, s.key, s.noKey = true, dir, part{}, false
	m.openForm(m.keyPageForm())
	m.setZone(kittui.ZoneSidebar)
	return m.loadKey()
}

// closeKeyView leaves the key view for the list; the marked row is still the folder.
func (m *Model) closeKeyView() {
	m.set.keyOpen, m.set.keyFor = false, ""
	if f := m.set.form; f != nil && f.kind == formKey {
		m.dropForm()
	}
}
