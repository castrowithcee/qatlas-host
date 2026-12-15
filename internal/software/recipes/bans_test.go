package recipes

import (
	"strings"
	"testing"
)

func TestBanToolsRefuseBanTimesThatDoNotGoTogether(t *testing.T) {
	for _, name := range []string{Fail2banRecipeName, CrowdSecRecipeName} {
		rec, _ := Default().Get(name)
		for _, tc := range []struct {
			values map[string]string
			want   string
		}{
			{map[string]string{"bantime": "2w"}, "maxtime is shorter than bantime"},
			{map[string]string{"maxtime": "3w"}, "memory is shorter than maxtime"},
			{map[string]string{"increment": "off", "bantime": "3w"}, "memory is shorter than bantime"},
			{map[string]string{"bantime": "5w", "maxtime": "90d", "memory": "90d"}, ""},
			{map[string]string{"increment": "off", "bantime": "2w"}, ""},
			{nil, ""},
		} {
			_, err := rec.Check(tc.values)
			if (err == nil) != (tc.want == "") || (err != nil && !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("%s %v: %v, want %q", name, tc.values, err, tc.want)
			}
		}
	}
}

func crowdsecFile(t *testing.T, path string, values map[string]string) string {
	t.Helper()
	rec, _ := Default().Get(CrowdSecRecipeName)
	checked, err := rec.Check(values)
	if err != nil {
		t.Fatal(err)
	}
	checked["host.distro"], checked["host.codename"] = "debian", "bookworm"
	files, err := rec.Files("apt", checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Path == path {
			return string(f.Content)
		}
	}
	t.Fatalf("%s is not written", path)
	return ""
}

func TestCrowdSecBlocksLongerEachTimeUpToTheLongest(t *testing.T) {
	const count = "GetDecisionsCount(Alert.GetValue())"
	for _, tc := range []struct {
		values map[string]string
		want   string
	}{
		{nil, `['14400s', '28800s', '57600s', '115200s', '230400s', '460800s', '604800s'][` + count + ` < 6 ? ` + count + ` : 6]`},
		{map[string]string{"bantime": "10m", "factor": "3", "maxtime": "2h"}, `['600s', '3600s', '7200s'][` + count + ` < 2 ? ` + count + ` : 2]`},
		{map[string]string{"bantime": "1h", "factor": "10", "maxtime": "2h"}, `['3600s', '7200s'][` + count + ` < 1 ? ` + count + ` : 1]`},
		{map[string]string{"increment": "off"}, ""},
		{map[string]string{"bantime": "1w"}, ""},
	} {
		got := crowdsecFile(t, CrowdSecProfilesPath, tc.values)
		if has := strings.Contains(got, "\nduration_expr: \""+tc.want+"\"\n"); has != (tc.want != "") || (tc.want == "" && strings.Contains(got, "duration_expr")) {
			t.Errorf("%v: %s", tc.values, got)
		}
	}
	if got := crowdsecFile(t, CrowdSecProfilesPath, map[string]string{"bantime": "1h"}); !strings.Contains(got, "\n   duration: 3600s\n") {
		t.Error(got)
	}
	if got := crowdsecFile(t, "/etc/crowdsec/config.yaml.local", nil); !strings.Contains(got, "\ndb_config:\n  flush:\n    max_age: 1209600s\n") {
		t.Error(got)
	}
}
