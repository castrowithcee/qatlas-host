package stacks

import (
	"reflect"
	"strings"
	"testing"
)

const groupCompose = "services:\n  sched:\n    image: registry.example.test/acme/sched:${SCHED_VERSION}\n" +
	"  runner:\n    image: registry.example.test/acme/runner:${RUNNER_VERSION}\n" +
	"  db:\n    image: registry.example.test/other/db:${DB_VERSION}\n"

func TestUpdateGroupsSetting(t *testing.T) {
	r, err := ParseSettings([]byte("version: 2\nupdate:\n  groups:\n    acme: [SCHED_VERSION, RUNNER_VERSION]\n"))
	if err != nil || !reflect.DeepEqual(r.Update.Groups, map[string][]string{"acme": {"SCHED_VERSION", "RUNNER_VERSION"}}) {
		t.Fatalf("rules = %+v, err = %v", r.Update, err)
	}
	if name, vars := r.Update.GroupOf("RUNNER_VERSION"); name != "acme" || len(vars) != 2 {
		t.Errorf("GroupOf = %q, %v", name, vars)
	}
	if name, _ := r.Update.GroupOf("DB_VERSION"); name != "" {
		t.Errorf("GroupOf(DB_VERSION) = %q", name)
	}
	data := string(mustEncode(t, r))
	if !strings.Contains(data, "  groups:\n    acme:\n      - SCHED_VERSION\n      - RUNNER_VERSION\n") {
		t.Fatalf("encoded:\n%s", data)
	}
	back, err := ParseSettings([]byte(data))
	if err != nil || !reflect.DeepEqual(back.Update.Groups, r.Update.Groups) {
		t.Errorf("round trip: %+v, %v", back, err)
	}
	// Settings without groups stay as they were, so older versions still read the file.
	r, err = ParseSettings([]byte("version: 2\nupdate:\n  major: direct\n"))
	if err != nil || r.Update.Groups != nil || strings.Contains(string(mustEncode(t, r)), "groups") {
		t.Errorf("without groups: %+v, %v", r.Update, err)
	}
}

func TestUpdateGroupsSettingRefusesBadEntries(t *testing.T) {
	for bad, want := range map[string]string{
		"groups: {acme: [A_VERSION]}":                                  "at least two",
		"groups: {acme: [A_VERSION, A_VERSION]}":                       "listed twice",
		"groups: {one: [A_VERSION, B_VERSION], two: [B_VERSION, C_V]}": "already in the group one",
		"groups: {acme: [A_VERSION, '1b_version']}":                    "not a variable name",
		"groups: {Not A Name: [A_VERSION, B_VERSION]}":                 "not a group name",
	} {
		if _, err := ParseSettings([]byte("version: 2\nupdate:\n  " + bad + "\n")); err == nil || !strings.Contains(err.Error(), "update.groups.") || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
}

func groupFiles(env, settings string) map[string]string {
	return map[string]string{"compose.yaml": groupCompose, ".env": env, settingsKey: settings}
}

func TestUpdateGroupsAreCheckedAgainstTheStack(t *testing.T) {
	const same = "SCHED_VERSION=1.0.0\nRUNNER_VERSION=1.0.0\nDB_VERSION=5.0.0\n"
	const group = "version: 2\nupdate:\n  groups:\n    acme: [SCHED_VERSION, RUNNER_VERSION]\n"
	check := func(env, settings string) error {
		root := t.TempDir()
		writeStack(t, root, "demo-stack", map[string]string{"compose.yaml": groupCompose, ".env": env})
		rules, err := ParseSettings([]byte(settings))
		if err != nil {
			t.Fatal(err)
		}
		s, ok := WithSettings(root, "demo-stack", rules)
		if !ok {
			t.Fatal("stack not detected")
		}
		return s.Err
	}
	if err := check(same, group); err != nil {
		t.Errorf("a group with one version: %v", err)
	}
	err := check("SCHED_VERSION=1.0.0\nRUNNER_VERSION=1.1.0\nDB_VERSION=5.0.0\n", group)
	if err == nil || !strings.Contains(err.Error(), "update.groups.acme") || !strings.Contains(err.Error(), "same current version") {
		t.Errorf("different versions: %v", err)
	}
	err = check(same, "version: 2\nupdate:\n  groups:\n    acme: [SCHED_VERSION, NOPE_VERSION]\n")
	if err == nil || !strings.Contains(err.Error(), "NOPE_VERSION") {
		t.Errorf("unknown variable: %v", err)
	}
}

func TestUpdateGroupsInSavedSettingsOnlyReport(t *testing.T) {
	s := one(t, groupFiles("SCHED_VERSION=1.0.0\nRUNNER_VERSION=1.1.0\nDB_VERSION=5.0.0\n",
		"version: 2\nupdate:\n  groups:\n    acme: [SCHED_VERSION, NOPE_VERSION]\n"))
	if s.Err != nil || len(s.UnusedRules) != 1 || s.UnusedRules[0].Field != "update.groups" || s.UnusedRules[0].Variable != "NOPE_VERSION" {
		t.Errorf("stack err = %v, unused = %v", s.Err, s.UnusedRules)
	}
}
