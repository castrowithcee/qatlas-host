package stacks

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSettingsAreFoundByProjectName(t *testing.T) {
	root := t.TempDir()
	write(t, root, "demo-folder/compose.yaml", named("demo-app"))
	write(t, root, SettingsPath("demo-app"), "version: 1\nupdate:\n  mode: automatic\n")
	write(t, root, SettingsPath("demo-folder"), "version: 1\nupdate:\n  mode: sometimes\n")
	list, err := Load(root)
	if err != nil || len(list) != 1 {
		t.Fatalf("Load: %v, %d stacks", err, len(list))
	}
	if s := list[0]; s.Err != nil || s.Name != "demo-app" || s.UpdateMode() != ModeAutomatic {
		t.Fatalf("stack = %+v", s)
	}
}

func TestSettingsFolderIsNoStack(t *testing.T) {
	root := t.TempDir()
	write(t, root, "demo-stack/compose.yaml", appCompose)
	write(t, root, SettingsPath("demo-stack"), "version: 1\n")
	write(t, root, ".qatlas/compose.yaml", appCompose)
	if m := load(t, root); len(m) != 1 || m["demo-stack"].Rules == nil {
		t.Fatalf("stacks = %+v", m)
	}
}

func TestOldRulesFileIsNotRead(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": appCompose, OldRulesFile: "version: 1\nupdate:\n  mode: automatic\n"})
	if s.Err != nil || s.Rules != nil || s.UpdateMode() != ModeNone || !s.OldRulesFile {
		t.Fatalf("stack = %+v", s)
	}
	if s := one(t, map[string]string{"compose.yaml": appCompose}); s.OldRulesFile {
		t.Error("OldRulesFile set without the file")
	}
}

func TestComposeFilesOfSettingsMustKeepTheName(t *testing.T) {
	s := one(t, map[string]string{
		"compose.yaml": appCompose, "other.yaml": named("other-name"),
		settingsKey: "version: 1\ncompose:\n  files: [compose.yaml, other.yaml]\n",
	})
	wantErr(t, s, "stack demo-stack", "project name other-name", "belong to demo-stack")
	var re *RulesError
	if !errors.As(s.Err, &re) || s.Name != "demo-stack" {
		t.Fatalf("err = %#v, name = %q", s.Err, s.Name)
	}

	// COMPOSE_PROJECT_NAME fixes the name, whatever the files say.
	s = loadFolder(t, "demo-stack", map[string]string{
		"compose.yaml": appCompose, "other.yaml": named("other-name"), ".env": "COMPOSE_PROJECT_NAME=demo-stack\n",
		settingsKey: "version: 1\ncompose:\n  files: [compose.yaml, other.yaml]\n",
	})
	if s.Err != nil || len(s.ComposeFiles) != 2 {
		t.Fatalf("stack = %+v", s)
	}
}

func TestSettingsReplaceABrokenComposeFileWhenTheNameIsFixed(t *testing.T) {
	s := loadFolder(t, "demo-stack", map[string]string{
		"stack.yaml": appCompose, ".env": "COMPOSE_PROJECT_NAME=demo-stack\nCOMPOSE_FILE=missing.yaml\n",
		settingsKey: "version: 1\ncompose:\n  files: [stack.yaml]\n",
	})
	if s.Err != nil || strings.Join(s.ComposeFiles, ",") != "stack.yaml" {
		t.Fatalf("stack = %+v", s)
	}
	wantErr(t, loadFolder(t, "demo-stack", map[string]string{
		"compose.yaml": appCompose, ".env": "COMPOSE_PROJECT_NAME=demo-stack\nCOMPOSE_FILE=missing.yaml\n",
	}), "COMPOSE_FILE")
}

func TestWithSettingsChecksAgainstTheStack(t *testing.T) {
	root := t.TempDir()
	write(t, root, "demo-stack/compose.yaml", appCompose)
	write(t, root, SettingsPath("demo-stack"), "version: 1\nupdate:\n  mode: sometimes\n")
	good, err := ParseSettings([]byte("version: 1\nupdate:\n  tags:\n    DEMO_VERSION: '^1\\.'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := WithSettings(root, "demo-stack", good); !ok || s.Err != nil || s.Rules != good {
		t.Fatalf("stack = %+v", s)
	}
	bad, err := ParseSettings([]byte("version: 1\nupdate:\n  tags:\n    OTHER_VERSION: '.*'\n"))
	if err != nil {
		t.Fatal(err)
	}
	s, _ := WithSettings(root, "demo-stack", bad)
	if s.Err != nil || s.Rules != bad || len(s.UnusedRules) != 1 || s.UnusedRules[0] != (UnusedRule{"update.tags", "OTHER_VERSION"}) {
		t.Fatalf("stack = %+v", s)
	}
	wrong, err := ParseSettings([]byte("version: 1\ncompose:\n  files: [missing.yaml]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := WithSettings(root, "demo-stack", wrong); !IsSettingsError(s.Err) {
		t.Fatalf("other settings problems stay errors: %v", s.Err)
	}
	if _, ok := WithSettings(root, "missing", good); ok {
		t.Error("a missing folder is a stack")
	}
}

func TestParseSettingsTakesJSON(t *testing.T) {
	r, err := ParseSettings([]byte(`{"version":1,"update":{"mode":"automatic"},"backup":{"paths":["data"]}}`))
	if err != nil || r.Update.Mode != ModeAutomatic || r.Backup.Paths[0] != "data" {
		t.Fatalf("rules = %+v, err = %v", r, err)
	}
	if _, err := ParseSettings([]byte(`{"version":1,"updates":{}}`)); err == nil || !strings.Contains(err.Error(), "unknown field updates") {
		t.Fatalf("err = %v", err)
	}
}

func TestEncodeSettingsIsCanonicalBlockYAML(t *testing.T) {
	r, err := ParseSettings([]byte(`{"version":1,"compose":{"files":["compose.yaml","compose.prod.yaml"]},
		"update":{"mode":"automatic","tags":{"DEMO_VERSION":"^[0-9]+\\.[0-9]+$","APP_VERSION":"^1"}, "changelog":{"DEMO_VERSION":"https://github.com/example-org/example-app.git"}},
		"backup":{"paths":["data/db"],"volumes":["demo_db"],"command":["pg_dump","--clean"],"retention":{"max_age_days":30}},
		"check":{"containers":false,"http":{"url":"http://localhost:8080/health","timeout":"90s"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeSettings(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `version: 2
compose:
  files:
    - compose.yaml
    - compose.prod.yaml
update:
  mode: automatic
  trigger: window
  ceiling: minor
  major: stepwise
  observe: 60
  run_limit: 30m
  tags:
    APP_VERSION: ^1
    DEMO_VERSION: ^[0-9]+\.[0-9]+$
  changelog:
    DEMO_VERSION: example-org/example-app
backup:
  paths:
    - data/db
  volumes:
    - demo_db
  command:
    - pg_dump
    - --clean
  retention:
    max_age_days: 30
check:
  containers: false
  http:
    url: http://localhost:8080/health
    status: 200
    ready_within: 5m
    request_timeout: 10s
`
	if string(data) != want {
		t.Fatalf("encoded:\n%s\nwant:\n%s", data, want)
	}
	back, err := ParseSettings(data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := EncodeSettings(back)
	if err != nil || string(again) != want {
		t.Fatalf("second encoding differs: %v\n%s", err, again)
	}
	if !reflect.DeepEqual(back.Settings(), r.Settings()) {
		t.Errorf("settings differ after a round trip")
	}
}

func TestUpdateLineSetting(t *testing.T) {
	r, err := ParseSettings([]byte("version: 2\nupdate:\n  major: direct\n  line:\n    APP_VERSION: minor\n    DB_VERSION: major\n"))
	if err != nil || !reflect.DeepEqual(r.Update.Line, map[string]string{"APP_VERSION": LineMinor, "DB_VERSION": LineMajor}) {
		t.Fatalf("rules = %+v, err = %v", r.Update, err)
	}
	if w := LineWarnings(r); len(w) != 1 || !strings.Contains(w[0], "update.line.APP_VERSION") {
		t.Errorf("warnings = %v", w)
	}
	data, err := EncodeSettings(r)
	if err != nil || !strings.Contains(string(data), "  line:\n    APP_VERSION: minor\n    DB_VERSION: major\n") {
		t.Fatalf("encoded: %v\n%s", err, data)
	}
	// Settings without line stay as they were, in the file and without a warning.
	r, err = ParseSettings([]byte("version: 2\nupdate:\n  major: direct\n"))
	if err != nil || r.Update.Line != nil || LineWarnings(r) != nil || strings.Contains(string(mustEncode(t, r)), "line") {
		t.Errorf("without line: %+v, %v", r.Update, err)
	}
	s := one(t, map[string]string{"compose.yaml": "services:\n  app:\n    image: registry.example.test/demo/app:${APP_VERSION}\n", ".env": "APP_VERSION=1.0.0\n",
		settingsKey: "version: 2\nupdate:\n  line:\n    NOPE_VERSION: minor\n"})
	if len(s.UnusedRules) != 1 || s.UnusedRules[0].Field != "update.line" {
		t.Errorf("unused = %v", s.UnusedRules)
	}
}

func mustEncode(t *testing.T, r *Rules) []byte {
	t.Helper()
	data, err := EncodeSettings(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestUpdateLineSettingRefusesBadEntries(t *testing.T) {
	for _, bad := range []string{"line: {APP_VERSION: patch}", "line: {'1APP': minor}"} {
		if _, err := ParseSettings([]byte("version: 2\nupdate:\n  " + bad + "\n")); err == nil || !strings.Contains(err.Error(), "update.line.") {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}

func TestEncodeSettingsWritesTheDefaults(t *testing.T) {
	r, err := ParseSettings([]byte("version: 1\nbackup: {paths: [data]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeSettings(r)
	if err != nil {
		t.Fatal(err)
	}
	want := "version: 2\nupdate:\n  mode: manual\n  trigger: window\n  ceiling: minor\n  major: stepwise\n  observe: 60\n  run_limit: 30m\nbackup:\n  paths:\n    - data\n" +
		"  retention:\n    keep: 7\ncheck:\n  containers: true\n"
	if string(data) != want {
		t.Fatalf("encoded:\n%s", data)
	}
}

func TestUpdateObserveSetting(t *testing.T) {
	for _, c := range []struct {
		body string
		want time.Duration
	}{
		{"version: 1\n", DefaultObserveMinutes * time.Minute},
		{"version: 1\nupdate: {mode: automatic}\n", time.Hour},
		{"version: 1\nupdate: {observe: 0}\n", 0},
		{"version: 1\nupdate: {observe: 1440}\n", 24 * time.Hour},
		{`{"version":1,"update":{"observe":15}}`, 15 * time.Minute},
	} {
		r, err := ParseSettings([]byte(c.body))
		if err != nil || r.Update.Observe != c.want {
			t.Fatalf("%q: observe %v, err %v", c.body, r, err)
		}
		back, err := ParseSettings(mustEncode(t, r))
		if err != nil || back.Update.Observe != c.want || *r.Settings().Update.Observe != int(c.want/time.Minute) {
			t.Fatalf("%q: round trip %v, %v", c.body, back, err)
		}
	}
	for _, body := range []string{"version: 1\nupdate: {observe: -1}\n", "version: 1\nupdate: {observe: soon}\n"} {
		if _, err := ParseSettings([]byte(body)); err == nil {
			t.Fatalf("%q was accepted", body)
		}
	}
	if _, err := ParseSettings([]byte("version: 1\nupdate: {observe: 1441}\n")); err == nil ||
		!strings.Contains(err.Error(), "update.observe: must be minutes from 0 to 1440") {
		t.Fatalf("bound: %v", err)
	}
	if (Stack{}).ObserveTime() != time.Hour {
		t.Fatal("a stack without settings has no default observation time")
	}
}

func TestUpdateTriggerSettings(t *testing.T) {
	for _, c := range []struct {
		body     string
		trigger  string
		interval time.Duration
	}{
		{"version: 1\n", TriggerWindow, 0},
		{"version: 1\nupdate: {mode: automatic}\n", TriggerWindow, 0},
		{"version: 1\nupdate: {trigger: window}\n", TriggerWindow, 0},
		{"version: 1\nupdate: {trigger: webhook}\n", TriggerWebhook, 0},
		{"version: 1\nupdate: {trigger: interval}\n", TriggerInterval, time.Minute},
		{"version: 1\nupdate: {trigger: interval, interval: 30}\n", TriggerInterval, 30 * time.Second},
		{"version: 1\nupdate: {trigger: interval, interval: 86400}\n", TriggerInterval, 24 * time.Hour},
	} {
		r, err := ParseSettings([]byte(c.body))
		if err != nil {
			t.Fatalf("%q: %v", c.body, err)
		}
		st := Stack{Rules: r}
		if trigger, interval := st.UpdateTrigger(); trigger != c.trigger || interval != c.interval {
			t.Fatalf("%q: resolved %s %v", c.body, trigger, interval)
		}
		back, err := ParseSettings(mustEncode(t, r))
		if err != nil || !reflect.DeepEqual(back.Settings(), r.Settings()) {
			t.Fatalf("%q: round trip %v, %v", c.body, back, err)
		}
	}
	if trigger, interval := (Stack{}).UpdateTrigger(); trigger != TriggerWindow || interval != 0 {
		t.Fatalf("a stack without settings resolves %s %v", trigger, interval)
	}
	for _, c := range []struct{ body, msg string }{
		{"version: 1\nupdate: {trigger: interval, interval: 29}\n", "update.interval: must be seconds from 30 to 86400 (got 29)"},
		{"version: 1\nupdate: {trigger: interval, interval: 86401}\n", "update.interval: must be seconds from 30 to 86400 (got 86401)"},
		{"version: 1\nupdate: {interval: 60}\n", "update.interval: only allowed with update.trigger: interval"},
		{"version: 1\nupdate: {trigger: webhook, interval: 60}\n", "update.interval: only allowed with update.trigger: interval"},
		{"version: 1\nupdate: {trigger: cron}\n", "update.trigger: must be one of window, interval, webhook"},
	} {
		if _, err := ParseSettings([]byte(c.body)); err == nil || !strings.Contains(err.Error(), c.msg) {
			t.Fatalf("%q: %v", c.body, err)
		}
	}
}

func TestPromoteSourceIsAStackNameButNeedNotExist(t *testing.T) {
	r, err := ParseSettings([]byte(`{"version":1,"update":{"promote_source":"stage-app"}}`))
	if err != nil || r.Update.PromoteSource != "stage-app" || r.Settings().Update.PromoteSource != "stage-app" {
		t.Fatalf("rules = %+v, err = %v", r, err)
	}
	data, err := EncodeSettings(r)
	if err != nil || !strings.Contains(string(data), "  promote_source: stage-app\n") {
		t.Fatalf("encoded %q, err %v", data, err)
	}
	if r, err := ParseSettings([]byte("version: 1\n")); err != nil || r.Update.PromoteSource != "" || r.Settings().Update.PromoteSource != "" {
		t.Fatalf("default: %+v, %v", r, err)
	}
	for _, bad := range []string{"Stage", "-x", "a/b", "a b"} {
		if _, err := ParseSettings([]byte(`{"version":1,"update":{"promote_source":"` + bad + `"}}`)); err == nil || !strings.Contains(err.Error(), "update.promote_source") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
	// A source that does not exist leaves the stack readable.
	if s := one(t, map[string]string{"compose.yaml": appCompose, settingsKey: "version: 1\nupdate:\n  promote_source: gone-stack\n"}); s.Err != nil {
		t.Fatalf("err = %v", s.Err)
	}
}

func TestPromoteSourceMustNotBeTheStackItself(t *testing.T) {
	s := one(t, map[string]string{"compose.yaml": appCompose, settingsKey: "version: 1\nupdate:\n  promote_source: demo-stack\n"})
	wantErr(t, s, "promote_source", "its own source")
	if !IsSettingsError(s.Err) {
		t.Errorf("not a settings error: %v", s.Err)
	}
}

func TestPromoteCompareImagesSetting(t *testing.T) {
	for body, want := range map[string]bool{
		"version: 1\n":                                     false,
		"version: 1\npromote: {}\n":                        false,
		"version: 1\npromote: {compare_images: true}\n":    true,
		`{"version":1,"promote":{"compare_images":false}}`: false,
	} {
		r, err := ParseSettings([]byte(body))
		if err != nil || r.PromoteCompare != want {
			t.Fatalf("%q: compare %v, err %v", body, r, err)
		}
		back, err := ParseSettings(mustEncode(t, r))
		if err != nil || back.PromoteCompare != want {
			t.Fatalf("%q: round trip %v, %v", body, back, err)
		}
	}
	for _, body := range []string{"version: 1\npromote: {compare_images: sometimes}\n", "version: 1\npromote: {compare: true}\n"} {
		if _, err := ParseSettings([]byte(body)); err == nil {
			t.Fatalf("%q was accepted", body)
		}
	}
}

func TestFormat1TimeoutBecomesReadyWithin(t *testing.T) {
	for _, c := range []struct {
		timeout string
		want    time.Duration
	}{{"10s", 5 * time.Minute}, {"8m", 8 * time.Minute}, {"5m", 5 * time.Minute}} {
		r, err := ParseSettings([]byte("version: 1\ncheck: {http: {url: 'http://x.example.test', timeout: " + c.timeout + "}}\n"))
		if err != nil {
			t.Fatal(err)
		}
		if h := r.Check.HTTP; h.ReadyWithin != c.want || h.RequestTimeout != 10*time.Second {
			t.Errorf("timeout %s: %+v", c.timeout, h)
		}
		if got := *r.Settings().Version; got != 2 {
			t.Errorf("saved as format %d", got)
		}
	}
}

func TestHTTPWaitDefaultsAndLimits(t *testing.T) {
	r, err := ParseSettings([]byte("version: 2\ncheck: {http: {url: 'http://x.example.test', ready_within: 3s}}\n"))
	if err != nil || r.Check.HTTP.RequestTimeout != 3*time.Second {
		t.Fatalf("short ready_within: %v %+v", err, r)
	}
	r, err = ParseSettings([]byte("version: 2\ncheck: {http: {url: 'http://x.example.test', ready_within: 1h, request_timeout: 1m}}\n"))
	if err != nil || r.Check.HTTP.ReadyWithin != time.Hour || r.Check.HTTP.RequestTimeout != time.Minute {
		t.Fatalf("long ready_within: %v %+v", err, r)
	}
}

func TestRenamingAVersionVariableNeverNeedsTheSettingsRemoved(t *testing.T) {
	const old = "services:\n  app:\n    image: registry.example.test/demo/app:${TAG}\n"
	const renamed = "services:\n  app:\n    image: registry.example.test/demo/app:${APP_VERSION}\n"
	rules := func(vars ...string) string {
		out := "version: 1\nupdate:\n  tags:\n"
		for _, v := range vars {
			out += "    " + v + ": '^1\\.'\n"
		}
		return out + "  changelog:\n" + "    " + vars[0] + ": owner/app\n"
	}
	for _, step := range []struct {
		name, compose, env, settings string
		unused                       []string
	}{
		{"before", old, "TAG=1.0.0\n", rules("TAG"), nil},
		{"rules for the new variable first", old, "TAG=1.0.0\n", rules("APP_VERSION", "TAG"), []string{"update.tags.APP_VERSION", "update.changelog.APP_VERSION"}},
		{"compose and env renamed", renamed, "APP_VERSION=1.0.0\n", rules("APP_VERSION", "TAG"), []string{"update.tags.TAG"}},
		{"rules of the old variable removed", renamed, "APP_VERSION=1.0.0\n", rules("APP_VERSION"), nil},
	} {
		s := one(t, map[string]string{"compose.yaml": step.compose, ".env": step.env, settingsKey: step.settings})
		if s.Err != nil || s.Rules == nil {
			t.Fatalf("%s: stack = %+v", step.name, s)
		}
		var got []string
		for _, u := range s.UnusedRules {
			got = append(got, u.Field+"."+u.Variable)
		}
		if strings.Join(got, ",") != strings.Join(step.unused, ",") {
			t.Errorf("%s: unused = %v, want %v", step.name, got, step.unused)
		}
	}
}

func TestRunLimitDefaultsBoundsAndRoundTrip(t *testing.T) {
	r, err := ParseSettings([]byte("version: 2\n"))
	if err != nil || r.Update.RunLimit != DefaultRunLimit {
		t.Fatalf("default = %v, %v", r, err)
	}
	r, err = ParseSettings([]byte("version: 2\nupdate:\n  run_limit: 1h30m\n"))
	if err != nil || r.Update.RunLimit != 90*time.Minute {
		t.Fatalf("set = %v, %v", r, err)
	}
	data, err := EncodeSettings(r)
	if err != nil || !strings.Contains(string(data), "run_limit: 1h30m\n") {
		t.Fatalf("encoded = %s, %v", data, err)
	}
	for _, v := range []string{"4m59s", "6h1m", "30", "soon"} {
		if _, err := ParseSettings([]byte("version: 2\nupdate:\n  run_limit: " + v + "\n")); err == nil || !strings.Contains(err.Error(), "update.run_limit") {
			t.Errorf("%s: err = %v", v, err)
		}
	}
	for _, v := range []string{"5m", "6h"} {
		if _, err := ParseSettings([]byte("version: 2\nupdate:\n  run_limit: " + v + "\n")); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
}
