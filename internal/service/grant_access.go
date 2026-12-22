package service

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/grants"
)

// grantInspectWait bounds the lookup of a container before a grant decides on it.
const grantInspectWait = 10 * time.Second

type grantKey struct{}

// withGrant returns ctx carrying the grant a request runs under.
func withGrant(ctx context.Context, g control.Grant) context.Context {
	return context.WithValue(ctx, grantKey{}, g)
}

// grantOf returns the grant the request a handler serves runs under; false for a request that needs none.
func grantOf(ctx context.Context) (control.Grant, bool) {
	g, ok := ctx.Value(grantKey{}).(control.Grant)
	return g, ok
}

// grantTurn remembers that the right of a request under a grant ended before all of it began; nil for a request without one.
type grantTurn struct{ ended atomic.Bool }

func (t *grantTurn) over() bool { return t != nil && t.ended.Load() }

// answer is resp in the words of a grant when the end of the grant stopped the request.
func (t *grantTurn) answer(resp control.Response) control.Response {
	if t.over() && resp.Error != nil && resp.Error.Code == control.CodeOrderNotPermitted {
		return errorResponse(control.NewError(control.CodeNotRoot, wayGrantEnded))
	}
	return resp
}

// underGrant returns ctx for the request req of uid that runs under g. The engine decides it once more, as dispatch did,
// before each thing it begins, since a request can wait long for its turn. One refusal ends the request for good.
func (s *server) underGrant(ctx context.Context, uid uint32, access control.Access, req control.Request, g control.Grant) (context.Context, *grantTurn) {
	ctx, t := withGrant(ctx, g), &grantTurn{}
	return engine.OrderedBy(ctx, "the user "+printable(g.User), func() bool {
		if t.over() {
			return false
		}
		err := s.authorize(uid, access)
		stands := err == nil
		if !stands && peerRefusal(err).Code == control.CodeNotRoot {
			now, granted := s.grant(ctx, uid, req.Command, req.Args)
			stands = granted && now.Stack == g.Stack // a container name can move to another stack meanwhile
		}
		if !stands {
			t.ended.Store(true)
		}
		return stands
	}), t
}

// cover is the grantCheck of the service. The request must have the one narrow form of a grantable action, and
// the grants file, read now, must hold a valid grant of the user for that action and stack. An unreadable file
// or user database, arguments that do not decode strictly and a container without a stack of this instance
// all mean no grant.
func (g *grantService) cover(ctx context.Context, uid uint32, command string, raw json.RawMessage) (control.Grant, bool) {
	action, stack, ok := g.narrow(ctx, command, raw)
	if !ok || !backup.ValidStack(stack) {
		return control.Grant{}, false
	}
	list, err := g.store.List()
	if err != nil {
		g.log.Warn("the grants file cannot be read; no grant counts", "error", printable(err.Error()))
		return control.Grant{}, false
	}
	now := g.now()
	for _, x := range list {
		if ofUser(x, uid) && x.Action == action && x.Stack == stack && grants.Invalid(x, now, g.known()) == "" {
			return x, true
		}
	}
	return control.Grant{}, false
}

// narrow returns the grantable action and the stack of a request that has exactly the form a grant of that
// action covers, decoded at least as strictly as its handler decodes it; ok is false for every other request.
func (g *grantService) narrow(ctx context.Context, command string, raw json.RawMessage) (action, stack string, ok bool) {
	switch command {
	case control.StackRestartCommand:
		var a control.StackActionArgs
		if !strictArgs(raw, &a, "stack") {
			return "", "", false
		}
		return control.GrantActionStackRestart, a.Stack, true
	case control.UpdatesListCommand, control.ChangelogShowCommand:
		stack, ok := narrowQuery(command, raw)
		return control.GrantActionUpdateCheck, stack, ok
	case control.UpdateRunCommand:
		var a control.UpdateRunArgs
		if !strictArgs(raw, &a, "stacks", "version", "variable") || len(a.Stacks) != 1 || a.Version != "" || a.Variable != "" {
			return "", "", false
		}
		return control.GrantActionUpdateRun, a.Stacks[0], true
	case control.ContainerRestartCommand:
		var a control.ContainerActionArgs
		if !strictArgs(raw, &a, "name", "grace_seconds") || a.Name == "" || a.GraceSeconds != 0 || g.containerStack == nil {
			return "", "", false
		}
		ctx, cancel := context.WithTimeout(ctx, grantInspectWait)
		defer cancel()
		stack, ok := g.containerStack(ctx, a.Name)
		return control.GrantActionContainerRestart, stack, ok
	}
	return "", "", false
}

// narrowQuery is narrow for the two commands update.check covers: a listing that refreshes or reads release
// notes, and the release notes of a stack.
func narrowQuery(command string, raw json.RawMessage) (stack string, ok bool) {
	if command == control.ChangelogShowCommand {
		var a control.ChangelogArgs
		ok = strictArgs(raw, &a, "stack", "version", "variable")
		return a.Stack, ok
	}
	var a control.UpdatesArgs
	ok = strictArgs(raw, &a, "stack", "refresh", "changelog") && (a.Refresh || a.Changelog)
	return a.Stack, ok
}

// strictArgs decodes raw into a as its handler does and also requires one JSON object whose members are among
// names, each spelled exactly so and present once: encoding/json would take another letter case or a repeated
// member too, and the last one would win.
func strictArgs(raw json.RawMessage, a any, names ...string) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for dec.More() {
		t, err := dec.Token()
		name, ok := t.(string)
		if err != nil || !ok || seen[name] || !slices.Contains(names, name) {
			return false
		}
		seen[name] = true
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return false
		}
	}
	return decodeArgs(raw, a) == nil
}
