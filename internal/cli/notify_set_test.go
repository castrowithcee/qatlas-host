package cli

import (
	"net/http"
	"strings"
	"testing"
)

func TestNotifySetChangesSettingsWithoutAskingForSecrets(t *testing.T) {
	startService(t, allow)
	hook := newReceiver(t, http.StatusNoContent)
	if code, _, stderr := runWithStdin(t, hook.URL+"/chat-path\n", "notify", "add", "--engine", "system", "chat", "--type", "slack", "--events", "failed,rollback-failed"); code != 0 {
		t.Fatalf("add: code %d, stderr %q", code, stderr)
	}
	code, stdout, stderr := runWithStdin(t, "", "notify", "set", "--engine", "system", "chat", "--digest-wait", "0", "--events", "failed,succeeded")
	if code != 0 || !strings.Contains(stdout, "succeeded") {
		t.Fatalf("set: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	_, listed, _ := run(t, "notify", "list", "--engine", "system")
	if !strings.Contains(listed, "succeeded,failed") || strings.Contains(listed, "rollback-failed") {
		t.Fatalf("list = %q", listed)
	}
	// The stored secret still delivers.
	if code, out, errOut := run(t, "notify", "test", "--engine", "system", "chat"); code != 0 || !strings.Contains(out, "SENT") {
		t.Fatalf("test: code %d, stdout %q, stderr %q", code, out, errOut)
	}
	if path, _, _ := hook.last(); path != "/chat-path" {
		t.Fatalf("the receiver got %q", path)
	}
}

func TestNotifySetErrors(t *testing.T) {
	startService(t, allow)
	hook := newReceiver(t, http.StatusNoContent)
	if code, _, stderr := runWithStdin(t, hook.URL+"/a\n"+demoHookKey+"\n", "notify", "add", "--engine", "system", "one", "--type", "webhook"); code != 0 {
		t.Fatalf("add: code %d, stderr %q", code, stderr)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"not received":   {[]string{"notify", "set", "--engine", "system", "one", "--events", "failed", "--immediate-events", "succeeded"}, "receive"},
		"unknown":        {[]string{"notify", "set", "--engine", "system", "missing", "--immediate-events", "failed"}, "no such channel"},
		"nothing":        {[]string{"notify", "set", "--engine", "system", "one"}, "without a setting"},
		"no name":        {[]string{"notify", "set", "--engine", "system", "--immediate-events", "failed"}, "channel name"},
		"secret as flag": {[]string{"notify", "set", "--engine", "system", "one", "--secret", "x"}, "unknown flag"},
	} {
		code, _, stderr := run(t, c.args...)
		if code == 0 || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: code %d, stderr %q", name, code, stderr)
		}
	}
}
