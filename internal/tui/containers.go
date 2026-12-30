package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// containerInterval is how often the Containers area reads the container engine again while it is shown.
const containerInterval = 5 * time.Second

// containerState is the last container list read. A failed read keeps the groups read before, so a short
// outage does not empty the screen.
type containerState struct {
	groups          []control.ContainerGroup
	loaded, loading bool
	err             error
	// health are the health checks of the stack the stack detail shows, read with the list; inflight is the
	// read under way that takes them.
	health, inflight *stackHealth
	// gen separates the refresh timer of the current visit to the area from those of earlier visits.
	gen int
	// actGen separates the answer of the detail read before a question from an older one; readGen separates the
	// answer of the list read that follows an action from a read that began before it.
	actGen, readGen int
	// down are the engines whose service could not be asked, unread is set without root. secs are the sections of
	// a host with several engines (empty with one), each a list of its own: base is the list of one engine, lists
	// the lists of the sections by engine and engine the marked section's.
	down   []control.EngineNotChecked
	unread bool
	secs   []*ctSection
	base   *kittui.List
	lists  map[string]*kittui.List
	engine string
	// stats is the history shown in the stack detail or the container detail, see detailstats.go.
	stats statsState
}

// containerView is the detail of one container, opened from the list. engine is where the container runs, empty
// while one engine is shown.
type containerView struct {
	open            bool
	name, engine    string
	gen             int
	detail          control.ContainerDetail
	loaded, loading bool
	err             error
	scroll          *kittui.ScrollArea
	// stack is the own stack the container belongs to, empty for any other container.
	stack string
}

type containersMsg struct {
	gen    int
	res    ContainerList
	err    error
	health *stackHealth
}

type containerDetailMsg struct {
	name string
	gen  int
	res  control.ContainerDetail
	err  error
}

type containerTickMsg struct{ gen int }

func containerColumns(t kittui.Translator, tones map[string]kittui.TextStyle) []kittui.Column {
	tone := func(cell string) kittui.TextStyle {
		if s, ok := tones[cell]; ok {
			return s
		}
		return kittui.StyleText
	}
	return []kittui.Column{
		{Title: textColName},
		{Title: textColState, Tone: tone},
		{Title: textColImage, Flex: true},
		{Title: textColUptime, Optional: true},
		{Title: textColRestarts, Optional: true},
		{Title: textColQhostRestarts, Optional: true},
	}
}

var containerStateTexts = map[string]kittui.TextID{
	control.ContainerOK: textCtOK, control.ContainerUnhealthy: textCtUnhealthy, control.ContainerRestarting: textCtRestarting,
	control.ContainerStopped: textCtStopped, control.ContainerStarting: textCtStarting, control.ContainerRunning: textCtRunning,
	control.ContainerFinished: textCtFinished,
}

var containerStateTones = map[string]kittui.TextStyle{
	control.ContainerOK: kittui.StyleOK, control.ContainerUnhealthy: kittui.StyleFail, control.ContainerRestarting: kittui.StyleFail,
	control.ContainerStopped: kittui.StyleWarn, control.ContainerStarting: kittui.StyleActive, control.ContainerRunning: kittui.StyleText,
	control.ContainerFinished: kittui.StyleText,
}

// stateWord is the word of a container state; a state this version does not know shows as the service wrote it.
func (m *Model) stateWord(state string) (string, kittui.TextStyle) {
	word, tone := state, kittui.StyleText
	if id, ok := containerStateTexts[state]; ok {
		word = m.text.Lookup(id)
	}
	if s, ok := containerStateTones[state]; ok {
		tone = s
	}
	return word, tone
}

// groupTitle names a group with its kind. The kit orders groups by this text, so the kind word leads it.
func (m *Model) groupTitle(g control.ContainerGroup) string {
	t := m.text
	switch {
	case g.Kind == control.ContainerKindOwn:
		return t.Lookup(textCtGroupOwn, g.Name)
	case g.Kind == control.ContainerKindForeign && g.Conflict:
		return t.Lookup(textCtGroupConflict, g.Name)
	case g.Kind == control.ContainerKindForeign:
		return t.Lookup(textCtGroupForeign, g.Name)
	}
	return t.Lookup(textCtGroupSingle)
}

// uptimeText shortens seconds to the two largest units; a container that does not run has no uptime.
func (m *Model) uptimeText(s int64) string {
	switch {
	case s <= 0:
		return m.text.Lookup(textNoValue)
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	case s < 86400:
		return fmt.Sprintf("%dh%dm", s/3600, s%3600/60)
	}
	return fmt.Sprintf("%dd%dh", s/86400, s%86400/3600)
}

// containerErrorText says in a message why the container engine could not be read.
func (m *Model) containerErrorText(err error) string {
	t := m.text
	var remote *control.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return t.Lookup(kittui.TextError, t.Lookup(textErrContainersSlow))
	case errors.As(err, &remote) && remote.Code == control.CodeDockerUnreachable:
		return t.Lookup(kittui.TextError, t.Lookup(textErrDockerUnreachable))
	case errors.As(err, &remote) && remote.Code == control.CodeDockerPermission:
		return t.Lookup(kittui.TextError, t.Lookup(textErrDockerPermission))
	case errors.As(err, &remote) && remote.Code == control.CodeDockerTimeout:
		return t.Lookup(kittui.TextError, t.Lookup(textErrDockerTimeout))
	}
	return m.errorText(err)
}

// startContainers begins a visit to the Containers area: it reads at once and starts the refresh timer. The
// timer of an earlier visit is dropped by its generation.
func (m *Model) startContainers() tea.Cmd {
	m.ct.gen++
	return tea.Batch(m.readContainers(), m.readContainer(), m.containerTimer())
}

func (m *Model) containerTimer() tea.Cmd {
	gen := m.ct.gen
	return m.after(containerInterval, func(time.Time) tea.Msg { return containerTickMsg{gen: gen} })
}

// containerTick refreshes the area and sets the next timer, but only while the area is shown.
func (m *Model) containerTick(msg containerTickMsg) tea.Cmd {
	if msg.gen != m.ct.gen || m.area != areaContainers {
		return nil
	}
	if m.pushing() {
		return m.containerTimer()
	}
	return tea.Batch(m.readContainers(), m.readContainer(), m.containerTimer())
}

// readContainers reads the container list unless a read is under way. In the stack detail it also reads the
// health checks of the stack's containers.
func (m *Model) readContainers() tea.Cmd {
	probe, ok := m.beginContainerRead()
	if !ok {
		return nil
	}
	ctx, b, gen := m.ctx, m.backend, m.ct.readGen
	return func() tea.Msg {
		res, err := b.Containers(ctx)
		return containersMsg{gen: gen, res: res, err: err, health: probe.read(b, res, err)}
	}
}

func (m *Model) applyContainers(msg containersMsg) {
	if msg.gen != m.ct.readGen {
		return
	}
	m.ct.loading, m.ct.inflight = false, nil
	if msg.err != nil {
		if m.ct.err = msg.err; m.ct.loaded {
			m.hold(holdContainers, kittui.MessageError, m.containerErrorText(msg.err))
		}
		return
	}
	m.msgs.Settle(holdContainers)
	if msg.health != nil {
		m.ct.health = msg.health
	}
	m.ct.err, m.ct.loaded, m.ct.groups, m.ct.down, m.ct.unread = nil, true, msg.res.Groups, msg.res.NotChecked, msg.res.EnginesUnread
	m.fillContainers()
	m.pruneMulti()
	m.foldPriority()
}

// fillContainers sets the rows of the containers list, or of the lists of the sections, from the groups read
// last. With several engines, or any engine without a deploy service, each engine is a section.
func (m *Model) fillContainers() {
	// The rows keep their IDs between the one list and the sections, so the marked container stays marked
	// when the sections come or go with a later read.
	marked, _ := m.ctList.Selected()
	wasSectioned := len(m.ct.secs) > 0
	clear(m.ctTones)
	clear(m.ctRows)
	engines := m.ctEngines()
	sectioned := len(engines) > 1 || slices.ContainsFunc(m.ct.groups, func(g control.ContainerGroup) bool { return g.ReadOnly })
	var entries []ctEntry
	var names []string
	for _, g := range m.ct.groups {
		title, engine := m.groupTitle(g), ""
		if sectioned {
			engine = ctGroupEngine(g)
		}
		for _, c := range g.Containers {
			word, tone := m.stateWord(c.State)
			m.ctTones[word] = tone
			names = append(names, c.Name)
			entries = append(entries, ctEntry{ref: ctRef{name: c.Name, engine: engine, readOnly: g.ReadOnly, stack: ownStack(g)},
				item: kittui.ListItem{Group: title, Cells: []string{c.Name, word, c.Image, m.uptimeText(c.UptimeSeconds), fmt.Sprint(c.Restarts), control.CountText(c.QhostRestarts)}}})
		}
	}
	// The IDs are unique over all sections, so a name that two engines have stays two rows.
	for i, id := range uniqueIDs(names) {
		entries[i].item.ID = id
		m.ctRows[id] = entries[i].ref
	}
	if sectioned {
		m.fillCtSections(engines, entries)
		if !wasSectioned {
			m.markCtEntry(marked)
		}
		return
	}
	m.leaveCtSections()
	if m.ct.base == nil {
		m.ct.base = m.ctList
	}
	items := make([]kittui.ListItem, len(entries))
	for i, e := range entries {
		items[i] = e.item
	}
	if err := m.ctList.SetItems(items); err != nil {
		m.ct.err = err
	}
	if wasSectioned {
		m.ctList.Select(marked)
	}
}

// ownStack is the stack of a group of own containers, empty for any other group.
func ownStack(g control.ContainerGroup) string {
	if g.Kind == control.ContainerKindOwn {
		return g.Name
	}
	return ""
}

// openContainer shows the detail of the container id of the list. A container of an engine without a deploy
// service has none: no service can read it.
func (m *Model) openContainer(id kittui.ItemID) tea.Cmd {
	ref, ok := m.ctRows[id]
	if !ok || ref.readOnly {
		return nil
	}
	m.ctv = containerView{open: true, name: ref.name, engine: ref.engine, stack: ref.stack, gen: m.ctv.gen + 1}
	return tea.Batch(m.readContainer(), m.readStats())
}

// readContainer reads the container the detail shows, unless a read is under way.
func (m *Model) readContainer() tea.Cmd {
	v := &m.ctv
	if !v.open || v.loading {
		return nil
	}
	v.loading = true
	ctx, b, name, gen := m.engineCtx(v.engine), m.backend, v.name, v.gen
	return func() tea.Msg {
		res, err := b.Container(ctx, name)
		return containerDetailMsg{name: name, gen: gen, res: res, err: err}
	}
}

func (m *Model) applyContainer(msg containerDetailMsg) {
	v := &m.ctv
	if !v.open || msg.gen != v.gen || msg.name != v.name {
		return
	}
	v.loading = false
	if v.err = msg.err; msg.err != nil {
		return
	}
	v.loaded, v.detail = true, msg.res
}

// containersView is the Containers area: the grouped list, or the detail of the container chosen in it.
func (m *Model) containersView(width, height int) string {
	switch {
	case m.adm.open:
		return m.adoptMultiView(width, height)
	case m.ctv.open:
		return m.containerDetailView(width, height)
	case !m.ct.loaded && m.ct.err != nil:
		return strings.Join(m.cardsAbove(nil, m.containersCards(), nil, width, height), "\n")
	case !m.ct.loaded:
		return m.note(m.text.Lookup(textCtLoading), width)
	}
	var list *kittui.List
	if len(m.ct.secs) == 0 {
		list = m.ctList
	}
	return m.cardsOver(list, m.containersCards(), width, height, func(height int) string {
		// Without root the one line that says engines without a deploy service were not looked for stays below.
		var note []string
		if m.ct.unread {
			note = m.wrapped(2, kittui.StyleHint, m.text.Lookup(textCtNoSudo), width)
			height = max(height-len(note), 1)
		}
		var view string
		if len(m.ct.secs) > 0 {
			view = m.ctSectionsView(width, height)
		} else {
			view = m.listView(m.ctList, width, height, 0)
		}
		return strings.Join(append([]string{view}, note...), "\n")
	})
}

func (m *Model) containerDetailView(width, height int) string {
	area := m.scrollArea(&m.ctv.scroll)
	if v := &m.ctv; v.err != nil {
		c := m.failedCard("container.read", m.text.Lookup(textCardContainers), v.name+": "+m.containerErrorText(v.err), false)
		return strings.Join(m.cardsAbove(nil, []tuiparts.Card{c}, nil, width, height), "\n")
	}
	return m.scrollPart(area, m.containerLines(area.ContentWidth(width)), nil, width, height, 0)
}

// field is a label and a value in its tone.
type field struct {
	label, value string
	tone         kittui.TextStyle
}

// fieldLines draws the fields with the labels aligned.
func (m *Model) fieldLines(fields []field, width int) []string {
	all := make([]tuiparts.Field, len(fields))
	for i, f := range fields {
		all[i] = tuiparts.Field{Label: f.label, Value: f.value, Tone: f.tone}
	}
	return tuiparts.FieldLines(m.styles, all, width)
}

func (m *Model) containerLines(width int) []string {
	t, v := m.text, &m.ctv
	lines := []string{"  " + m.styles.TitleLine(v.name, "", max(width-2, 1)), ""}
	if !v.loaded {
		return append(lines, m.line(detailMargin, kittui.StyleHint, t.Lookup(textDetailLoading), width))
	}
	d := v.detail
	word, tone := m.stateWord(d.State)
	if d.EngineState != "" {
		word += " (" + d.EngineState + ")"
	}
	fields := []field{
		{t.Lookup(textCtFieldGroup), m.detailGroup(d), kittui.StyleText},
		{t.Lookup(textCtFieldState), word, tone},
		{t.Lookup(textCtFieldImage), d.Image, kittui.StyleText},
		{t.Lookup(textCtFieldUptime), m.uptimeText(d.UptimeSeconds), kittui.StyleText},
		{t.Lookup(textCtFieldRestarts), fmt.Sprint(d.Restarts), kittui.StyleText},
		{t.Lookup(textCtFieldQhostRestarts), control.CountText(d.QhostRestarts), kittui.StyleText},
	}
	if d.Health != "" {
		fields = append(fields, field{t.Lookup(textCtFieldHealth), d.Health, kittui.StyleText})
	}
	foreign := d.Kind == control.ContainerKindForeign && (d.WorkingDir != "" || len(d.ConfigFiles) > 0 || len(d.EnvFiles) > 0)
	if foreign {
		dir := d.WorkingDir
		if dir == "" {
			dir = t.Lookup(textNoValue)
		}
		fields = append(fields, field{t.Lookup(textCtFieldDir), dir, kittui.StyleText})
	}
	lines = append(lines, m.fieldLines(fields, width)...)
	lines = append(lines, "")
	section := func(key kittui.TextID, texts func(width int) []string) {
		lines = append(lines, m.framed(t.Lookup(key), "", width, 0, func(width int) []string {
			if body := texts(width); len(body) > 0 {
				return body
			}
			return []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textCtNone), width)}
		})...)
	}
	plain := func(texts []string) func(width int) []string {
		return func(width int) []string { return m.plainLines(texts, width) }
	}
	if foreign {
		section(textCtComposeFiles, plain(d.ConfigFiles))
		section(textCtEnvFiles, plain(d.EnvFiles))
	}
	section(textCtHealth, func(w int) []string { return m.healthLines(d.HealthCheck, w) })
	lines = append(lines, m.containerStatsSection(width)...)
	section(textCtPorts, plain(portTexts(d.Ports)))
	section(textCtMounts, plain(m.mountTexts(d.Mounts)))
	section(textCtNetworks, plain(networkTexts(d.Networks)))
	section(textCtLabels, plain(labelTexts(d.Labels)))
	section(textCtEnvNames, plain(d.EnvNames))
	return lines
}

// detailGroup says which stack, project or single container a container belongs to.
func (m *Model) detailGroup(d control.ContainerDetail) string {
	switch d.Kind {
	case control.ContainerKindOwn, control.ContainerKindForeign:
		return m.groupTitle(control.ContainerGroup{Kind: d.Kind, Name: d.Project, Conflict: d.Conflict})
	}
	return m.text.Lookup(textCtKindSingle)
}

func (m *Model) plainLines(texts []string, width int) []string {
	out := make([]string, len(texts))
	for i, s := range texts {
		out[i] = m.line(detailIndent, kittui.StyleText, s, width)
	}
	return out
}

func portTexts(ports []control.ContainerPort) []string {
	out := make([]string, len(ports))
	for i, p := range ports {
		s := fmt.Sprintf("%d/%s", p.PrivatePort, p.Protocol)
		if p.PublicPort != 0 {
			s = fmt.Sprintf("%s:%d->%s", p.HostIP, p.PublicPort, s)
		}
		out[i] = s
	}
	return out
}

func (m *Model) mountTexts(mounts []control.ContainerMount) []string {
	out := make([]string, len(mounts))
	for i, mt := range mounts {
		src := mt.Source
		if mt.Name != "" {
			src = mt.Name
		}
		out[i] = fmt.Sprintf("%s %s:%s", mt.Type, src, mt.Destination)
		if mt.ReadOnly {
			out[i] += " (" + m.text.Lookup(textCtReadOnly) + ")"
		}
	}
	return out
}

func networkTexts(networks []control.ContainerNetwork) []string {
	out := make([]string, len(networks))
	for i, n := range networks {
		out[i] = strings.TrimSpace(n.Name + " " + n.IPAddress)
	}
	return out
}

func labelTexts(labels map[string]string) []string {
	out := make([]string, 0, len(labels))
	for k, v := range labels {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return out
}
