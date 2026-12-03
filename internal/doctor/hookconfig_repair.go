package doctor

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// hookConfigSetup writes the missing file with the steps of 'hook-service setup'.
func (e Env) hookConfigSetup() *kit.Repair {
	return &kit.Repair{
		Summary:   "Write the configuration file of the webhook receiver with the steps of 'qhost hook-service setup'",
		Display:   []string{"qhost hook-service setup"},
		NeedsRoot: true,
		Run:       e.runHookSetup,
	}
}

// runHookSetup plans the setup for the host as it is when the repair runs, so it sees a file set aside before.
func (e Env) runHookSetup(ctx context.Context) error {
	plan, err := e.deployHost().PlanHook(ctx, "")
	if err != nil {
		return err
	}
	return plan.Apply(ctx)
}

// hookConfigAside sets the file aside, keeps it for 'host undo' and sets the receiver up afresh. data is what was
// read of the file: when it parses, the plan names the hooks the receiver then lacks, else all of them.
func (e Env) hookConfigAside(data []byte) *kit.Repair {
	if e.SetAside == nil {
		return nil
	}
	file := hookservice.DefaultConfigPath
	name := e.asideName(file)
	lost := "the hooks in it cannot be read, so every webhook has to be issued again"
	if cfg, err := hookservice.ParseConfigShared(file, data); err == nil {
		lost = "the receiver then lacks the hooks " + hookList(cfg.Hooks) + ", which have to be issued again"
	}
	return &kit.Repair{
		Summary: "Move the file " + file + " aside to " + name + " and set the webhook receiver up afresh; the file is kept and " +
			"'qhost host undo' moves it back; " + lost,
		Display:   []string{"qhost host apply " + hostchange.ActionStateAside + " " + file + " " + name, "qhost hook-service setup"},
		NeedsRoot: true,
		Run: func(ctx context.Context) error {
			if err := e.SetAside(ctx, file, name); err != nil {
				return err
			}
			return e.runHookSetup(ctx)
		},
	}
}

// hookList names hooks by id, stack and instance, never by hash.
func hookList(hooks []hookservice.Hook) string {
	if len(hooks) == 0 {
		return "(none)"
	}
	var parts []string
	for _, h := range hooks {
		parts = append(parts, h.ID+" ("+h.Stack+", "+h.Instance+")")
	}
	return strings.Join(parts, ", ")
}

// hookConfigDropShared removes every hook of the ids, which share a hash, and keeps the rest of the file.
func (e Env) hookConfigDropShared(ids []string) *kit.Repair {
	return &kit.Repair{
		Summary: "Remove the hooks " + strings.Join(ids, ", ") + " from " + hookservice.DefaultConfigPath +
			", since they share a hash and the secret of each is unknown; issue them again with 'qhost hook add'",
		Display:   []string{"remove the hooks " + strings.Join(ids, ", ") + " from " + hookservice.DefaultConfigPath},
		NeedsRoot: true,
		Run: func(context.Context) error {
			uid, gid, err := e.hookConfigOwner()
			if err != nil {
				return err
			}
			_, err = hookservice.DropSharedHashes(filepath.Join(e.Root, hookservice.DefaultConfigPath),
				func(tmp string) error { return os.Lchown(tmp, int(uid), int(gid)) })
			return err
		},
	}
}

// hookConfigOwner resolves root and the group of the receiver, as the check of the owner does.
func (e Env) hookConfigOwner() (uid, gid uint32, err error) {
	uid, err = lookupID("root", e.LookupUser, func(n string) (string, error) { u, err := user.Lookup(n); return idString(u, err) })
	if err != nil {
		return 0, 0, err
	}
	gid, err = lookupID(deploysetup.HookService, e.LookupGroup, func(n string) (string, error) { g, err := user.LookupGroup(n); return gidString(g, err) })
	return uid, gid, err
}

func lookupID(name string, inject func(string) (uint32, error), system func(string) (string, error)) (uint32, error) {
	if inject != nil {
		return inject(name)
	}
	s, err := system(name)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s has no numeric id", name)
	}
	return uint32(id), nil
}

func idString(u *user.User, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return u.Uid, nil
}

func gidString(g *user.Group, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return g.Gid, nil
}
