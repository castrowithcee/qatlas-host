package compose

import (
	"context"
	"strings"
	"testing"
)

const (
	webUp       = `{"Service":"web","State":"running","Health":"healthy"}`
	migrateDone = `{"Service":"migrate","State":"exited","ExitCode":0}`
)

// services is a rendered configuration with web and the given migrate service.
func services(migrate string) string {
	return `{"services":{"web":{"restart":"always"},"migrate":{` + migrate + `}}}`
}

func TestAOneShotContainerWithExitCodeZeroIsFinished(t *testing.T) {
	awaited := `{"services":{"web":{"depends_on":{"migrate":{"condition":"service_completed_successfully"}}},"migrate":{}}}`
	failed := strings.Replace(migrateDone, `"ExitCode":0`, `"ExitCode":2`, 1)
	migrateRuns := strings.Replace(migrateDone, "exited", "running", 1)
	webWaits := strings.Replace(webUp, `{`, `{"Labels":"com.docker.compose.depends_on=migrate:service_completed_successfully:false",`, 1)
	const no = `"restart":"no"`
	tests := []struct {
		name    string
		ps      []string
		config  string
		wantErr string // empty: success
		sleeps  int
	}{
		{"restart no", []string{webUp + migrateDone}, services(no), "", 0},
		{"on-failure", []string{webUp + migrateDone}, services(`"restart":"on-failure"`), "", 0},
		{"on-failure with a maximum", []string{webUp + migrateDone}, services(`"restart":"on-failure:3"`), "", 0},
		{"restart policy none", []string{webUp + migrateDone}, services(`"deploy":{"restart_policy":{"condition":"none"}}`), "", 0},
		{"restart policy on-failure", []string{webUp + migrateDone}, services(`"deploy":{"restart_policy":{"condition":"on-failure"}}`), "", 0},
		{"awaited by another service", []string{webUp + migrateDone}, awaited, "", 0},
		{"only finished containers", []string{migrateDone}, services(no), "", 0},
		{"not started yet", []string{webUp + strings.Replace(migrateDone, "exited", "created", 1), webUp + migrateDone}, services(no), "", 1},
		{"awaited and still running", []string{webWaits + migrateRuns, webWaits + migrateRuns, webWaits + migrateDone}, awaited, "", 2},
		{"awaited and never done", []string{webWaits + migrateRuns}, awaited, "not ready in time: migrate=running/unfinished web=running/healthy", 12},
		{"finished before the others", []string{strings.Replace(webUp, "healthy", "starting", 1) + migrateDone, webUp + migrateDone}, services(no), "", 1},
		{"exit code not zero, restart no", []string{webUp + failed}, services(no), "migrate=exited exited with code 2", 0},
		{"exit code not zero, on-failure", []string{webUp + failed}, services(`"restart":"on-failure"`), "exited with code 2", 0},
		{"exit code not zero, restart policy", []string{webUp + failed}, services(`"deploy":{"restart_policy":{"condition":"none"}}`), "exited with code 2", 0},
		{"exit code not zero, awaited", []string{webUp + failed}, awaited, "exited with code 2", 0},
		{"no restart policy", []string{webUp + migrateDone}, services(""), "migrate=exited exited with code 0", 0},
		{"awaited only to start", []string{webUp + migrateDone}, strings.Replace(awaited, "service_completed_successfully", "service_started", 1), "exited with code 0", 0},
		{"restart always", []string{webUp + migrateDone}, services(`"restart":"always"`), "exited with code 0", 0},
		{"restart unless-stopped", []string{webUp + migrateDone}, services(`"restart":"unless-stopped"`), "exited with code 0", 0},
		{"restart policy any", []string{webUp + migrateDone}, services(`"deploy":{"restart_policy":{"condition":"any"}}`), "exited with code 0", 0},
		{"unreadable configuration", []string{webUp + migrateDone}, "not json", "exited with code 0", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d, clk := newDeployer(&fakeRunner{ps: tc.ps, outputs: map[string]string{"config": tc.config}})
			log := &fakeLog{}
			err := d.deploy(context.Background(), newStack(t, true), log)
			if tc.wantErr == "" && (err != nil || !strings.Contains(log.text(), "migrate=finished")) {
				t.Fatalf("err = %v, log:\n%s", err, log.text())
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr) || strings.Contains(log.text(), "=finished")) {
				t.Fatalf("err = %v, want %q, log:\n%s", err, tc.wantErr, log.text())
			}
			if clk.sleeps != tc.sleeps {
				t.Errorf("sleeps = %d, want %d", clk.sleeps, tc.sleeps)
			}
		})
	}
}

func TestTheConfigurationIsReadOnceAndOnlyForAnExitCodeZero(t *testing.T) {
	starting := strings.Replace(webUp, "healthy", "starting", 1)
	for name, tc := range map[string]struct {
		ps   []string
		want int
	}{
		"all run":  {[]string{webUp}, 0},
		"finished": {[]string{starting + migrateDone, starting + migrateDone, webUp + migrateDone}, 1},
	} {
		r := &fakeRunner{ps: tc.ps, outputs: map[string]string{"config": services(`"restart":"no"`)}}
		d, _ := newDeployer(r)
		if err := d.Checker.Check(context.Background(), newStack(t, true), &fakeLog{}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := 0
		for _, c := range r.calls {
			if commandVerb(c.Args) == "config" {
				got++
			}
		}
		if got != tc.want {
			t.Errorf("%s: configuration read %d times, want %d", name, got, tc.want)
		}
	}
}

func TestAFailedConfigCommandKeepsTheStrictCheck(t *testing.T) {
	d, _ := newDeployer(&fakeRunner{ps: []string{webUp + migrateDone}, failOn: "config"})
	err := d.Checker.Check(context.Background(), newStack(t, true), &fakeLog{})
	if err == nil || !strings.Contains(err.Error(), "exited with code 0") {
		t.Fatalf("err = %v", err)
	}
}

func TestADiagnosisLeavesOutFinishedContainers(t *testing.T) {
	web := `{"ID":"` + idWeb + `","Service":"web","State":"exited","ExitCode":1}`
	migrate := strings.Replace(migrateDone, `{`, `{"ID":"`+idDB+`",`, 1)
	d, _ := newDeployer(&fakeRunner{ps: []string{web + migrate}, outputs: map[string]string{"config": services(`"restart":"no"`)}})
	log := &fakeLog{}
	d.Exec.diagnose(context.Background(), newStack(t, false), log)
	if text := log.text(); !strings.Contains(text, "container web=exited") || strings.Contains(text, "container migrate") {
		t.Fatalf("log:\n%s", text)
	}
}

func TestARunningServiceThatRestartsOnFailureIsReady(t *testing.T) {
	d, clk := newDeployer(&fakeRunner{ps: []string{webUp}, outputs: map[string]string{"config": `{"services":{"web":{"restart":"on-failure"}}}`}})
	if err := d.Checker.Check(context.Background(), newStack(t, true), &fakeLog{}); err != nil || clk.sleeps != 0 {
		t.Fatalf("err = %v, sleeps = %d", err, clk.sleeps)
	}
}
