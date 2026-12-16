package pairclient

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const (
	keptAnswer     = `{"v":1,"ok":true,"result":{"id":"office","escrow":true}}` + "\n"
	badRequestLine = `{"v":1,"error":{"code":"bad-request","message":"the request is not a valid pairing"}}` + "\n"
)

// olderHost refuses the field an earlier release does not know, as its strict decoding does.
func olderHost(answer string) func(string) []byte {
	return func(line string) []byte {
		if strings.Contains(line, `"escrow"`) {
			return []byte(badRequestLine)
		}
		return []byte(answer)
	}
}

func TestRedeemSendsTheRecipientAndReturnsWhetherTheHostTookIt(t *testing.T) {
	for answer, want := range map[string]bool{keptAnswer: true, okAnswer: false} {
		f := newFixture(t, answers(answer))
		f.recipient = "age1example"
		res, err := f.redeem(5 * time.Second)
		if err != nil || res != (Result{ID: "office", KeepsBackupKeys: want}) {
			t.Fatalf("redeem = %+v, %v", res, err)
		}
		if line := <-f.host.Lines; !strings.Contains(line, `,"escrow":"age1example"}`) || len(f.host.Lines) != 0 {
			t.Fatalf("line = %q, %d more", line, len(f.host.Lines))
		}
	}
}

func TestAnOlderHostIsAskedOnceMoreWithoutTheRecipient(t *testing.T) {
	f := newFixture(t, olderHost(okAnswer))
	f.recipient = "age1example"
	res, err := f.redeem(5 * time.Second)
	if err != nil || res != (Result{ID: "office"}) {
		t.Fatalf("redeem = %+v, %v", res, err)
	}
	if first, second := <-f.host.Lines, <-f.host.Lines; !strings.Contains(first, "escrow") || strings.Contains(second, "escrow") || len(f.host.Lines) != 0 {
		t.Fatalf("lines %q, %q, %d more", first, second, len(f.host.Lines))
	}

	f = newFixture(t, answers(badRequestLine))
	f.recipient = "age1example"
	_, err = f.redeem(5 * time.Second)
	wantCode(t, err, control.CodePairRefused)
	if n := len(f.host.Lines); n != 2 {
		t.Fatalf("the host was asked %d times", n)
	}
}

func TestOnlyTheRefusalOfTheFieldBringsASecondAttempt(t *testing.T) {
	for answer, code := range map[string]string{
		`{"v":1,"error":{"code":"no-invitation","message":"x"}}` + "\n": control.CodeNoInvitation,
		`{"v":1,"error":{"code":"bad-key","message":"x"}}` + "\n":       control.CodePairRefused,
		"garbage\n": control.CodePairUnclear,
	} {
		f := newFixture(t, answers(answer))
		f.recipient = "age1example"
		_, err := f.redeem(5 * time.Second)
		wantCode(t, err, code)
		if n := len(f.host.Lines); n != 1 {
			t.Errorf("%s: the host was asked %d times", code, n)
		}
	}
}

func TestTheSecondAttemptStaysWithinTheLimit(t *testing.T) {
	f := newFixture(t, func(line string) []byte {
		if strings.Contains(line, `"escrow"`) {
			return []byte(badRequestLine)
		}
		return nil
	})
	f.recipient = "age1example"
	start := time.Now()
	_, err := f.redeem(500 * time.Millisecond)
	wantCode(t, err, control.CodePairUnclear)
	if time.Since(start) > testwait.Scale(10*time.Second) {
		t.Fatalf("after %s", time.Since(start))
	}
}
