package tui

import (
	"cmp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Removing a stack for good: the plan of `qhost stack remove --plan` is read first and shown, then the name of the
// stack is typed with one choice per port that could be closed, then the command runs with those answers. The
// command works out the routes, webhooks and ports of the host, which the deploy service does not know, so every
// step goes through it, as root or through sudo.

// actStackRemove starts removing the marked stack. r, d and e are taken on its pages, and X checks a move, so it is Z.
const actStackRemove kittui.ActionID = "stackremove"

// formStackRemove asks for the name of the stack and for the ports to close.
const formStackRemove formKind = 970

const opStackRemove = opReturn

func stackRemoveKeys() []kittui.Action {
	return []kittui.Action{act(actStackRemove, kittui.LevelLetter, textKeyStackRemove, "Z")}
}

// stackRemovePort is a port of the stack that the firewall has open.
type stackRemovePort struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Closable bool   `json:"closable"`
	Reason   string `json:"reason"`
}

func (p stackRemovePort) String() string { return strconv.Itoa(p.Port) + "/" + p.Protocol }

// stackRemovePlan is the plan the command prints with --plan: the plan of the deploy service and the parts of the host.
type stackRemovePlan struct {
	control.StackRemovePlan
	Routes        []string          `json:"routes"`
	Webhooks      []string          `json:"webhooks"`
	FirewallPorts []stackRemovePort `json:"firewall_ports"`
}

// nothing tells that neither the service nor the host has anything left of the stack.
func (p stackRemovePlan) nothing() bool { return p.Nothing && len(p.Routes)+len(p.Webhooks) == 0 }

// stackRemoveFlow is the stack a removal is about, with the plan that was read for it.
type stackRemoveFlow struct {
	stack, engine string
	plan          stackRemovePlan
}

// stackRemovePlanned is the answer of reading the plan.
type stackRemovePlanned struct{ flow *stackRemoveFlow }

// stackRemoved is the answer of the removal, read from the command.
type stackRemoved struct{ control.StackRemoveResult }

// removeTarget is the stack the key acts on: the marked one in Stacks, the one of the detail.
func (m *Model) removeTarget() (name, engine string, ok bool) {
	switch m.area {
	case areaStacks:
		id, sel := m.list.Selected()
		r, isStack := m.rows[id]
		if !sel || !isStack || !m.stacksButtonsShown() || m.set.keyOpen {
			return "", "", false
		}
		return r.name, r.engine, true
	case areaDetail:
		stack, sel := m.detailStack()
		if !sel || m.pick != nil || m.set.form != nil || m.modal != nil {
			return "", "", false
		}
		return stack, m.stackEngineOf(stack), true
	}
	return "", "", false
}

// rootlessEngine tells that engine is the one of a rootless user.
func rootlessEngine(engine string) bool {
	return engine != "" && engine != control.EngineSystem && engine != engineHost
}

// removeHints offers the key where a stack of the system engine is the target.
func (m *Model) removeHints() []kittui.Hint {
	if _, engine, ok := m.removeTarget(); ok && !rootlessEngine(engine) {
		return []kittui.Hint{{Action: actStackRemove, Label: textKeyStackRemove, Priority: 5}}
	}
	return nil
}

// removeStackKey asks to read the plan of removing the marked stack.
func (m *Model) removeStackKey() (tea.Cmd, bool) {
	stack, engine, ok := m.removeTarget()
	if !ok {
		return nil, false
	}
	t := m.text
	if rootlessEngine(engine) {
		m.warn(t.Lookup(textStackRemoveRootless, stack, engine))
		return nil, true
	}
	if m.detailBusy() {
		return nil, true
	}
	m.askStackRemovePlan(&stackRemoveFlow{stack: stack, engine: engine})
	return nil, true
}

// askStackRemovePlan asks to read the plan; the command changes nothing.
func (m *Model) askStackRemovePlan(flow *stackRemoveFlow) {
	t := m.text
	m.askSettingSudo(settingChange{title: textTitleStackRemove, question: t.Lookup(textAskStackRemovePlan, kittui.Escape(flow.stack)),
		consequence: t.Lookup(textWhatStackRemovePlan), op: opStackRemove, name: flow.stack,
		args: m.engineArgs(flow.engine, []string{"stack", "remove", "--plan", "--output", "json", "--", flow.stack}),
		decode: func(r sudoRun) (any, bool) {
			var p stackRemovePlan
			if !r.decode(&p) || p.Stack == "" {
				return nil, false
			}
			flow.plan = p
			return stackRemovePlanned{flow}, true
		}})
}

// finish shows the plan: why the stack cannot go, that nothing is left, or all that goes and stays with the question
// whether to go on.
func (r stackRemovePlanned) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	t, flow := m.text, r.flow
	p, stack := flow.plan, kittui.Escape(flow.stack)
	body := func(width int) []string { return m.stackRemoveLines(p, width) }
	switch {
	case len(p.Blocked) > 0:
		m.askSheet(textTitleStackRemove, t.Lookup(textAskStackRemoveBlock, stack), kittui.Escape(strings.Join(p.Blocked, ". ")), body, nil, nil)
	case p.nothing():
		m.tell(textTitleStackRemove, t.Lookup(textStackRemoveNothing, stack), nil)
	default:
		cont := []kittui.Answer{{Action: actYes, Label: textAnswerContinue}, {Action: actNo, Label: textAnswerCancel}}
		m.askSheet(textTitleStackRemove, t.Lookup(textAskStackRemoveSheet, stack), t.Lookup(textWhatStackRemoveSheet), body, cont,
			func() tea.Cmd { return m.openForm(m.stackRemoveForm(flow)) })
	}
	return nil
}

// stackRemoveLines are the lines of the plan: what goes, the changes that are lost, what stays and the ports.
func (m *Model) stackRemoveLines(p stackRemovePlan, width int) []string {
	t := m.text
	var out []string
	section := func(head kittui.TextID, style kittui.TextStyle, items []string) {
		if len(items) == 0 {
			return
		}
		out = append(out, m.line(detailMargin, kittui.StyleActive, t.Lookup(head), width))
		for _, item := range items {
			out = append(out, m.wrapped(detailIndent, style, item, width)...)
		}
		out = append(out, "")
	}
	section(textRmGoes, kittui.StyleText, m.stackRemoveGoes(p))
	section(textRmLost, kittui.StyleWarn, m.stackRemoveLost(p))
	section(textRmStays, kittui.StyleText, m.stackRemoveStays(p))
	section(textRmPorts, kittui.StyleText, m.stackRemovePorts(p))
	section(textRmWarnings, kittui.StyleWarn, p.Warnings)
	return out
}

// stackRemoveGoes names all that the removal deletes.
func (m *Model) stackRemoveGoes(p stackRemovePlan) []string {
	t := m.text
	var goes []string
	list := func(id kittui.TextID, items []string) {
		if len(items) > 0 {
			goes = append(goes, t.Lookup(id, strings.Join(items, ", ")))
		}
	}
	list(textRmContainers, p.Containers)
	list(textRmVolumes, p.Volumes)
	if n := len(p.AnonymousVolumes); n > 0 {
		goes = append(goes, t.Lookup(textRmAnonymous, n))
	}
	list(textRmNetworks, p.Networks)
	if p.ProxyNetwork != "" {
		goes = append(goes, t.Lookup(textRmProxy, p.ProxyNetwork))
	}
	switch {
	case p.Folder != "" && p.Root:
		goes = append(goes, t.Lookup(textRmFolderRoot, p.Folder))
	case p.Folder != "":
		goes = append(goes, t.Lookup(textRmFolder, p.Folder, len(p.Entries)+p.EntriesMore))
	}
	if p.Settings != "" {
		goes = append(goes, t.Lookup(textRmSettings, p.Settings))
	}
	if c := p.Commit; c != nil {
		goes = append(goes, t.Lookup(textRmCommit, strings.Join(c.Paths, ", "), cmp.Or(c.Remote, c.Message)))
	}
	list(textRmRoutes, p.Routes)
	list(textRmWebhooks, p.Webhooks)
	list(textRmGrants, p.Grants)
	list(textRmPromote, p.PromoteRefs)
	if p.Backups > 0 {
		goes = append(goes, t.Lookup(textRmBackups, p.Backups))
	}
	if p.Dumps {
		goes = append(goes, t.Lookup(textRmDumps))
	}
	return goes
}

// stackRemoveLost names the uncommitted changes that no commit keeps.
func (m *Model) stackRemoveLost(p stackRemovePlan) []string {
	var lost []string
	for _, c := range p.Changes {
		lost = append(lost, c.Kind+" "+c.Path)
	}
	if p.ChangesMore > 0 {
		lost = append(lost, m.text.Lookup(textRmMore, p.ChangesMore))
	}
	return lost
}

// stackRemoveStays names what stays, with the kind in words.
func (m *Model) stackRemoveStays(p stackRemovePlan) []string {
	t := m.text
	var stays []string
	for _, k := range p.Keeps {
		// What always stays has one reason per kind, so it is told in the language of the interface.
		if id, ok := stackKeptAlways[k.Kind]; ok && k.Name == "" {
			stays = append(stays, t.Lookup(id))
			continue
		}
		kind := k.Kind
		if id, ok := stackKeptTexts[k.Kind]; ok {
			kind = t.Lookup(id)
		}
		stays = append(stays, strings.TrimSpace(t.Lookup(textRmKept, kind, k.Name, k.Reason)))
	}
	return stays
}

// stackRemovePorts names each open port with whether the form offers to close it.
func (m *Model) stackRemovePorts(p stackRemovePlan) []string {
	t := m.text
	var ports []string
	for _, o := range p.FirewallPorts {
		if o.Closable {
			ports = append(ports, t.Lookup(textRmPortAsk, o))
		} else {
			ports = append(ports, t.Lookup(textRmPortStays, o, o.Reason))
		}
	}
	return ports
}

// stackRemoveForm asks for the name of the stack and, for each port that can be closed, whether to close it. Every
// port is preset to stay open.
func (m *Model) stackRemoveForm(flow *stackRemoveFlow) *settingsForm {
	fields := []kittui.FormField{textField("name", textFieldStackRemove, textHintStackRemove, "")}
	for i, o := range flow.plan.FirewallPorts {
		if o.Closable {
			fields = append(fields, choiceField("port"+strconv.Itoa(i), dataLabel(o.String()), textHintStackRemovePort, yesNoChoices(), choiceNo))
		}
	}
	f := m.newSettingsForm(formStackRemove, textTitleStackRemove, fields)
	if f != nil {
		f.removal = flow
	}
	return f
}

// formLeadLines are the lines above the fields of the forms that name what they are about.
func (m *Model) formLeadLines(f *settingsForm, width int) []string {
	switch f.kind {
	case formDataDirs:
		return m.formDataDirLines(f, width)
	case formStackRemove:
		return m.stackRemoveFormLines(f, width)
	}
	return nil
}

// submitStackForm submits the form of a host key replacement and that of removing a stack.
func (m *Model) submitStackForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	if f.kind == formRekey {
		return m.submitRekey(f, strings.TrimSpace(v["fingerprint"].Text))
	}
	if f.kind == formStackLimits {
		return m.submitLimits(f, v)
	}
	if f.hov != nil {
		return m.submitHandoverForm(f, v)
	}
	return m.submitStackRemove(f, v)
}

// stackRemoveFormLines name the stack the form is about.
func (m *Model) stackRemoveFormLines(f *settingsForm, width int) []string {
	return append(m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(textLeadStackRemove, f.removal.stack), width), "")
}

// submitStackRemove takes the removal only when the name is typed exactly, then asks with the exact command.
func (m *Model) submitStackRemove(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	flow, t := f.removal, m.text
	if flow == nil || v["name"].Text != flow.stack {
		f.problems(m.bad("name", textProblemStackRemove))
		return nil
	}
	args := []string{"stack", "remove", "--confirm-stack", flow.stack, "--fingerprint", flow.plan.Fingerprint}
	var details []string
	for i, o := range flow.plan.FirewallPorts {
		if o.Closable && v[kittui.FieldID("port"+strconv.Itoa(i))].Choice == choiceYes {
			args = append(args, "--close-port", o.String())
			details = append(details, t.Lookup(textDetailRmClose, o))
		}
	}
	args = append(args, "--output", "json", "--", flow.stack)
	m.askSettingSudo(settingChange{title: textTitleStackRemove, question: t.Lookup(textAskStackRemove, kittui.Escape(flow.stack)),
		consequence: t.Lookup(textWhatStackRemove), danger: true, details: details, op: opStackRemove, name: flow.stack,
		args: m.engineArgs(flow.engine, args),
		decode: func(r sudoRun) (any, bool) {
			var res control.StackRemoveResult
			if !r.decode(&res) || res.Stack == "" {
				return nil, false
			}
			return stackRemoved{res}, true
		}})
	return nil
}

// finish tells that the stack is gone, or names the parts that are not done and offers the removal again, which
// plans only what is left.
func (r stackRemoved) finish(m *Model, done func(string, ...string)) tea.Cmd {
	t := m.text
	if r.Complete {
		var details []string
		if r.Commit != "" {
			details = append(details, t.Lookup(textDetailHead, short(r.Commit)))
		}
		done(t.Lookup(textDoneStackRemove, r.Stack), details...)
		return m.reloadNow()
	}
	var open []string
	for _, p := range r.Parts {
		if p.State == control.StackPartFailed || p.State == control.StackPartSkipped {
			open = append(open, t.Lookup(textRmPart, p.Part, strings.TrimSpace(p.Detail)))
		}
	}
	m.afterWrite()
	flow := &stackRemoveFlow{stack: r.Stack, engine: m.stackEngineOf(r.Stack)}
	m.ask(textTitleStackRemove, t.Lookup(textAskStackRemoveOpen, kittui.Escape(r.Stack), kittui.Escape(strings.Join(open, ", "))),
		t.Lookup(textWhatStackRemoveOpen), nil, false, func() tea.Cmd {
			m.askStackRemovePlan(flow)
			return nil
		})
	return m.reloadNow()
}
