package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The Storage page of Settings: every store of the host service and of the deploy services.
var toStorage = keys("tab:platform/storage", "down")

func oldestAt(day int) *time.Time {
	t := at(day, 3, 4)
	return &t
}

// storageBackend has a host service with a store that keeps everything and a deploy service with two others.
func storageBackend() *fakeBackend {
	b := settingsBackend()
	b.setStorage(fakeStorage{
		host: control.StorageResult{Stores: []control.StorageInfo{
			{Key: "metrics.db", Name: "Usage history", SizeBytes: 3 << 20, Oldest: oldestAt(2), Retention: control.StorageRetention{Detail: "raw 24h, minutes 7d, hours 365d"}},
			{Key: "transitions/", Name: "Host change records", SizeBytes: 4096},
		}},
		by: map[string]control.StorageResult{control.EngineSystem: {Stores: []control.StorageInfo{
			{Key: "audit/", Name: "Action log", SizeBytes: 2048, Oldest: oldestAt(5), Retention: control.StorageRetention{Seconds: 90 * 86400}},
			{Key: "deploy/state.json", Name: "Run history", SizeBytes: 10, Retention: control.StorageRetention{Count: 50}},
		}}},
	})
	return b
}

func TestStoragePageShowsEveryStoreOfEveryService(t *testing.T) {
	m := newTestModel(t, i18n.English, storageBackend(), 160, 24)
	send(m, toStorage...)
	if m.set.page != pageStorage {
		t.Fatalf("page %q", m.set.page)
	}
	contains(t, m, "Usage history", "3.0 MiB", "2026-10-02 03:04", "own rule",
		"Host change records", "4.0 KiB", "none", "Action log", "90d", "Run history", "50 entries", "Host", "Deploy", "clean up")
}

// longStoreBackend has the longest names and retentions a host shows.
func longStoreBackend() *fakeBackend {
	b := storageBackend()
	b.engines = []string{control.EngineSystem, "rootless:alice"}
	b.setStorage(fakeStorage{
		host: control.StorageResult{Stores: []control.StorageInfo{
			{Key: "metrics.db", Name: "Usage history", SizeBytes: 3 << 20, Oldest: oldestAt(2),
				Retention: control.StorageRetention{Seconds: 365 * 86400, Count: 1000, Detail: "raw 24h, minutes 7d"}},
		}},
		by: map[string]control.StorageResult{"rootless:alice": {Stores: []control.StorageInfo{
			{Key: "station-orders/", Name: "Orders of control stations", SizeBytes: 1023 << 10, Oldest: oldestAt(5),
				Retention: control.StorageRetention{Count: 1000, Detail: "runs per stack, their logs with them"}},
			{Key: "handover/", Name: "Stack handovers", SizeBytes: 10, Retention: control.StorageRetention{Detail: "until the handover ends"}},
		}}},
	})
	return b
}

func TestStorageListCutsNoValue(t *testing.T) {
	for lang, want := range map[i18n.Lang][]string{i18n.English: {"1000 entries", "own rule"}, i18n.German: {"1000 Einträge", "eigene Regel"}} {
		for _, width := range []int{80, 100, 120} {
			m := newTestModel(t, lang, longStoreBackend(), width, 24)
			send(m, toStorage...)
			contains(t, m, append(want, "Orders of control stations", "Deploy rootless:alice", "365d")...)
			if strings.Contains(m.render(), "…") {
				t.Errorf("%s at %d columns cuts a value:\n%s", lang, width, m.render())
			}
		}
	}
}

func TestEnterShowsEveryValueOfAStore(t *testing.T) {
	for _, width := range []int{80, 120} {
		m := newTestModel(t, i18n.English, longStoreBackend(), width, 24)
		send(m, seq(toStorage, keys("enter"))...)
		contains(t, m, "Service       Host", "Name          Usage history", "Size          3.0 MiB", "Oldest entry  2026-10-02 03:04",
			"Retention     365d", "              1000 entries", "              raw 24h, minutes 7d")
		send(m, "esc")
		if m.modal != nil {
			t.Fatal("esc did not close the values")
		}
	}
}

func TestAClickOnAStoreShowsItsValues(t *testing.T) {
	m := listClickModel(t, storageBackend(), toStorage...)
	clickOn(t, m, "Run history")
	contains(t, m, "Name          Run history", "Retention     50 entries")
}

func TestTheValuesOfAStoreOfferTheCleanup(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, storageBackend(), 160, 30)
	send(m, seq(toStorage, keys("enter", "u"))...)
	contains(t, m, "older than its retention")
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], storageCleanArgs) {
		t.Fatalf("commands %v", got)
	}
}

func TestStoragePageNamesAServiceThatCannotBeReadAndShowsTheOthers(t *testing.T) {
	b := storageBackend()
	b.engines = []string{control.EngineSystem, "rootless:alice"}
	b.setStorage(fakeStorage{
		host: control.StorageResult{Stores: []control.StorageInfo{{Key: "metrics.db", Name: "Usage history", SizeBytes: 1024}}},
		errs: map[string]error{"rootless:alice": errors.New("not running")},
	})
	m := newTestModel(t, i18n.English, b, 160, 24)
	send(m, toStorage...)
	contains(t, m, "Usage history", "Deploy rootless:alice could not be read", "not running")
}

func TestStoragePageIsGerman(t *testing.T) {
	m := newTestModel(t, i18n.German, storageBackend(), 160, 24)
	send(m, toStorage...)
	contains(t, m, "Speicher", "ÄLTESTER EINTRAG", "AUFBEWAHRUNG", "keine", "50 Einträge", "aufräumen")
}

func TestStorageCleanAsksThenRunsTheCommandThroughSudo(t *testing.T) {
	b := storageBackend()
	m, f := sudoDetailModel(t, i18n.English, b, 160, 30)
	f.report = `[{"service":"host","store":"metrics.db","freed":"2.0M","note":"not compacted, too little free space: the folder has 1.0M free","freed_bytes":0,"code":"no-space","message":"the folder has 1.0M free"},` +
		`{"service":"system","store":"audit/","freed":"1.0K","note":"","freed_bytes":1024,"code":"","message":""}]`
	send(m, toStorage...)
	send(m, "u")
	contains(t, m, "older than its retention", "gone for good")
	showsCommand(t, m, storageCleanArgs)
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	if got := commandsOf(f); len(got) != 1 || !slices.Equal(got[0], storageCleanArgs) {
		t.Fatalf("commands %v", got)
	}
	contains(t, m, "1.0 KiB given back", "Host, Usage history", "too little free space", "Deploy system, Action log: freed 1.0 KiB")
	if m.modal != nil && strings.Contains(m.render(), "Cleaned up") {
		send(m, "esc")
	}
	contains(t, m, "Usage history")
}

func TestStorageCleanDoesNotRunAfterNo(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, storageBackend(), 160, 30)
	send(m, toStorage...)
	send(m, "u", "n")
	if len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("after n: %+v, question %v", f.reqs, m.modal != nil)
	}
}

func TestStorageCleanFailureIsShown(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, storageBackend(), 160, 30)
	f.report = `{}`
	send(m, toStorage...)
	send(m, "u", "y")
	if toldFailure(m) == "" {
		t.Fatalf("no failure shown: %q %v\n%s", toldNotice(m), f.reqs, m.render())
	}
}

func TestStorageCleanIsInTheActionOverviewOfThePage(t *testing.T) {
	for lang, want := range map[i18n.Lang]string{i18n.English: "clean up", i18n.German: "aufräumen"} {
		m := newTestModel(t, lang, storageBackend(), 160, 30)
		send(m, toStorage...)
		send(m, "k")
		if m.actionOv == nil {
			t.Fatal("k did not open the action overview")
		}
		contains(t, m, "u", want)
	}
}

func TestStorageCleanIsNotOfferedBeforeTheStoresAreRead(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, storageBackend(), 160, 30)
	send(m, "tab:platform/storage")
	m.set.storage = part{}
	send(m, "u")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatal("the key asked before the stores were read")
	}
}

func TestGoldenSettingsStorage(t *testing.T) {
	goldenScreens(t, "settings.storage", settingsRows, storageBackend, toStorage...)
}

func TestGoldenSettingsStorageEntry(t *testing.T) {
	goldenScreens(t, "settings.storage.entry", settingsRows, longStoreBackend, seq(toStorage, keys("enter"))...)
}

func TestGoldenSettingsStorageUnreadable(t *testing.T) {
	goldenScreens(t, "settings.storage.unread", settingsRows, func() *fakeBackend {
		b := storageBackend()
		b.engines = []string{control.EngineSystem, "rootless:alice"}
		b.setStorage(fakeStorage{
			host: control.StorageResult{Stores: []control.StorageInfo{{Key: "metrics.db", Name: "Usage history", SizeBytes: 1024}}},
			errs: map[string]error{"rootless:alice": errors.New("not running")},
		})
		return b
	}, toStorage...)
}

func TestGoldenSettingsStorageCleanQuestion(t *testing.T) {
	goldenScreens(t, "settings.storage.confirm", settingsRows, storageBackend, seq(toStorage, keys("u"))...)
}

func TestGoldenSettingsStorageCleaned(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, f := sudoDetailModel(t, lang, storageBackend(), dim[0], dim[1])
				f.report = `[{"service":"host","store":"metrics.db","freed":"0B","note":"not compacted, too little free space: the folder has 1.0M free, the file needs 3.0M","freed_bytes":0,"code":"no-space","message":"the folder has 1.0M free, the file needs 3.0M"},` +
					`{"service":"system","store":"audit/","freed":"1.0K","note":"","freed_bytes":1024,"code":"","message":""}]`
				send(m, seq(toStorage, keys("u", "y"))...)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "settings.storage.cleaned."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestStorageCleanShowsTheMessageOfAStoreThatCouldNotBeCleaned(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, storageBackend(), 160, 30)
	f.report = `[{"service":"system","store":"audit/","freed":"0B","note":"a day file is in use","freed_bytes":0,"code":"busy","message":"a day file is in use"}]`
	send(m, seq(toStorage, keys("u", "y"))...)
	contains(t, m, "Deploy system, Action log: freed 0 B, a day file is in use")
}
