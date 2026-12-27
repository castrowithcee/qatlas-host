package toolrelease

import (
	"strings"
	"testing"
)

func TestTheAnswerOfAProcessOfTheUserIsNotTrusted(t *testing.T) {
	r := Request{Prefix: "/home/ada/.local", Entries: []string{"bin/demotool"}}
	good := strings.Repeat("ab", 32)
	for name, c := range map[string]struct {
		rep Report
		ok  bool
	}{
		"nothing there":   {Report{}, true},
		"there":           {Report{Files: map[string]string{"bin/demotool": good}, Version: "v1.0.0", Missing: []string{"/home/ada/.local/share"}}, true},
		"a link":          {Report{Files: map[string]string{"bin/demotool": ""}}, true},
		"another file":    {Report{Files: map[string]string{"bin/sudo": good}}, false},
		"no checksum":     {Report{Files: map[string]string{"bin/demotool": "x"}}, false},
		"another folder":  {Report{Missing: []string{"/etc"}}, false},
		"another version": {Report{Version: "v1.0.0\nand more"}, false},
	} {
		if _, err := r.checked(c.rep); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := oneLine("a\x1b[31m\n\tb" + strings.Repeat("c", 5000)); strings.ContainsAny(got, "\x1b\n\t") || len(got) > 600 {
		t.Errorf("%q", got)
	}
}
