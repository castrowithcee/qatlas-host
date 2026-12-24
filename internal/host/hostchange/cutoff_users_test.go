package hostchange

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// userCut builds a host on which the action for users or groups runs; set prepares it.
func userCut(action, secret string, set func(t *testing.T, f *userFixture), args ...string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		f := newUserFixture(t, 0)
		if set != nil {
			set(t, f)
			f.flush()
		}
		f.runner.OrderRevert = func(context.Context, string, time.Time, bool) error { return nil }
		h := cutHost{r: f.runner, root: f.dir, action: action, args: args, noDefault: true, state: f.state}
		if secret != "" {
			h.secret = []byte(secret)
		}
		return h
	}
}

// state is every account, group, home and file of the host.
func (w *userWorld) state(t *testing.T) string {
	t.Helper()
	lines := strings.Split(files(t, w.dir), "\n")
	for i, l := range lines { // the tools add at the end
		at := strings.LastIndex(l, ":") + 1
		members := strings.Split(l[at:], ",")
		slices.Sort(members)
		lines[i] = l[:at] + strings.Join(members, ",")
	}
	out := sortedLines(strings.Join(lines, "\n")) + "\n"
	homes, err := os.ReadDir(w.host.HomeBase)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range homes {
		out += "home " + e.Name() + "\n"
	}
	return out
}

// newKeyCut is userCut for an action that takes a new SSH key, which secret puts into its input.
func newKeyCut(action string, secret func(key string) string, args ...string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		return userCut(action, secret(newDemoKey(t, "demo").line), func(t *testing.T, f *userFixture) { giveKey(t, f, "demo-user") }, args...)(t)
	}
}

func userCutHosts() map[string]func(t *testing.T) cutHost {
	giveOne := func(t *testing.T, f *userFixture) { giveKey(t, f, "demo-user") }
	return map[string]func(t *testing.T) cutHost{
		"user.create":                   newKeyCut(ActionUserCreate, func(key string) string { return `{"password":"demo pass","keys":["` + key + `"]}` }, "demo-new", "docker", "group=projects"),
		"user.create-service":           userCut(ActionUserCreateService, "", nil, "demo-svc", "home", "docker"),
		"user.create-service, homeless": userCut(ActionUserCreateService, "", nil, "demo-svc"),
		"user.set-password":             userCut(ActionUserSetPassword, "another pass", nil, "demo-user", "must-change"),
		"user.set-admin, on":            userCut(ActionUserSetAdmin, "", nil, "demo-user", "on"),
		"user.set-admin, off":           userCut(ActionUserSetAdmin, "", nil, "demo-other", "off"),
		"user.set-docker, on":           userCut(ActionUserSetDocker, "", nil, "demo-other", "on"),
		"user.set-docker, off":          userCut(ActionUserSetDocker, "", nil, "demo-user", "off"),
		"user.enable":                   userCut(ActionUserEnable, "", nil, "demo-boss"),
		"user.lock":                     userCut(ActionUserLock, "", nil, "demo-user"),
		"user.unlock": userCut(ActionUserUnlock, "", func(_ *testing.T, f *userFixture) {
			f.user("demo-user").hash, f.expires["demo-user"] = "!$6$demo-u", "1"
		}, "demo-user"),
		"user.delete":                       userCut(ActionUserDelete, "", nil, "demo-user"),
		"user.delete, own group stays":      userCut(ActionUserDelete, "", func(_ *testing.T, f *userFixture) { f.keepGroups = true }, "demo-user"),
		"user.add-groups":                   userCut(ActionUserAddGroups, "", nil, "demo-user", "projects", "media"),
		"user.remove-groups":                userCut(ActionUserRemoveGroups, "", nil, "demo-user", "adm", "media"),
		"user.add-key":                      newKeyCut(ActionUserAddKey, func(key string) string { return key }, "demo-user"),
		"group.create":                      userCut(ActionGroupCreate, "", nil, "demo-group"),
		"group.delete":                      userCut(ActionGroupDelete, "", nil, "media"),
		"group.delete, no members":          userCut(ActionGroupDelete, "", nil, "projects"),
		"group.rename":                      userCut(ActionGroupRename, "", nil, "media", "films"),
		"group.set-members":                 userCut(ActionGroupSetMembers, "", nil, "media", "+demo-other", "-demo-user", "+demo-boss"),
		"group.set-members, administrators": userCut(ActionGroupSetMembers, "", nil, "sudo", "+demo-user", "-demo-other", "-demo-boss:without-qhost"),
		"user.remove-key": func(t *testing.T) cutHost {
			h := userCut(ActionUserRemoveKey, "", giveOne, "demo-user", "")(t)
			acc, err := h.r.Exec.(*userWorld).lookup("demo-user")
			if err != nil {
				t.Fatal(err)
			}
			lines, err := readKeyLines(acc)
			if err != nil || len(lines) != 1 {
				t.Fatalf("%v %v", lines, err)
			}
			h.args[1] = lines[0].fingerprint
			return h
		},
	}
}
