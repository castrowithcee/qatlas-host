package service

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/grants"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// userDirectory is what the grant commands ask the user database. admins.Database is the real one; its answers
// are read from the files on every call.
type userDirectory interface {
	UID(name string) (uid uint32, ok bool, err error)
	Name(uid uint32) (name string, ok bool, err error)
	Admin(uid uint32) (bool, error)
}

// grantService serves the grant commands and decides, by cover, whether a grant lets a request run.
type grantService struct {
	store *grants.Store
	users userDirectory
	now   func() time.Time
	// stackKnown tells whether the instance deploys a stack of that name.
	stackKnown func(name string) bool
	// stackSetup tells whether the stack has settings at all, a backup and a health check.
	stackSetup func(ctx context.Context, name string) (settings, backup, check bool)
	// containerStack returns the stack of this instance a container belongs to; nil knows none.
	containerStack func(ctx context.Context, ref string) (string, bool)
	// station returns the fingerprint of the key the host holds of a control station of the role propose, empty for none, with
	// the mark of its coupling, and rootless tells that the instance is for a rootless engine.
	station  func(id string) (key, coupling string)
	rootless bool
	// mu keeps a grant from changing while an order of a control station is accepted.
	mu  sync.Mutex
	log *slog.Logger
}

// registerGrantCommands registers grant.add, grant.remove and grant.list. None of them is offered as a grant
// itself: add and remove need root, and the actions a grant can name do not include them.
func registerGrantCommands(r *control.Registry, g *grantService) error {
	// grant.remove takes the stack as an optional argument: the ID alone names the grant, and a request of
	// scope stack without a stack is one of scope deploy (see Command.AccessFor).
	commands := map[string]control.Command{
		control.GrantAddCommand:    inStack(changing(g.handleAdd), stackField),
		control.GrantRemoveCommand: inStack(changing(g.handleRemove), stackField),
		control.GrantListCommand:   reading(g.handleList),
	}
	for name, c := range commands {
		if err := r.Register(name, c); err != nil {
			return err
		}
	}
	return nil
}

func (g *grantService) time() time.Time { return g.now().UTC().Truncate(time.Second) }

// load reads the grants; a file that cannot be read is answered, never changed.
func (g *grantService) load() ([]control.Grant, error) {
	list, err := g.store.List()
	if err != nil {
		g.log.Warn("the grants file cannot be read; no grant counts", "error", printable(err.Error()))
		return nil, control.NewError(control.CodeGrantsUnreadable, wayGrantsFile)
	}
	return list, nil
}

func (g *grantService) handleAdd(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.GrantAddArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	now := g.time()
	want, err := g.wanted(a, now)
	if err != nil {
		return nil, err
	}
	if !a.AllStacks && !g.stackKnown(a.Stack) {
		return nil, control.NewError(control.CodeNoSuchStack, "this instance has no such stack")
	}
	list, err := g.load()
	if err != nil {
		return nil, err
	}
	res := control.GrantAddResult{Grant: want}
	if i := slices.IndexFunc(list, func(x control.Grant) bool { return grants.Same(x, want) }); i >= 0 {
		res.Replaced = true
		res.Grant = list[i]
		res.Grant.User, res.Grant.Key, res.Grant.Expires = want.User, want.Key, want.Expires
	} else if len(list) >= control.GrantMax {
		return nil, control.NewError(control.CodeGrantLimit, "the instance has the most grants it may have; remove one first")
	}
	if !a.AllStacks {
		res.Settings, res.Backup, res.Check = g.stackSetup(ctx, a.Stack)
	}
	if !a.Confirm {
		return res, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	stored, replaced, err := g.store.Upsert(want)
	switch {
	case errors.Is(err, grants.ErrFull):
		return nil, control.NewError(control.CodeGrantLimit, "the instance has the most grants it may have; remove one first")
	case err != nil:
		return nil, err
	}
	res.Grant, res.Replaced, res.Applied = stored, replaced, true
	g.log.Info("grant added", "id", stored.ID, "user", printable(holder(stored)), "action", stored.Action, "target", printable(stored.Stack),
		"all_stacks", stored.AllStacks, "expires", stored.Expires, "replaced", replaced, "by", a.SudoUID)
	return res, nil
}

// wanted returns the grant a asks for, of a user or of a control station.
func (g *grantService) wanted(a control.GrantAddArgs, now time.Time) (want control.Grant, err error) {
	if a.Station != "" || a.Key != "" || a.AllStacks {
		want, err = g.stationGrant(a, now)
	} else if ce := g.checkShape(a.Action, a.Stack, a.Expires, now); ce != nil {
		return want, ce
	} else {
		want = control.Grant{Action: a.Action, Stack: a.Stack}
		want.UID, want.User, err = g.grantee(a.User)
	}
	want.Expires, want.CreatedAt, want.CreatedBy = a.Expires, now, a.SudoUID
	return want, err
}

// checkShape checks what a grant names, before any state is read: the action, the form of the stack name and
// an expiry that is a date, not in the past.
func (g *grantService) checkShape(action, stack, expires string, now time.Time) *control.Error {
	if !slices.Contains(control.GrantActions, action) {
		return control.NewError(control.CodeGrantAction,
			"the action cannot be granted; grantable are "+strings.Join(control.GrantActions, ", "))
	}
	if !backup.ValidStack(stack) {
		return control.NewError(control.CodeInvalid, "the stack name is not valid")
	}
	return checkExpires(expires, now)
}

func checkExpires(expires string, now time.Time) *control.Error {
	if expires != "" {
		day, err := grants.ParseExpires(expires)
		if err != nil {
			return control.NewError(control.CodeInvalid, "the expiry is not a date of the form YYYY-MM-DD")
		}
		if !now.Before(day.AddDate(0, 0, 1)) {
			return control.NewError(control.CodeInvalid, "the expiry date is in the past")
		}
	}
	return nil
}

// grantee resolves a user name to its ID and checks the user has access to the channel, as an administrator in
// the service group. Any doubt about the user database means no access.
func (g *grantService) grantee(user string) (uint32, string, error) {
	if user == "" || len(user) > 256 {
		return 0, "", control.NewError(control.CodeInvalid, "the user name is not valid")
	}
	uid, ok, err := g.users.UID(user)
	switch {
	case err != nil:
		g.log.Error("the user database cannot be read", "error", printable(err.Error()))
		return 0, "", control.NewError(control.CodeInternal, "internal error")
	case !ok:
		return 0, "", control.NewError(control.CodeNoSuchUser, "the host has no such user")
	}
	if admin, err := g.users.Admin(uid); err != nil || !admin {
		return 0, "", control.NewError(control.CodeUserNoAccess, "grants are for users with access to the service only")
	}
	return uid, user, nil
}

func (g *grantService) handleRemove(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.GrantRemoveArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	list, err := g.load()
	if err != nil {
		return nil, err
	}
	// A stack the caller names must be the stack of the grant, or the request was made for another one.
	if a.Stack != "" && !slices.ContainsFunc(list, func(x control.Grant) bool { return x.ID == a.ID && x.Stack == a.Stack }) {
		return nil, control.NewError(control.CodeNoSuchGrant, "no grant has this ID")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	gone, err := g.store.Remove(a.ID)
	switch {
	case errors.Is(err, grants.ErrNotFound):
		return nil, control.NewError(control.CodeNoSuchGrant, "no grant has this ID")
	case err != nil:
		return nil, err
	}
	g.log.Info("grant removed", "id", gone.ID, "user", printable(holder(gone)), "action", gone.Action, "target", printable(gone.Stack))
	return control.GrantRemoveResult{Grant: gone}, nil
}

func (g *grantService) handleList(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.GrantListArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	res := control.GrantListResult{Grants: []control.GrantInfo{}}
	list, err := g.store.List()
	if err != nil {
		g.log.Warn("the grants file cannot be read; no grant counts", "error", printable(err.Error()))
		res.Problem = printable(err.Error())
		return res, nil
	}
	now := g.now()
	for _, x := range list {
		if a.Stack != "" && x.Stack != a.Stack && !x.AllStacks || a.User != "" && x.User != a.User || a.Station != "" && x.Station != a.Station {
			continue
		}
		info := control.GrantInfo{Grant: x, Invalid: grants.Invalid(x, now, g.known())}
		info.User, info.Stack = printable(x.User), printable(x.Stack)
		res.Grants = append(res.Grants, info)
	}
	slices.SortFunc(res.Grants, func(x, y control.GrantInfo) int {
		return cmp.Or(strings.Compare(x.Stack, y.Stack), strings.Compare(x.User, y.User), strings.Compare(x.Station, y.Station), strings.Compare(x.Action, y.Action))
	})
	return res, nil
}

// nameOf returns the name the user uid has today; an unreadable user database names nobody.
func (g *grantService) nameOf(uid uint32) (string, bool) {
	name, ok, err := g.users.Name(uid)
	return name, ok && err == nil
}

// stackSetupWith is stackSetup with the host-wide backup switch bound, as a grantService takes it.
func (s *sourceSet) stackSetupWith(hostBackupOff func() bool) func(ctx context.Context, name string) (bool, bool, bool) {
	return func(ctx context.Context, name string) (bool, bool, bool) {
		return s.stackSetup(ctx, name, hostBackupOff)
	}
}

// stackSetup reads the settings of a stack for the plan of a grant. A stack whose settings cannot be read has
// none for this purpose: the plan then shows no backup and no check, which is the cautious answer. The backup
// is the effective one: the default counts, a switch that turns backups off does not.
func (s *sourceSet) stackSetup(ctx context.Context, name string, hostBackupOff func() bool) (settings, backup, check bool) {
	ctx, cancel := context.WithTimeout(ctx, control.StackSettingsTimeout)
	defer cancel()
	st, err := s.LoadStack(ctx, name)
	if err != nil {
		return false, false, false
	}
	switch stacks.EffectiveBackup(st, hostIsOff(hostBackupOff)).Source {
	case stacks.BackupConfigured, stacks.BackupDefault:
		backup = true
	}
	if st.Rules == nil {
		return false, backup, false
	}
	return true, backup, st.Rules.Check.Containers || st.Rules.Check.HTTP != nil
}
