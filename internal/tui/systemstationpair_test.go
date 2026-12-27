package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"

	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
)

// demoPairToken is a token of invented values; the key is no real one. expires is the end of the token.
func demoPairToken(t *testing.T, expires time.Time) string {
	t.Helper()
	tok, err := pairtoken.Encode(pairtoken.Token{Address: "203.0.113.7", Port: 22, HostKeyType: "ssh-ed25519",
		HostKeyFingerprint: "SHA256:demoDemoDemo", ID: "office", Role: pairtoken.RoleRead, Expires: expires, Key: "demo-single-use-key"})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func inviteReport(token string) string {
	return `{"journal_id":"20261102T090000-0001","action":"control.invite","sentence":"x","commands":[],"result":"applied",` +
		`"check":"passed","reversible":true,"token":"` + token + `"}`
}

const pairedReport = `{"address":"203.0.113.7","port":22,"id":"office","role":"read","host_key_type":"ssh-ed25519","host_key_fingerprint":"SHA256:demoDemoDemo"}`

func TestStationInviteAsksThenShowsTheTokenOnceAndKeepsItNowhere(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	token := demoPairToken(t, testNow.Add(time.Hour))
	f.report = inviteReport(token)
	toStationsPage(t, m, demoStations())
	send(m, seq(keys("n"), typed("camp"), keys("ctrl+s"))...)
	screen := flat(m.render())
	for _, want := range []string{"Invite a control station (id: camp, role: read, valid for 1h)?", "$ sudo qhost control invite --confirm --output json --expires=1h --id=camp"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	send(m, "n")
	if len(f.reqs) != 0 {
		t.Fatal("a cancelled invitation asked for a command")
	}
	send(m, seq(keys("n"), typed("camp"), keys("ctrl+s", "y"))...)
	screen = flat(m.render())
	if !strings.Contains(strings.ReplaceAll(screen, " ", ""), token) {
		t.Fatalf("the token is not whole on the screen:\n%s", screen)
	}
	for _, want := range []string{"does not appear again", "203.0.113.7 port 22", "Token for the control station office"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the token screen lacks %q:\n%s", want, screen)
		}
	}
	send(m, "esc")
	if m.modal != nil || strings.Contains(m.render(), token[:24]) {
		t.Fatalf("the token stays after the dialog closed:\n%s", m.render())
	}
}

func TestStationInviteOfTheRoleProposeSaysSoAndNamesItsKeyFile(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = inviteReport(demoPairToken(t, testNow.Add(time.Hour)))
	toStationsPage(t, m, demoStations())
	send(m, seq(keys("n"), typed("camp"), keys("down", "pick:next", "ctrl+s"))...)
	screen := flat(m.render())
	for _, want := range []string{"role: propose", "--id=camp --role=propose", stationKeysFile(control.StationRolePropose)} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
}

func TestStationInviteChecksTheEntriesInTheForm(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toStationsPage(t, m, demoStations())
	for _, tt := range []struct{ id, want string }{{"Camp", "The id has 1 to 32"}, {"office", "exists already"}} {
		send(m, seq(keys("n"), typed(tt.id), keys("ctrl+s"))...)
		if m.modal != nil || !strings.Contains(m.render(), tt.want) {
			t.Fatalf("%q was not refused:\n%s", tt.id, m.render())
		}
		send(m, "esc", "y")
	}
	send(m, seq(keys("n", "down", "down", "down"), typed("5"), keys("ctrl+s"))...) // 1h5 is no duration
	if m.modal != nil || !strings.Contains(m.render(), "Enter a duration") {
		t.Fatalf("a bad duration was not refused:\n%s", m.render())
	}
	if len(f.reqs) != 0 {
		t.Fatal("a refused form asked for a command")
	}
}

func TestStationPairHidesTheTokenAndHandsItToSudoOnStandardInput(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.report = pairedReport
	token := demoPairToken(t, testNow.Add(time.Hour))
	toStationsPage(t, m, demoStations())
	send(m, "p")
	paste(m, token)
	if strings.Contains(m.render(), token[:24]) {
		t.Fatalf("the token shows in the field:\n%s", m.render())
	}
	send(m, "ctrl+s")
	screen := flat(m.render())
	for _, want := range []string{"Pair with the host at 203.0.113.7, port 22, as its control station office?", "SHA256:demoDemoDemo", "$ sudo qhost control redeem --stdin --output json"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the question lacks %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, token[:24]) {
		t.Fatalf("the token shows in the question:\n%s", screen)
	}
	send(m, "y")
	if got := f.lastArgs(t); strings.Join(got, " ") != "redeem --stdin --output json" && strings.Join(got, " ") != "control redeem --stdin --output json" {
		t.Fatalf("arguments %q", got)
	}
	screen = flat(m.render())
	if !strings.Contains(screen, "Paired with 203.0.113.7, port 22") || !strings.Contains(screen, "does not work any more") || strings.Contains(screen, token[:24]) {
		t.Fatalf("the result:\n%s", screen)
	}
}

func TestStationPairRefusesWhatIsNoTokenOrHasEnded(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	toStationsPage(t, m, demoStations())
	send(m, "p")
	paste(m, "not a token")
	send(m, "ctrl+s")
	if m.modal != nil || !strings.Contains(m.render(), "no pairing token") {
		t.Fatalf("no refusal:\n%s", m.render())
	}
	send(m, "esc", "y", "p")
	paste(m, demoPairToken(t, testNow.Add(-time.Minute)))
	send(m, "ctrl+s")
	if m.modal != nil || !strings.Contains(m.render(), "has ended") || len(f.reqs) != 0 {
		t.Fatalf("an ended token was accepted:\n%s", m.render())
	}
}

func TestStationPairShowsTheReasonAndNextStepOfAFailure(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.runErr = exitCode(t, "1")
	f.stderr = "qhost: runtime: the token was used already\nMake a new token on the other host and redeem it within its time.\n"
	toStationsPage(t, m, demoStations())
	send(m, "p")
	paste(m, demoPairToken(t, testNow.Add(time.Hour)))
	send(m, "ctrl+s", "y")
	screen := flat(m.render())
	for _, want := range []string{"Pairing did not work", "the token was used already", "Make a new token on the other host"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the failure lacks %q:\n%s", want, screen)
		}
	}
}

func TestGoldenSystemStationInvite(t *testing.T) {
	goldenSystem(t, "system.stations.invite", func(t *testing.T, m *Model) {
		toStationsPage(t, m, demoStations())
		send(m, "n")
	})
}

func TestGoldenSystemStationInviteAsk(t *testing.T) {
	goldenSystem(t, "system.stations.inviteask", func(t *testing.T, m *Model) {
		toStationsPage(t, m, demoStations())
		send(m, seq(keys("n"), typed("camp"), keys("ctrl+s"))...)
	})
}

func TestGoldenSystemStationToken(t *testing.T) {
	goldenSystem(t, "system.stations.token", func(t *testing.T, m *Model) {
		m.root = (&fakeRoot{report: inviteReport(demoPairToken(t, testNow.Add(time.Hour)))}).hook()
		toStationsPage(t, m, demoStations())
		send(m, seq(keys("n"), typed("camp"), keys("ctrl+s", "y"))...)
	})
}

func TestGoldenSystemStationPair(t *testing.T) {
	goldenSystem(t, "system.stations.pair", func(t *testing.T, m *Model) {
		toStationsPage(t, m, demoStations())
		send(m, "p")
	})
}

func TestGoldenSystemStationPairAsk(t *testing.T) {
	goldenSystem(t, "system.stations.pairask", func(t *testing.T, m *Model) {
		toStationsPage(t, m, demoStations())
		send(m, "p")
		paste(m, demoPairToken(t, testNow.Add(time.Hour)))
		send(m, "ctrl+s")
	})
}

func TestGoldenSystemStationPaired(t *testing.T) {
	goldenSystem(t, "system.stations.paired", func(t *testing.T, m *Model) {
		m.root = (&fakeRoot{report: pairedReport}).hook()
		toStationsPage(t, m, demoStations())
		send(m, "p")
		paste(m, demoPairToken(t, testNow.Add(time.Hour)))
		send(m, "ctrl+s", "y")
	})
}
