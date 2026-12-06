package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The Storage page lists every store of the host service and of each deploy service: its name in plain words, its
// size, its oldest entry and how long it keeps its data. It shows no raw data. Cleaning up applies every retention at
// once and hands the space back; it is the command `storage clean`, which needs root, so it runs through sudo like the
// other changes of the host. A service that cannot be read is named above the list and the others are still shown.

// storageHostService names the host service in the command output, as `qhost storage` does.
const storageHostService = "host"

// storageCleanArgs is the command the page runs through sudo: no question of its own, JSON on standard output.
var storageCleanArgs = []string{"storage", "clean", "--yes", "--output", "json"}

// HostStorage reads the stores of the host service.
type HostStorage interface {
	Storage(ctx context.Context) (control.StorageResult, error)
}

// StorageBackend is the part of the Backend that reads the stores of the deploy service the context names; it needs no
// root. The backend of the command line has it, and a Backend without it shows the stores of the host service only.
type StorageBackend interface {
	Storage(ctx context.Context) (control.StorageResult, error)
}

// Storage reads the stores of the deploy service of the channel.
func (b *ChannelBackend) Storage(ctx context.Context) (res control.StorageResult, err error) {
	err = b.call(ctx, control.StorageCommand, nil, &res)
	return res, err
}

// Storage implements HostStorage.
func (h *HostChannel) Storage(ctx context.Context) (res control.StorageResult, err error) {
	err = client.Do(ctx, h.endpoint, client.CallTimeout, control.StorageCommand, nil, &res)
	return res, err
}

// storageRead is what one service answered; service is storageHostService or the engine of a deploy service.
type storageRead struct {
	service string
	res     control.StorageResult
	err     error
}

// storageList is the answer of the read of the page, one entry per service in the order host, then the engines.
type storageList []storageRead

// storageReader is the read of the page. It takes what it needs from the model first, as it runs off the event loop.
func (m *Model) storageReader() func() (any, error) {
	ctx, host, engines := m.ctx, m.hostStorage, m.windowEngines()
	b, _ := m.backend.(StorageBackend)
	return func() (any, error) {
		var out storageList
		if host != nil {
			res, err := host.Storage(ctx)
			out = append(out, storageRead{service: storageHostService, res: res, err: err})
		}
		for _, e := range engines {
			if b == nil {
				break
			}
			c := ctx
			if e != "" {
				c = WithEngine(ctx, e)
			}
			res, err := b.Storage(c)
			out = append(out, storageRead{service: e, res: res, err: err})
		}
		return out, nil
	}
}

func newStorageList(keys *kittui.Keymap, text kittui.Translator) (*kittui.List, error) {
	l, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{{Title: textColStorageService}, {Title: textColName},
		{Title: textColSize, Right: true}, {Title: textColOldest, Optional: true}, {Title: textColRetention, Flex: true}},
		Keys: listKeys(), Search: kittui.SearchByKey, Empty: textStorageEmpty}, keys, text)
	if err == nil {
		l.SetFocused(true)
	}
	return l, err
}

// serviceLabel names a service in the list and in the result of a cleanup.
func (m *Model) serviceLabel(service string) string {
	if service == storageHostService {
		return m.text.Lookup(textStorageHost)
	}
	return strings.TrimSpace(m.text.Lookup(textStorageDeploy, service))
}

// retentionText says how long a store keeps its data, or none.
func (m *Model) retentionText(r control.StorageRetention) string {
	if r.None() {
		return m.text.Lookup(textStorageNone)
	}
	var parts []string
	if r.Seconds > 0 {
		parts = append(parts, control.FormatRetention(r.Seconds))
	}
	if r.Count > 0 {
		parts = append(parts, m.text.Lookup(textStorageEntries, r.Count))
	}
	if r.Detail != "" {
		parts = append(parts, r.Detail)
	}
	return strings.Join(parts, ", ")
}

// setStores takes the answer of the read: the stores of the services that answered fill the list.
func (m *Model) setStores(reads storageList) {
	s := m.set
	s.stores = reads
	var items []kittui.ListItem
	for _, r := range reads {
		for _, st := range r.res.Stores {
			oldest := m.text.Lookup(textNoValue)
			if st.Oldest != nil {
				oldest = st.Oldest.In(m.loc).Format(modifiedLayout)
			}
			items = append(items, kittui.ListItem{ID: kittui.ItemID(r.service + "/" + st.Key),
				Cells: []string{m.serviceLabel(r.service), st.Name, humanSize(max(st.SizeBytes, 0)), oldest, m.retentionText(st.Retention)}})
		}
	}
	if err := s.storeList.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
	}
}

// storageHead names the services that could not be read.
func (m *Model) storageHead(width int) []string {
	var lines []string
	for _, r := range m.set.stores {
		if r.err != nil {
			lines = append(lines, m.wrapped(2, kittui.StyleWarn, m.text.Lookup(textStorageUnread, m.serviceLabel(r.service), m.serviceText(r.err)), width)...)
		}
	}
	return lines
}

// storageReady reports whether the page has read its stores, so that cleaning up is offered.
func (m *Model) storageReady() bool { return m.set.storage.loaded && m.set.storage.err == nil }

func (m *Model) storageHints() []kittui.Hint {
	if !m.storageReady() {
		return nil
	}
	return []kittui.Hint{{Action: actStorageClean, Label: textKeyStorageClean, Priority: 3}}
}

func (m *Model) storageBar() []kittui.BarAction {
	if !m.storageReady() {
		return nil
	}
	return []kittui.BarAction{barAction(actStorageClean, textKeyStorageClean, kittui.ButtonNormal)}
}

func (m *Model) storageAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if id != actStorageClean || !m.storageReady() {
		return nil, false
	}
	t := m.text
	m.askSudo(sudoAsk{title: textTitleStorageClean, question: t.Lookup(textAskStorageClean), consequence: t.Lookup(textWhatStorageClean),
		danger: true, args: storageCleanArgs, done: m.storageCleaned})
	return nil, true
}

// cleanedStore is a row of the answer of `storage clean`.
type cleanedStore struct {
	Service    string `json:"service"`
	Store      string `json:"store"`
	FreedBytes int64  `json:"freed_bytes"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

// storageCleaned shows what the cleanup gave back for each store and reads the page again.
func (m *Model) storageCleaned(r sudoRun) tea.Cmd {
	t := m.text
	var rows []cleanedStore
	if !r.decode(&rows) {
		m.failure = t.Lookup(kittui.TextError, r.problem)
		return nil
	}
	var total int64
	details := make([]string, len(rows))
	for i, row := range rows {
		total += row.FreedBytes
		details[i] = m.cleanedLine(row)
	}
	m.tell(textSettingDoneTitle, t.Lookup(textDoneStorageClean, humanSize(total)), details)
	m.set.storage = part{}
	return m.loadPage(true)
}

func (m *Model) cleanedLine(row cleanedStore) string {
	t := m.text
	who := t.Lookup(textStorageWho, m.serviceLabel(row.Service), m.storeName(row.Service, row.Store))
	switch {
	case row.Code == control.CodeNoSpace:
		return t.Lookup(textStorageNoSpace, who, humanSize(row.FreedBytes), kittui.Escape(row.Message))
	case row.Message != "":
		return t.Lookup(textStorageNote, who, humanSize(row.FreedBytes), kittui.Escape(row.Message))
	}
	return t.Lookup(textStorageFreed, who, humanSize(row.FreedBytes))
}

// storeName is the name the page showed for a store, or its key where the page did not show it.
func (m *Model) storeName(service, key string) string {
	for _, r := range m.set.stores {
		if i := slices.IndexFunc(r.res.Stores, func(s control.StorageInfo) bool { return r.service == service && s.Key == key }); i >= 0 {
			return r.res.Stores[i].Name
		}
	}
	return key
}

// storageKeys is the key of cleaning up. The letters c and u, and their capitals, are taken or reserved for other
// actions, every other letter of the name is in use and so are ctrl+c and the signs on the number row and the
// brackets, so it is a sign that none uses.
func storageKeys() []kittui.Action {
	return []kittui.Action{act(actStorageClean, kittui.LevelLetter, textKeyStorageClean, "'")}
}
