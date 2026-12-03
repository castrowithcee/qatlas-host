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
	defaultPath    = "/"
	schemeHTTP     = "http"
	schemeHTTPS    = "https"
)

// serviceNameRe is what the service accepts as the name of a compose service.
var serviceNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// checkPathRe finds the field path the service names in a refusal, such as "check.http.url:".
var checkPathRe = regexp.MustCompile(`check(?:\.(containers|http(?:\.(?:url|service|port|path|scheme|status|ready_within|request_timeout|contains|excludes))?))?:`)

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

// checkDoc is what the form shows of the check, as the settings file names it; the probe fields count only while
// the probe is on.
func checkDoc(r checkValues) any {
	c := map[string]any{"containers": r.containers}
	if r.http {
		h := map[string]any{"status": r.status, "ready_within": r.timeout}
		if r.service != "" {
			h["service"], h["port"], h["path"], h["scheme"] = r.service, r.port, r.path, r.scheme
		} else {
			h["url"] = r.url
		}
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
	if h := settingsOf(res).Check; h == nil || h.HTTP == nil {
		if cmd := m.askCheckSuggest(stack, res); cmd != nil {
			return cmd
		}
	}
	return m.openCheckFormWith(res, nil)
}

// openCheckFormWith opens the check form on settings the service gave; suggestions are those it may offer.
func (m *Model) openCheckFormWith(res control.StackSettingsResult, suggestions []control.CheckSuggestion) tea.Cmd {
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
	fields := []kittui.FormField{
		pick("containers", textFieldCheckContainers, textHintCheckContainers, cv.containers),
		pick("http", textFieldCheckHTTP, textHintCheckHTTP, cv.http),
		textField("url", textFieldCheckURL, textHintCheckURL, cv.url),
		textField("service", textFieldCheckService, textHintCheckService, cv.service),
		textField("port", textFieldCheckPort, textHintCheckPort, cv.port),
		textField("path", textFieldCheckPath, textHintCheckPath, cv.path),
		{ID: "scheme", Kind: kittui.FieldChoice, Label: textFieldCheckScheme, Hint: textHintCheckScheme,
			Choices: []kittui.Choice{choice(schemeHTTP, textCheckHTTP), choice(schemeHTTPS, textCheckHTTPS)},
			Value:   kittui.FormValue{Choice: kittui.ChoiceID(cv.scheme)}},
		textField("status", textFieldCheckStatus, textHintCheckStatus, strconv.Itoa(cv.status)),
		textField("timeout", textFieldCheckTimeout, textHintCheckTimeout, cv.timeout),
		textField("contains", textFieldCheckContains, textHintCheckContains, cv.contains),
		textField("excludes", textFieldCheckExcludes, textHintCheckExcludes, cv.excludes),
		pick("compare", textFieldCheckCompare, textHintCheckCompare, cv.compare),
	}
	// The choice comes last, so that the fields keep their places for a person who knows the form.
	if len(suggestions) > 0 {
		fields = append(fields, m.suggestFormField(suggestions))
	}
	f := m.newSettingsForm(formCheck, textTitleCheckForm, fields)
	if f == nil {
		return nil
	}
	if len(suggestions) > 0 {
		f.csug = &checkSuggest{items: suggestions, applied: suggestNone}
	}
	f.stack, f.before = stack, before
	return m.openForm(f)
}

// checkValues are what a saved check form came to. With http false the probe fields are not used.
type checkValues struct {
	containers, http, compare bool
	url                       string
	service, port, path       string
	scheme                    string
	status                    int
	timeout                   string
	contains, excludes        string
}

// checkValuesOf are the values the form shows for the settings: the stored ones, the defaults for what they leave out.
func checkValuesOf(s control.StackSettings) checkValues {
	r := checkValues{containers: true, status: defaultStatus, timeout: defaultTimeout, path: defaultPath, scheme: schemeHTTP}
	if c := s.Check; c != nil {
		if c.Containers != nil {
			r.containers = *c.Containers
		}
		if h := c.HTTP; h != nil {
			r.http, r.url, r.service = true, h.URL, h.Service
			if h.Port != 0 {
				r.port = strconv.Itoa(h.Port)
			}
			if h.Path != "" {
				r.path = h.Path
			}
			if h.Scheme != "" {
				r.scheme = h.Scheme
			}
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
		url:     strings.TrimSpace(v["url"].Text), service: strings.TrimSpace(v["service"].Text),
		port: strings.TrimSpace(v["port"].Text), path: strings.TrimSpace(v["path"].Text), scheme: string(v["scheme"].Choice), timeout: strings.TrimSpace(v["timeout"].Text),
		contains: v["contains"].Text, excludes: v["excludes"].Text}
	var ps []kittui.FormProblem
	if r.http {
		ps = append(ps, m.targetProblems(r)...)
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

// targetProblems checks the address of the probe: exactly one of the URL and the service with its port.
func (m *Model) targetProblems(r checkValues) []kittui.FormProblem {
	switch {
	case r.url != "" && r.service != "":
		return []kittui.FormProblem{m.bad("service", textProblemCheckBoth)}
	case r.url != "":
		if !validProbeURL(r.url) {
			return []kittui.FormProblem{m.bad("url", textProblemCheckURL)}
		}
	case r.service == "":
		return []kittui.FormProblem{m.bad("url", textProblemCheckURLEmpty)}
	default:
		var ps []kittui.FormProblem
		if !serviceNameRe.MatchString(r.service) {
			ps = append(ps, m.bad("service", textProblemCheckService))
		}
		if n, err := strconv.Atoi(r.port); err != nil || n < 1 || n > 65535 {
			ps = append(ps, m.bad("port", textProblemCheckPort))
		}
		if !strings.HasPrefix(r.path, "/") || strings.ContainsAny(r.path, "# ") {
			ps = append(ps, m.bad("path", textProblemCheckPath))
		}
		return ps
	}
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
		c.HTTP = editHTTP(old.HTTP, r)
	}
	s.Check = c
	if c.Containers == nil && c.HTTP == nil {
		s.Check = nil
	}
	editPromoteCompare(s, r.compare)
}

// editHTTP is the probe of the check form, on top of the stored one old (nil without).
func editHTTP(old *control.StackHTTPSettings, r checkValues) *control.StackHTTPSettings {
	h := &control.StackHTTPSettings{URL: r.url}
	oh := control.StackHTTPSettings{}
	if old != nil {
		oh = *old
	}
	if r.service != "" {
		h.URL, h.Service = "", r.service
		h.Port, _ = strconv.Atoi(r.port)
		// Path and scheme stay out of the file at their defaults unless the file already had them.
		if r.path != defaultPath || oh.Path != "" {
			h.Path = r.path
		}
		if r.scheme != schemeHTTP || oh.Scheme != "" {
			h.Scheme = r.scheme
		}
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
	return h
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
	field := map[string]kittui.FieldID{"": "containers", "containers": "containers", "http": "url", "http.url": "url", "http.service": "service", "http.port": "port", "http.path": "path", "http.scheme": "scheme",
		"http.status": "status", "http.ready_within": "timeout", "http.request_timeout": "timeout", "http.contains": "contains", "http.excludes": "excludes"}[sub[1]]
	return kittui.FormProblem{Field: field, Cause: m.serviceText(err), NextStep: m.text.Lookup(textFormFix)}, true
}

// formCheckLines is the line above the form.
func (m *Model) formCheckLines(f *settingsForm, width int) []string {
	lines := m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(textCheckIntro, f.stack), width)
	lines = append(lines, "")
	if f.csug != nil {
		lines = append(lines, m.suggestLines(f, width)...)
	}
	return lines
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
