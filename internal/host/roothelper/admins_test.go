package roothelper

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

func TestAdminsNamesWhoCanStillLogIn(t *testing.T) {
	f := newFixture(t)
	for path, data := range map[string]string{
		// demo-toor is in the administrator group only, demo-link has ended.
		f.helper.Host.GroupPath:  hostadmin.GroupAdmin + ":x:27:demo-admin,demo-link,demo-toor\n" + hostadmin.GroupQhost + ":x:990:demo-admin,demo-link\n",
		f.helper.Host.ShadowPath: "root:!:1::::::\ndemo-toor:$6$x:1::::::\ndemo-admin:$6$x:1::::::\ndemo-link:$6$x:1:::::1:\n",
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	resp, raw := f.serve(t, `{"task":"admins"}`)
	var got Admins
	if err := json.Unmarshal(resp.Result, &got); err != nil || !reflect.DeepEqual(got.Admins, []Admin{{Name: "demo-admin", Password: true, Keys: []string{f.keyFP}}}) {
		t.Fatalf("answer %s: %v", raw, err)
	}
	if strings.Contains(raw, "$6$") || strings.Contains(raw, f.keyBlob) {
		t.Fatalf("the answer holds a password or a key: %s", raw)
	}
	if !reflect.DeepEqual(f.kept, [][]int{{unix.CAP_DAC_READ_SEARCH}}) {
		t.Errorf("restricted to %v", f.kept)
	}
	if resp, _ := f.serve(t, `{"task":"admins","args":{"path":"/etc/shadow"}}`); resp.Error != CodeInvalidRequest {
		t.Errorf("a path in the request: %+v", resp)
	}
}
