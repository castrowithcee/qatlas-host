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
var toStorage = keys("4", "up", "right", "right", "right", "right", "right", "right", "down")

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
	contains(t, m, "Usage history", "3.0 MiB", "2026-10-02 03:04", "raw 24h, minutes 7d, hours 365d",
		"Host change records", "4.0 KiB", "none", "Action log", "90d", "Run history", "50 entries", "Host", "Deploy", "clean up")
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
	send(m, "'")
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
	send(m, "'", "n")
	if len(f.reqs) != 0 || m.modal != nil {
		t.Fatalf("after n: %+v, question %v", f.reqs, m.modal != nil)
	}
}

func TestStorageCleanFailureIsShown(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, storageBackend(), 160, 30)
	f.report = `{}`
	send(m, toStorage...)
	send(m, "'", "y")
	if m.failure == "" {
		t.Fatalf("no failure shown: %q %v\n%s", m.notice, f.reqs, m.render())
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
		contains(t, m, "'", want)
	}
}

func TestStorageCleanIsNotOfferedBeforeTheStoresAreRead(t *testing.T) {
	m, f := sudoDetailModel(t, i18n.English, storageBackend(), 160, 30)
	send(m, "4", "up", "right", "right", "right", "right", "right", "right")
	m.set.storage = part{}
	send(m, "'")
	if m.modal != nil || len(f.reqs) != 0 {
		t.Fatal("the key asked before the stores were read")
	}
}

func TestGoldenSettingsStorage(t *testing.T) {
	goldenScreens(t, "settings.storage", settingsRows, storageBackend, toStorage...)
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
	goldenScreens(t, "settings.storage.confirm", settingsRows, storageBackend, seq(toStorage, keys("'"))...)
}

func TestGoldenSettingsStorageCleaned(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, f := sudoDetailModel(t, lang, storageBackend(), dim[0], dim[1])
				f.report = `[{"service":"host","store":"metrics.db","freed":"0B","note":"not compacted, too little free space: the folder has 1.0M free, the file needs 3.0M","freed_bytes":0,"code":"no-space","message":"the folder has 1.0M free, the file needs 3.0M"},` +
					`{"service":"system","store":"audit/","freed":"1.0K","note":"","freed_bytes":1024,"code":"","message":""}]`
				send(m, seq(toStorage, keys("'", "y"))...)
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
	send(m, seq(toStorage, keys("'", "y"))...)
	contains(t, m, "Deploy system, Action log: freed 0 B, a day file is in use")
}
