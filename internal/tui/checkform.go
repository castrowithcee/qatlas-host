package tui

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The check of a stack: a form in the detail with the container check and the HTTP probe. It sets the check
// section only; the rest of the settings stays as the service holds it.

const formCheck formKind = formCompose + 1

// The limits of the probe and its defaults, as the service enforces and applies them; the form checks them
// early so a refusal comes at the field. The interface cannot import the rules, so they are repeated here.
const (
	minStatus      = 100
	maxStatus      = 599
	defaultStatus  = 200
	minTimeout     = time.Second
	maxTimeout     = 60 * time.Minute
	defaultTimeout = "5m"
	maxProbeText   = 1024
	choiceOn       = "on"
	choiceOff      = "off"
)

// checkPathRe finds the field path the service names in a refusal, such as "check.http.url:".
var checkPathRe = regexp.MustCompile(`check(?:\.(containers|http(?:\.(?:url|status|ready_within|request_timeout|contains|excludes))?))?:`)

// validProbeURL reports whether s is an absolute http or https URL.
func validProbeURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// parseTimeout reads a Go duration between the limits.
func parseTimeout(s string) (time.Duration, bool) {
	d, err := time.ParseDuration(s)
	return d, err == nil && d >= minTimeout && d <= maxTimeout
}

func (m *Model) openCheckForm() tea.Cmd { return m.openSettingsRead(opStackSettingsCheck) }

// checkDoc is what the form shows of the check, as the settings file names it; the probe fields count only while
// the probe is on.
func checkDoc(r checkValues) any {
	c := map[string]any{"containers": r.containers}
	if r.http {
		h := map[string]any{"url": r.url, "status": r.status, "ready_within": r.timeout}
		if r.contains != "" {
			h["contains"] = r.contains
		}
		if r.excludes != "" {
			h["excludes"] = r.excludes
		}
		c["http"] = h
	}
	return map[string]any{"check": c, "promote": map[string]any{"compare_images": r.compare}}
}

func onOff(on bool) string {
	if on {
		return choiceOn
	}
	return choiceOff
}

// checkFormFor builds the form from the stored check, or from the defaults for a stack without one.
func (m *Model) checkFormFor(res control.StackSettingsResult) tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || stack != res.Stack || m.set.form != nil || m.modal != nil {
		return nil
	}
	before := settingsOf(res)
	cv := checkValuesOf(before)
	pick := func(id string, label, hint kittui.TextID, cur bool) kittui.FormField {
		return kittui.FormField{ID: kittui.FieldID(id), Kind: kittui.FieldChoice, Label: label, Hint: hint,
			Choices: []kittui.Choice{choice(choiceOn, textCheckOn), choice(choiceOff, textCheckOff)},
			Value:   kittui.FormValue{Choice: kittui.ChoiceID(onOff(cur))}}
	}
	f := m.newSettingsForm(formCheck, textTitleCheckForm, []kittui.FormField{
		pick("containers", textFieldCheckContainers, textHintCheckContainers, cv.containers),
		pick("http", textFieldCheckHTTP, textHintCheckHTTP, cv.http),
		textField("url", textFieldCheckURL, textHintCheckURL, cv.url),
		textField("status", textFieldCheckStatus, textHintCheckStatus, strconv.Itoa(cv.status)),
		textField("timeout", textFieldCheckTimeout, textHintCheckTimeout, cv.timeout),
		textField("contains", textFieldCheckContains, textHintCheckContains, cv.contains),
		textField("excludes", textFieldCheckExcludes, textHintCheckExcludes, cv.excludes),
		pick("compare", textFieldCheckCompare, textHintCheckCompare, cv.compare),
	})
	if f == nil {
		return nil
	}
	f.stack, f.before = stack, before
	return m.openForm(f)
}

// checkValues are what a saved check form came to. With http false the probe fields are not used.
type checkValues struct {
	containers, http, compare bool
	url                       string
	status                    int
	timeout                   string
	contains, excludes        string
}

// checkValuesOf are the values the form shows for the settings: the stored ones, the defaults for what they leave out.
func checkValuesOf(s control.StackSettings) checkValues {
	r := checkValues{containers: true, status: defaultStatus, timeout: defaultTimeout}
	if c := s.Check; c != nil {
		if c.Containers != nil {
			r.containers = *c.Containers
		}
		if h := c.HTTP; h != nil {
			r.http, r.url = true, h.URL
			if h.Status != 0 {
				r.status = h.Status
			}
			if h.ReadyWithin != "" {
				r.timeout = h.ReadyWithin
			}
			r.contains, r.excludes = h.Contains, h.Excludes
		}
	}
	if s.Promote != nil && s.Promote.CompareImages != nil {
		r.compare = *s.Promote.CompareImages
	}
	return r
}

// submitCheck checks the form like the service checks the section and, when it holds up, asks for the
// confirmation. Nothing is sent before its yes. The probe fields count only while the probe is on.
func (m *Model) submitCheck(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	r := checkValues{containers: v["containers"].Choice == choiceOn, http: v["http"].Choice == choiceOn,
		compare: v["compare"].Choice == choiceOn,
		url:     strings.TrimSpace(v["url"].Text), timeout: strings.TrimSpace(v["timeout"].Text),
		contains: v["contains"].Text, excludes: v["excludes"].Text}
	var ps []kittui.FormProblem
	if r.http {
		if r.url == "" {
			ps = append(ps, m.bad("url", textProblemCheckURLEmpty))
		} else if !validProbeURL(r.url) {
			ps = append(ps, m.bad("url", textProblemCheckURL))
		}
		n, err := strconv.Atoi(strings.TrimSpace(v["status"].Text))
		if err != nil || n < minStatus || n > maxStatus {
			ps = append(ps, m.bad("status", textProblemCheckStatus, minStatus, maxStatus))
		}
		r.status = n
		if _, ok := parseTimeout(r.timeout); !ok {
			ps = append(ps, m.bad("timeout", textProblemCheckTimeout))
		}
		for _, t := range []struct{ id, text string }{{"contains", r.contains}, {"excludes", r.excludes}} {
			if len(t.text) > maxProbeText {
				ps = append(ps, m.bad(t.id, textProblemCheckText, maxProbeText))
			}
		}
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	stack := f.stack
	m.askSettingsChange(f, textTitleCheckForm, m.text.Lookup(textAskCheckForm, stack), m.whatSettings(stack, textWhatCheckAfter),
		checkDoc(checkValuesOf(f.before)), checkDoc(r), checkEdit(r))
	return nil
}

// checkEdit sets the check on the settings the service holds now, so that what the form does not show stays
// as it is. A value the form shows as its default stays out of the file unless the file already had it, so
// saving what was shown commits nothing.
func checkEdit(r checkValues) settingsEdit {
	return func(s *control.StackSettings) { editCheck(s, r) }
}

func editCheck(s *control.StackSettings, r checkValues) {
	old := control.StackCheckSettings{}
	if s.Check != nil {
		old = *s.Check
	}
	c := &control.StackCheckSettings{}
	if !r.containers || old.Containers != nil {
		c.Containers = &r.containers
	}
	if r.http {
		h := &control.StackHTTPSettings{URL: r.url}
		oh := control.StackHTTPSettings{}
		if old.HTTP != nil {
			oh = *old.HTTP
		}
		if r.status != defaultStatus || oh.Status != 0 {
			h.Status = r.status
		}
		h.RequestTimeout = oh.RequestTimeout
		if r.timeout != defaultTimeout || oh.ReadyWithin != "" {
			h.ReadyWithin = r.timeout
			if oh.ReadyWithin != "" && mustDuration(oh.ReadyWithin) == mustDuration(r.timeout) {
				h.ReadyWithin = oh.ReadyWithin
			}
		}
		h.Contains, h.Excludes = r.contains, r.excludes
		c.HTTP = h
	}
	s.Check = c
	if c.Containers == nil && c.HTTP == nil {
		s.Check = nil
	}
	editPromoteCompare(s, r.compare)
}

// editPromoteCompare sets the promotion comparison; like the container check, an off value stays out of the
// file unless the file already had the key.
func editPromoteCompare(s *control.StackSettings, compare bool) {
	if compare || (s.Promote != nil && s.Promote.CompareImages != nil) {
		s.Promote = &control.StackPromoteSettings{CompareImages: &compare}
	}
}

func mustDuration(s string) time.Duration {
	d, _ := time.ParseDuration(s)
	return d
}

// checkProblems places a refusal of the service at the field its path names; ok is false for any other
// refusal, which stands above the form.
func (m *Model) checkProblems(msg string, err error) (kittui.FormProblem, bool) {
	sub := checkPathRe.FindStringSubmatch(msg)
	if sub == nil {
		return kittui.FormProblem{}, false
	}
	field := map[string]kittui.FieldID{"": "containers", "containers": "containers", "http": "url", "http.url": "url",
		"http.status": "status", "http.ready_within": "timeout", "http.request_timeout": "timeout", "http.contains": "contains", "http.excludes": "excludes"}[sub[1]]
	return kittui.FormProblem{Field: field, Cause: m.serviceText(err), NextStep: m.text.Lookup(textFormFix)}, true
}

// formCheckLines is the line above the form.
func (m *Model) formCheckLines(f *settingsForm, width int) []string {
	lines := m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(textCheckIntro, f.stack), width)
	return append(lines, "")
}

// openRemoveSettings asks for the removal of all settings of the detail's stack. The service refuses a stack
// without settings, and that refusal is told plainly.
func (m *Model) openRemoveSettings() tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	what := textWhatRemoveUnknown
	switch m.sourceKind(stack) {
	case control.SourceKindRemote:
		what = textWhatRemoveRemote
	case control.SourceKindLocal:
		what = textWhatRemoveLocal
	}
	ctx := m.engineCtx(m.stackEngineOf(stack))
	m.askSetting(settingChange{title: textTitleSettingsRemove, question: m.text.Lookup(textAskSettingsRemove, stack),
		consequence: m.text.Lookup(what), danger: true, op: opStackSettingsRemove, name: stack,
		direct: func(b Backend) (any, error) { return b.StackSettingsRemove(ctx, stack) },
		args:   m.engineArgs(m.stackEngineOf(stack), []string{"stack", "settings", "remove", "--output", "json", "--", stack}),
		decode: decodeSudo[control.StackSettingsRemoveResult](func(r control.StackSettingsRemoveResult) bool { return r.Stack != "" })})
	return nil
}
