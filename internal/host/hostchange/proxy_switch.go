package hostchange

import (
	"context"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// ActionProxySwitch is "proxy.switch <traefik|caddy>": the reverse proxy that qhost leads is replaced by the other
// recipe. The list of routes and the networks of the app stacks stay as they are; the new proxy gets a file for every
// route and joins the same networks. Its argument is one of two fixed names, so a proposal may name it. It also takes OptionReplaceChanged
// for the files of the old proxy.
const ActionProxySwitch = "proxy.switch"

// partProxyDown is the part that takes the containers and networks of the old proxy away; it has no undo, because
// the stack comes back from its files.
const partProxyDown = "proxy-down"

// partProxyRoutes is the part that writes the files of the routes and commits them with the stack; its undo removes
// the files it wrote.
const partProxyRoutes = "proxy-routes"

// proxyOf returns the proxy of a recipe name.
func proxyOf(name string) (proxy, bool) {
	for _, p := range proxies {
		if p.recipe == name {
			return p, true
		}
	}
	return proxy{}, false
}

// ledProxy returns the proxy other than target that qhost leads, with its entry of the state file.
func ledProxy(st recipe.State, target proxy) (proxy, recipe.Entry, bool) {
	for _, p := range proxies {
		if e, ok := st.Recipes[p.recipe]; ok && p.recipe != target.recipe {
			return p, e, true
		}
	}
	return proxy{}, recipe.Entry{}, false
}

// refuseSecondProxy is what an install of a proxy recipe says while the other proxy is led by qhost: both want the
// ports 80 and 443, so a second install would start the new container beside the old one and one of them would fail.
// The switch stops the old one first and keeps the routes.
func refuseSecondProxy(st recipe.State, rec recipe.Recipe) error {
	target, ok := proxyOf(rec.Name)
	if !ok {
		return nil
	}
	if other, _, led := ledProxy(st, target); led {
		return Refusef("%s is your reverse proxy already, and %s would need the same ports 80 and 443. To replace it and keep all routes, "+
			"run: sudo qhost software switch %s. qhost changed nothing", other.title, target.title, target.recipe)
	}
	return nil
}

// refuseSecondProxyNow reads the state file for refuseSecondProxy; a state that cannot be read refuses nothing here, the
// guard of the action reads it again as root.
func refuseSecondProxyNow(rec recipe.Recipe) error {
	st, err := readRecipeState()
	if err != nil {
		return nil
	}
	return refuseSecondProxy(st, rec)
}

// planSwitchProxy builds the action from the parts of the remove of the old proxy and the install of the new one, with
// the removal of the containers in between and the files of the routes written before the new stack is committed,
// because its containers start only when it is.
func (a recipeActions) planSwitchProxy(args []string) (Plan, error) {
	args, replace, err := cutReplaceChanged(args)
	if err != nil {
		return Plan{}, err
	}
	if len(args) != 1 {
		return Plan{}, Argf("%s takes the recipe of the new reverse proxy: traefik or caddy", ActionProxySwitch)
	}
	target, ok := proxyOf(args[0])
	if !ok {
		return Plan{}, Argf("%q is no reverse proxy recipe: use traefik or caddy", args[0])
	}
	st, err := readRecipeState()
	if err != nil {
		return Plan{}, err
	}
	if _, ok := st.Recipes[target.recipe]; ok {
		return Plan{}, Refusef("%s is your reverse proxy already", target.title)
	}
	old, entry, ok := ledProxy(st, target)
	if !ok {
		return Plan{}, Refusef("qhost leads no reverse proxy to switch from. Install %s instead: sudo qhost software install %s", target.title, target.recipe)
	}
	newRec, _ := a.recipes.Get(target.recipe)
	oldRec, ok := a.recipes.Get(old.recipe)
	if !ok {
		return Plan{}, Argf("%v", a.recipes.Unknown(old.recipe))
	}
	given := map[string]string{}
	for _, s := range newRec.Settings {
		if v, ok := entry.Settings[s.Key]; ok {
			given[s.Key] = v
		}
	}
	values, err := newRec.Check(given)
	if err != nil {
		return Plan{}, Argf("%v", err)
	}
	oldFiles, newFiles := a.filesOf(oldRec, replace), a.filesOf(newRec, nil)
	parts, err := switchParts(oldFiles, old, newFiles, target, values)
	if err != nil {
		return Plan{}, err
	}
	guard := newFiles.checked(oldFiles.checked(a.switchGuard(oldRec, newRec, target)))
	return composePlan(switchSentence(old, target, values, parts), guard, parts), nil
}

// switchGuard refuses at capture what the state of the host does not allow: the new proxy led or foreign already, the
// old one not led.
func (a recipeActions) switchGuard(oldRec, newRec recipe.Recipe, target proxy) func(context.Context) error {
	return func(ctx context.Context) error {
		err := a.guard(newRec, &recipeRun{}, func(d recipe.Detection) error {
			if d.Entry != nil && !d.Stale {
				return Refusef("%s is led by qhost already", target.title)
			}
			if d.Status == recipe.Foreign {
				return Refusef("%s is there already and not led by qhost; move it away first", target.title)
			}
			return nil
		})(ctx)
		if err != nil {
			return err
		}
		return a.guard(oldRec, &recipeRun{}, wantLed(oldRec, true))(ctx)
	}
}

// switchParts are the parts of the switch in their order: the old proxy stops, its containers go, its files go; the new
// stack is written, with the routes committed together with it; the state file changes once.
func switchParts(oldFiles *recipeFiles, old proxy, newFiles *recipeFiles, target proxy, values map[string]string) ([]recipePart, error) {
	removeOld := stackRemoveParts(oldFiles.rec, oldFiles)
	down := proxyDownPart(old, fmt.Sprintf("Take the containers and the network of %s away with 'docker compose down' (no -v: volumes stay), so that its ports and "+
		"its network range are free for %s.", old.title, target.title))
	install, err := stackInstallParts(newFiles.rec, values, false, newFiles)
	if err != nil {
		return nil, err
	}
	parts := append([]recipePart{removeOld[0], down}, removeOld[1:]...)
	parts = append(parts, install...)
	state, err := switchStatePart(old, target, values, newFiles)
	return append(parts, state), err
}

// switchStatePart is one part for both changes of the state file: it is captured before and sealed after both, so the
// undo restores the file once.
func switchStatePart(old, target proxy, values map[string]string, files *recipeFiles) (recipePart, error) {
	set, err := statePlan(stateSet, target.recipe, "", func(ctx context.Context) recipeStateInput {
		return recipeStateInput{Origin: recipe.OriginInstalled, Journal: EntryID(ctx), Settings: values, Revision: files.rec.Revision, Files: files.marks()}
	})
	if err != nil {
		return recipePart{}, err
	}
	del, err := statePlan(stateDelete, old.recipe, "", nil)
	if err != nil {
		return recipePart{}, err
	}
	resolveSet := set.Resolve
	set.Commands = append(set.Commands, del.Commands...)
	set.Resolve = func(ctx context.Context) ([]Command, error) {
		cmds, err := resolveSet(ctx)
		return append(cmds, del.Commands...), err
	}
	return recipePart{partState, set}, nil
}

// switchSentence is what the admin confirms.
func switchSentence(old, target proxy, values map[string]string, parts []recipePart) string {
	s := fmt.Sprintf("Switch the reverse proxy from %s to %s. Both use the ports 80 and 443, so %s is stopped and removed first: from then until %s runs, "+
		"usually some seconds, no domain is served. %s", old.title, target.title, old.title, target.title, joinSentences(parts))
	s += fmt.Sprintf(" The list of routes, the networks of your app stacks and the data of both proxies stay: %s gets a file for every route and joins the same "+
		"networks; the certificates of %s are not used by %s, which gets new ones. Undo puts the files of %s back, with a file for every route of the list as it is then, and stops %s; %s stays stopped until "+
		"'qhost stack start %s'.", target.title, old.title, target.title, old.title, target.title, old.title, old.recipe)
	if len(values) > 0 {
		s += " Settings carried over: " + settingsText(values) + "."
	}
	return s
}

func joinSentences(parts []recipePart) string {
	var out []string
	for _, p := range parts {
		if p.plan.Sentence != "" && p.kind != partState {
			out = append(out, p.plan.Sentence)
		}
	}
	return strings.Join(out, " ")
}

func settingsText(values map[string]string) string {
	var out []string
	for k, v := range values {
		out = append(out, k+"="+v)
	}
	return strings.Join(out, ", ")
}
