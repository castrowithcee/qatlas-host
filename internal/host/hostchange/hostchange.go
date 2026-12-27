// Package hostchange is the framework for changes to the host that run as root: an action describes itself
// in plain words and exact commands, the runner records the previous state in a root-only journal before it
// changes anything, checks the result, and restores the previous state when the change or its check fails.
// Default registers the production actions: the user actions of users.go, the folder action of folder.go and
// the file actions of file.go and filemove.go, the removal of a control station in station.go and the service
// actions of services.go, the package actions of packages.go, the recipe actions of recipe_actions.go, the ban
// action of fail2ban.go, the end of a session in session_end.go, the block of an address in address_block.go, the firewall actions of firewall.go and firewall_takeover.go, the restart of reboot.go, the
// backup target actions of backup_targets.go, the profile actions of profile_assign.go, the area action of area.go and the actions of the WireGuard hub,
// its members and the takeover of a WireGuard that is there in vpn_hub.go, vpn_member.go and vpn_takeover.go, and the
// export and the import of a stack in stack_export.go and stack_import.go.
package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// DefaultSecretLabel stands for a secret input wherever a command is shown.
const DefaultSecretLabel = "<password>"

// Command is one program call or one built-in step. Argv is shown and run exactly as it is. A secret goes to
// the program's standard input only; it is never part of Argv, of the displayed text or of any output.
type Command struct {
	Argv []string
	// Builtin marks a step that qhost runs itself instead of a program; Argv[0] names one of builtinSteps.
	Builtin bool
	// Secret is the standard input of the program, shown as SecretLabel.
	Secret []byte
	// SecretLabel replaces the secret in the displayed command; empty means DefaultSecretLabel.
	SecretLabel string
}

func (c Command) label() string {
	if c.SecretLabel != "" {
		return c.SecretLabel
	}
	return DefaultSecretLabel
}

// Display is the command as the confirmation, the journal and the audit entry show it.
func (c Command) Display() string {
	parts := make([]string, len(c.Argv))
	for i, a := range c.Argv {
		parts[i] = shellQuote(a)
	}
	text := strings.Join(parts, " ")
	if c.Builtin {
		text = builtinPrefix + text
	}
	if len(c.Secret) > 0 {
		text += " < " + c.label()
	}
	return text
}

// String, GoString and MarshalJSON keep the secret out of every formatting verb and encoder.
func (c Command) String() string   { return c.Display() }
func (c Command) GoString() string { return c.Display() }
func (c Command) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.Display())
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func shellQuote(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Plan is what an action does with one set of arguments.
type Plan struct {
	// Sentence says in one sentence of plain words what happens.
	Sentence string
	// Commands run in this order, exactly as shown.
	Commands []Command
	// Capture reads the previous state of everything the change touches. The result is journaled before the
	// first command runs and is the only input of the inverse. It may hold sensitive data.
	Capture func(ctx context.Context) (json.RawMessage, error)
	// Seal, when set, runs after the commands that ran, whether or not they all succeeded, and returns the state
	// that replaces the captured one: it holds what is known only now, such as the UID the system assigned. An
	// error counts as a failed change.
	Seal func(ctx context.Context) (json.RawMessage, error)
	// Check runs after the commands; an error means the change is not acceptable and is taken back.
	Check func(ctx context.Context) error
	// Resolve, when set, runs after Capture and returns the commands that run, in place of Commands, for a plan whose
	// commands depend on the state Capture read, such as the packages that are not installed yet. Commands then
	// is what a preview shows and must name at least everything Resolve may return. Resolve changes nothing.
	Resolve func(ctx context.Context) ([]Command, error)
	// Notice, when set, is asked once the change stands for what the person has to know about its result, empty for
	// nothing. It joins the warning of the report and must not hold a secret.
	Notice func() string
	// Live says that the output of the commands is shown while they run, when the runner has a terminal for it.
	Live bool
	// NotReversible is the reason the change cannot be undone; empty means the definition's Inverse applies.
	NotReversible string
	// PartialSteps says that a command can fail after it changed part of the host and that the inverse is
	// safe on any intermediate state, so the runner restores also when the first command failed. Without it
	// a failed first command counts as having changed nothing.
	PartialSteps bool
	// TakesBack says that a command that fails took back what it did and says in its error what is left, so the
	// runner adds nothing to it.
	TakesBack bool
	// RevertAfter, when set, is the deadline after which the root helper takes the change back unless it is
	// confirmed. The runner orders this before the first command and moves the deadline once the change stands. Only a
	// reversible change can have one.
	RevertAfter time.Duration
	// NeedsRevertAfter refuses the change without a deadline: it is safe only when the root helper takes it back
	// unless a new login confirms it.
	NeedsRevertAfter bool
	// NoRevertAfter is the reason the root helper cannot take the change back, so that it gets no deadline; empty means it
	// can.
	NoRevertAfter string
	// Redact lists further values that must never appear in an error text, beyond the command secrets: a
	// password inside a larger standard input, for example.
	Redact [][]byte
}

// Definition is a registered action.
type Definition struct {
	// ID is the fixed identifier, for example "group.add-member".
	ID string
	// WantsSecret makes the CLI read the secret input from standard input and pass it to Plan.
	WantsSecret bool
	// PreviewSecret stands in for the secret input where a plan is only shown, never run; empty means
	// DefaultPreviewSecret. Set it when Plan rejects that default, as for a structured input.
	PreviewSecret []byte
	// LooksWithoutSecret says that Capture and Resolve do not depend on the secret input, so that Look reads the state of
	// the host with the placeholder, before a person gives the input.
	LooksWithoutSecret bool
	// Plan validates the arguments and builds the plan. It reads nothing from the host: the TUI calls it to
	// show the confirmation before it asks for root.
	Plan func(args []string, secret []byte) (Plan, error)
	// Inverse builds the plan that returns to the captured state; nil means the action is never reversible.
	Inverse func(previous json.RawMessage) (Plan, error)
	// CutOff completes the captured state of a change whose process ended before Seal, so that Inverse takes back what
	// stands of it: it reads the host and changes nothing. It must also hold after a take-back that stopped halfway. A nil
	// state says that nothing of the change stands, so that there is nothing to take back. Without CutOff Inverse gets the
	// state as it is.
	CutOff func(ctx context.Context, previous json.RawMessage) (json.RawMessage, error)
	// Reveal completes the state of a change that did end, before Inverse, with what the journal must not hold, such as the
	// checksum of a content that can be a secret. It reads the host and changes nothing.
	Reveal func(ctx context.Context, previous json.RawMessage) (json.RawMessage, error)
}

// ArgumentError marks arguments an action refuses.
type ArgumentError struct{ Msg string }

func (e *ArgumentError) Error() string { return e.Msg }

// Argf builds an ArgumentError.
func Argf(format string, a ...any) error { return &ArgumentError{fmt.Sprintf(format, a...)} }

// RefusedError marks a change that a protection rule or the state of the host refuses before anything runs.
// Override names the option that lifts the refusal; empty means nothing does. Changed are the files that the change
// would overwrite or remove although they were changed by hand; the option of each one (FileChange.Option) lifts the
// refusal for that content.
type RefusedError struct {
	Msg, Override string
	Changed       []FileChange
	// Moot says that the host is already as the change would leave it.
	Moot bool
}

func (e *RefusedError) Error() string { return e.Msg }

// Refusef builds a RefusedError.
func Refusef(format string, a ...any) error { return &RefusedError{Msg: fmt.Sprintf(format, a...)} }

// nothingToChangef builds the RefusedError of a change that has nothing left to do.
func nothingToChangef(format string, a ...any) error {
	return &RefusedError{Msg: "nothing to change: " + fmt.Sprintf(format, a...), Moot: true}
}

// RefusePermanentf builds a RefusedError that only root lifts, with the option permanent, for a change that
// could not be undone exactly.
func RefusePermanentf(format string, a ...any) error {
	return &RefusedError{Msg: fmt.Sprintf(format, a...), Override: OptionPermanent}
}

type actorKey struct{}

// withActor hands the human behind the sudo call to Capture and Check.
func withActor(ctx context.Context, uid int) context.Context {
	return context.WithValue(ctx, actorKey{}, uid)
}

// ActingUID is the human behind the sudo call, as the runner received it; 0 means root itself or unknown.
func ActingUID(ctx context.Context) int {
	uid, _ := ctx.Value(actorKey{}).(int)
	return uid
}

type entryKey struct{}

// withEntryID hands the ID of the journal entry of this run to Capture, Resolve and Check.
func withEntryID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, entryKey{}, id)
}

// EntryID is the ID of the journal entry the runner writes for this run; empty outside a run.
func EntryID(ctx context.Context) string {
	id, _ := ctx.Value(entryKey{}).(string)
	return id
}

func isRefusal(err error) (*RefusedError, bool) {
	var r *RefusedError
	ok := errors.As(err, &r)
	return r, ok
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*\.[a-z][a-z0-9-]*$`)

// Registry maps action identifiers to definitions.
type Registry struct{ defs map[string]Definition }

func NewRegistry() *Registry { return &Registry{defs: map[string]Definition{}} }

// Register adds an action; an invalid or duplicate identifier is a programming error and is returned.
func (r *Registry) Register(d Definition) error {
	if !idPattern.MatchString(d.ID) {
		return fmt.Errorf("invalid action id %q", d.ID)
	}
	if d.Plan == nil {
		return fmt.Errorf("action %s has no plan", d.ID)
	}
	if _, dup := r.defs[d.ID]; dup {
		return fmt.Errorf("action %s is registered twice", d.ID)
	}
	r.defs[d.ID] = d
	return nil
}

func (r *Registry) Lookup(id string) (Definition, bool) {
	d, ok := r.defs[id]
	return d, ok
}

// IDs lists the registered identifiers in order.
func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.defs))
	for id := range r.defs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// DefaultPreviewSecret is the secret input of an action whose plan is shown without a real secret.
const DefaultPreviewSecret = "preview-only-secret"

// Preview builds the plan of an action to show it before anything is asked or read: an action that wants a secret
// gets its preview placeholder, which never reaches a command that runs.
func (r *Registry) Preview(id string, args []string) (Plan, error) {
	d, ok := r.defs[id]
	if !ok {
		return Plan{}, fmt.Errorf("unknown action %q", id)
	}
	return d.Plan(args, d.placeholder())
}

// placeholder stands in for the secret input of the action, nil for an action without one.
func (d Definition) placeholder() []byte {
	switch {
	case !d.WantsSecret:
		return nil
	case len(d.PreviewSecret) > 0:
		return d.PreviewSecret
	}
	return []byte(DefaultPreviewSecret)
}

// Describe builds the plan of an action without running or reading anything.
func (r *Registry) Describe(id string, args []string, secret []byte) (Plan, error) {
	d, ok := r.defs[id]
	if !ok {
		return Plan{}, fmt.Errorf("unknown action %q", id)
	}
	return d.Plan(args, secret)
}

// Default is the registry of the production actions.
func Default() *Registry { return DefaultWithFirewall(DefaultFirewallHost()) }

// DefaultWithFirewall is Default with the firewall actions reading fw, so that tests of a whole interface do not plan
// on the firewall of the machine they run on.
func DefaultWithFirewall(fw FirewallHost) *Registry {
	r := NewRegistry()
	for _, register := range []func(*Registry) error{
		func(r *Registry) error { return RegisterUserActions(r, DefaultUserHost()) },
		func(r *Registry) error { return RegisterFolderActions(r, DefaultFolderHost()) },
		RegisterFileActions,
		registerStationActions,
		func(r *Registry) error { return RegisterServiceActions(r, hostservices.Reader{}) },
		func(r *Registry) error { return RegisterPackageActions(r, pkgmgr.SystemEnv()) },
		func(r *Registry) error {
			return RegisterRecipeActions(r, RecipeHost{Env: pkgmgr.SystemEnv(), Services: hostservices.Reader{}, Recipes: recipes.Default()})
		},
		func(r *Registry) error { return registerTmuxConfigAction(r, DefaultUserHost().Accounts) },
		registerFail2banActions,
		registerCrowdSecActions,
		func(r *Registry) error { return RegisterSessionActions(r, DefaultLoginHost()) },
		func(r *Registry) error { return RegisterAddressActions(r, DefaultAddressHost()) },
		registerRebootAction,
		func(r *Registry) error { return RegisterAutoUpdateActions(r, DefaultAutoHost()) },
		func(r *Registry) error { return RegisterSSHActions(r, DefaultSSHHost()) },
		func(r *Registry) error { return RegisterFirewallActions(r, fw) },
		func(r *Registry) error { return RegisterFirewallReasonActions(r, fw) },
		func(r *Registry) error {
			return RegisterFirewallTakeoverActions(r, TakeoverHost{FirewallHost: fw})
		},
		func(r *Registry) error { return RegisterSecurityActions(r, DefaultSecurityHost()) },
		func(r *Registry) error { return RegisterProfileActions(r, DefaultProfileHost()) },
		func(r *Registry) error { return RegisterAreaActions(r, AreaHost{File: areas.FilePath}) },
		registerBackupActions,
		registerStackExportAction,
		registerStackImportAction,
		func(r *Registry) error { return RegisterVPNActions(r, DefaultVPNHost()) },
		RegisterNetworkActions,
		func(r *Registry) error { return RegisterFirewallFromActions(r, fw) },
		func(r *Registry) error { return RegisterFirewallRestoreAction(r, fw) },
		RegisterRouteActions,
		func(r *Registry) error { return RegisterSSHExternalActions(r, VPNHost{Firewall: fw}) },
	} {
		if err := register(r); err != nil {
			panic(err)
		}
	}
	return r
}
