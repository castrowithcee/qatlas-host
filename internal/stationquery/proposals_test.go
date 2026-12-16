package stationquery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

const testID = "h-0123456789abcdef"

var restart = control.StationProposeArgs{Action: "service.restart", Args: []string{"nginx.service"}, Reason: "new certificate"}

// proposalJSON is a proposal as a host answers it.
func proposalJSON(state, action, args string) string {
	return `{"id":"` + testID + `","state":"` + state + `","action":"` + action + `","args":` + args +
		`,"reason":"new certificate","submitted":"2026-01-01T10:00:00Z","expires":"2026-01-15T10:00:00Z"}`
}

func okAnswer(result string) string { return `{"v":1,"ok":true,"result":` + result + `}` + "\n" }

func refusal(code, message string) string {
	raw, _ := json.Marshal(control.Response{V: 1, Error: control.NewError(code, message)})
	return string(raw) + "\n"
}

// proposeFixture is a host of the role propose that answers every question with answer and accepts the keys accepted.
func proposeFixture(t *testing.T, answer []byte, accepted ...ssh.Signer) (*pairclienttest.Host, pairings.Pairing) {
	t.Helper()
	host := pairclienttest.Start(t, pairclienttest.Options{Role: control.StationRolePropose, Answer: func(string) []byte { return answer },
		Accepts: func(k ssh.PublicKey) bool {
			return slices.ContainsFunc(accepted, func(s ssh.Signer) bool { return string(s.PublicKey().Marshal()) == string(k.Marshal()) })
		}})
	return host, pairings.Pairing{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType, HostKeyFingerprint: host.Fingerprint,
		ID: "office", Role: control.StationRolePropose}
}

func newKeys(t *testing.T) pairings.Keys {
	t.Helper()
	current, _ := pairclienttest.NewKey(t)
	return pairings.Keys{Current: current}
}

// wantReason checks that err is a *ProposalError of reason and returns it.
func wantReason(t *testing.T, err error, reason Reason) *ProposalError {
	t.Helper()
	var e *ProposalError
	if !errors.As(err, &e) || e.Reason != reason {
		t.Fatalf("err = %#v, want %s", err, reason)
	}
	return e
}

// lines returns how many requests the host read.
func lines(h *pairclienttest.Host) int { return len(h.Lines) }

func TestProposeSendsTheProposalOnceAndReadsIt(t *testing.T) {
	keys := newKeys(t)
	host, p := proposeFixture(t, []byte(okAnswer(proposalJSON("open", "service.restart", `["nginx.service"]`))), keys.Current)
	got, err := Propose(context.Background(), p, keys, restart)
	if err != nil || got.ID != testID || got.State != control.ProposalOpen || got.Submitted.IsZero() || got.Expires.IsZero() || !got.Decided.IsZero() {
		t.Fatalf("propose = %+v, %v", got, err)
	}
	if line := <-host.Lines; line != `{"v":1,"question":"station.propose","args":{"action":"service.restart","args":["nginx.service"],"reason":"new certificate"}}` || lines(host) != 0 {
		t.Fatalf("sent %q and %d more", line, lines(host))
	}
}

func TestWithdrawAndListAskTheirQuestions(t *testing.T) {
	keys := newKeys(t)
	host, p := proposeFixture(t, []byte(okAnswer(proposalJSON("withdrawn", "service.restart", `["nginx.service"]`))), keys.Current)
	if got, err := Withdraw(context.Background(), p, keys, testID); err != nil || got.State != control.ProposalWithdrawn {
		t.Fatalf("withdraw = %+v, %v", got, err)
	}
	if line := <-host.Lines; line != `{"v":1,"question":"station.withdraw","args":{"id":"`+testID+`"}}` {
		t.Fatalf("sent %q", line)
	}
	host, p = proposeFixture(t, []byte(okAnswer(`{"proposals":[`+proposalJSON("open", "packages.upgrade", `[]`)+`],"more":true}`)), keys.Current)
	if got, err := Proposals(context.Background(), p, keys); err != nil || len(got.Proposals) != 1 || !got.More || got.Proposals[0].Action != "packages.upgrade" {
		t.Fatalf("list = %+v, %v", got, err)
	}
	if line := <-host.Lines; line != `{"v":1,"question":"station.proposals"}` {
		t.Fatalf("sent %q", line)
	}
}

func TestNothingIsSentToAHostThatIsNotReachedOrNotThePairedOne(t *testing.T) {
	keys := newKeys(t)
	host, p := proposeFixture(t, []byte("unused\n"), keys.Current)
	other := p
	other.HostKeyFingerprint = "SHA256:other"
	_, err := Propose(context.Background(), other, keys, restart)
	wantReason(t, err, ReasonHostKey)
	closed := p
	closed.Port = 1 // nothing listens on the port 1 of the loopback address
	_, err = Propose(context.Background(), closed, keys, restart)
	wantReason(t, err, ReasonNoConnection)
	_, err = Propose(context.Background(), p, newKeys(t), restart)
	wantReason(t, err, ReasonRejected)
	if lines(host) != 0 {
		t.Fatal("a proposal was sent")
	}
}

func TestAnOlderHostDoesNotSupportTheQuestions(t *testing.T) {
	for _, code := range []string{control.CodeNotAllowed, control.CodeBadRequest, control.CodeVersion} {
		keys := newKeys(t)
		_, p := proposeFixture(t, []byte(refusal(code, "x")), keys.Current)
		_, err := Propose(context.Background(), p, keys, restart)
		wantReason(t, err, ReasonUnsupported)
		_, err = Proposals(context.Background(), p, keys)
		wantReason(t, err, ReasonUnsupported)
	}
}

func TestARefusalCarriesTheCleanedTextOfTheHost(t *testing.T) {
	keys := newKeys(t)
	_, p := proposeFixture(t, []byte(refusal("invalid-argument\x1b[2J", "no such \x1b[31mservice"+strings.Repeat("x", 2000))), keys.Current)
	_, err := Propose(context.Background(), p, keys, restart)
	e := wantReason(t, err, ReasonRefused)
	if e.Code != "invalid-argument[2J" || !strings.HasPrefix(e.Message, "no such [31mservicexxx") || len(e.Message) > control.ProposalMaxReasonChars+3 {
		t.Fatalf("refusal = %+v", e)
	}
}

func TestAChangeWithoutAValidAnswerIsUnclearAndNeverSentAgain(t *testing.T) {
	ok := proposalJSON("open", "service.restart", `["nginx.service"]`)
	for name, answer := range map[string]string{
		"nonsense":          "hello\n",
		"half a line":       `{"v":1,"ok":`,
		"two answers":       okAnswer(ok) + okAnswer(ok),
		"oversized":         okAnswer(`{"id":"` + strings.Repeat("a", maxAnswer) + `"}`),
		"another version":   strings.Replace(okAnswer(ok), `"v":1`, `"v":2`, 1),
		"no result":         `{"v":1,"ok":true}` + "\n",
		"no id":             okAnswer(`{"state":"open","action":"service.restart","args":["nginx.service"]}`),
		"an id of controls": okAnswer(strings.Replace(ok, testID, `h-\u001b[2J`, 1)),
		"another change":    okAnswer(proposalJSON("open", "service.restart", `["ssh.service"]`)),
		"a state":           okAnswer(proposalJSON("applied", "service.restart", `["nginx.service"]`)),
		"a lost answer":     refusal("unavailable", "the host service is not available"),
		"an internal error": refusal("internal", "x"),
	} {
		t.Run(name, func(t *testing.T) {
			keys := newKeys(t)
			host, p := proposeFixture(t, []byte(answer), keys.Current)
			_, err := Propose(context.Background(), p, keys, restart)
			wantReason(t, err, ReasonUnclear)
			if lines(host) != 1 {
				t.Fatalf("sent %d times", lines(host))
			}
			_, err = Withdraw(context.Background(), p, keys, testID)
			wantReason(t, err, ReasonUnclear)
		})
	}
}

func TestASilentHostIsUnclearForAChangeAndATimeoutForTheList(t *testing.T) {
	silent := func(reason Reason, ask func(context.Context, pairings.Pairing, pairings.Keys) error) {
		t.Helper()
		keys := newKeys(t)
		ctx, end := context.WithCancel(context.Background())
		defer end()
		// The time of the question ends once the host read it.
		host := pairclienttest.Start(t, pairclienttest.Options{Role: control.StationRolePropose, Invite: keys.Current.PublicKey(),
			Answer: func(string) []byte { end(); return nil }})
		wantReason(t, ask(ctx, pairings.Pairing{Address: host.Address, Port: host.Port, HostKeyType: host.KeyType,
			HostKeyFingerprint: host.Fingerprint, Role: control.StationRolePropose}, keys), reason)
		if lines(host) != 1 {
			t.Fatalf("sent %d times", lines(host))
		}
	}
	silent(ReasonUnclear, func(ctx context.Context, p pairings.Pairing, keys pairings.Keys) error {
		_, err := Propose(ctx, p, keys, restart)
		return err
	})
	silent(ReasonTimeout, func(ctx context.Context, p pairings.Pairing, keys pairings.Keys) error {
		_, err := Proposals(ctx, p, keys)
		return err
	})
}

func TestTheListIsCleanedAndBounded(t *testing.T) {
	keys := newKeys(t)
	var many []string
	for i := range maxProposals + 5 {
		many = append(many, fmt.Sprintf(`{"id":"h-%d","state":"odd\u001b","action":"a\u0007b","args":["x\u001b[31m"],"message":"no\u0000t","submitted":"9999-01-01T00:00:00Z"}`, i))
	}
	_, p := proposeFixture(t, []byte(okAnswer(`{"proposals":[`+strings.Join(many, ",")+`]}`)), keys.Current)
	got, err := Proposals(context.Background(), p, keys)
	if err != nil || len(got.Proposals) != maxProposals || !got.More {
		t.Fatalf("%d proposals, more %v, %v", len(got.Proposals), got.More, err)
	}
	if one := got.Proposals[0]; one.State != control.ProposalUnknown || one.Action != "ab" || one.Args[0] != "x[31m" || one.Message != "not" || !one.Submitted.IsZero() {
		t.Fatalf("proposal = %+v", one)
	}
	for _, answer := range []string{`"text"`, `{"proposals":[{"id":"../x"}]}`, `{"proposals":[3]}`} {
		_, p := proposeFixture(t, []byte(okAnswer(answer)), keys.Current)
		_, err := Proposals(context.Background(), p, keys)
		wantReason(t, err, ReasonInvalidAnswer)
	}
}

// While a swap of the key is open, the host may hold the key of the pairing, the one that was tried or the current one.
func TestAnOpenKeySwapUsesTheKeyTheHostHolds(t *testing.T) {
	keys := newKeys(t)
	older, _ := pairclienttest.NewKey(t)
	tried, _ := pairclienttest.NewKey(t)
	keys.Older = []ssh.Signer{older, tried}
	for name, holds := range map[string]ssh.Signer{"older": older, "tried": tried, "current": keys.Current} {
		_, p := proposeFixture(t, []byte(okAnswer(`{"proposals":[]}`)), holds)
		p.KeyFingerprint, p.TryingKeyFingerprint = pairings.Fingerprint(older), pairings.Fingerprint(tried)
		if got, err := Proposals(context.Background(), p, keys); err != nil || got.Proposals == nil {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
