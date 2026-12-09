package notifier_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func hostChannel(c notifier.Channel, report string) notifier.Channel {
	c.Events, c.Report = notifier.HostEvents, report
	return c
}

func TestReportGoesAtOnceToTheChannelsWhoseSettingMatchesAndToNoOtherChannel(t *testing.T) {
	mail := smtpChannel("mail")
	for _, tc := range []struct {
		period string
		want   []string
	}{
		{notifier.ReportWeekly, []string{"weekly", "mail"}},
		{notifier.ReportDaily, []string{"daily"}},
	} {
		r := newCollectRig(t, &chatSender{},
			hostChannel(slack("weekly"), notifier.ReportWeekly), hostChannel(slack("daily"), notifier.ReportDaily),
			hostChannel(slack("off"), notifier.ReportOff), hostChannel(mail, notifier.ReportWeekly),
			slack("instance"))
		rep := &notifier.SecurityReport{Period: tc.period, From: digestStart, To: digestStart.Add(time.Hour), Score: 90}
		if !r.d.Submit(notifier.Event{Type: notifier.EventSecurityReport, Report: rep}) {
			t.Fatalf("%s: report not taken", tc.period)
		}
		for _, name := range []string{"weekly", "daily"} {
			if slices.Contains(tc.want, name) {
				if got := r.awaitMessages(name, 1); got[0].Event != notifier.EventSecurityReport || got[0].HTML != "" {
					t.Fatalf("%s %s: %+v", tc.period, name, got)
				}
			}
		}
		if slices.Contains(tc.want, "mail") {
			if m := mailMessages(r, 1)[0]; !strings.Contains(m.HTML, "<h2") {
				t.Fatalf("mail has no HTML report: %q", m.HTML)
			}
		}
		// Sent at once, not collected: nothing moved the clock.
		r.d.Close()
		for _, name := range []string{"weekly", "daily", "off", "instance"} {
			if n := len(r.send.messages(name)); n != btoi(slices.Contains(tc.want, name)) {
				t.Errorf("%s %s: %d messages", tc.period, name, n)
			}
		}
	}
}

func TestReportWithoutDataGoesToNoChannel(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, hostChannel(slack("weekly"), notifier.ReportWeekly))
	if r.d.Submit(notifier.Event{Type: notifier.EventSecurityReport}) {
		t.Fatal("a report without data was taken")
	}
}

func TestSecurityAlertGoesAtOnceAndTheFindingIsCollected(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, hostChannel(slack("chat"), notifier.ReportOff))
	issue := &notifier.SecurityFinding{ID: "a", Subject: "SSH allows root login", Urgency: "critical"}
	r.collect(notifier.Event{Type: notifier.EventSecurityFinding, Issue: &notifier.SecurityFinding{ID: "b", Subject: "Old kernel", Urgency: "important"}})
	if !r.d.Submit(notifier.Event{Type: notifier.EventSecurityAlert, Issue: issue}) {
		t.Fatal("alert not taken")
	}
	if got := r.awaitMessages("chat", 1); got[0].Event != notifier.EventSecurityAlert {
		t.Fatalf("first message = %+v", got)
	}
	r.clock.Advance(notifier.CollectWindow - time.Second)
	if got := r.send.messages("chat"); len(got) != 1 {
		t.Fatalf("the finding was sent before the window ended: %+v", got)
	}
	r.clock.Advance(time.Second)
	got := r.awaitMessages("chat", 2)
	if !strings.Contains(got[1].Text, "Old kernel") {
		t.Fatalf("collected message = %q", got[1].Text)
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
