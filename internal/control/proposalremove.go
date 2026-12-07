package control

import "regexp"

// The kinds that propose the removal of something a person can set up again: a notification channel, a standing
// grant, a stored credential or a webhook. Approving runs the command of the same name by hand. None of them deletes data of
// a stack: the data, volumes, backups and history are never part of such a proposal.
const (
	// ProposalKindNotifyRemove proposes NotifyRemoveCommand for a channel of a deploy service; its content is a
	// ProposalNotifyRemove.
	ProposalKindNotifyRemove = "notify-remove"
	// ProposalKindHostNotifyRemove proposes NotifyRemoveCommand for a channel of the host; its content is a
	// ProposalNotifyRemove. The host service keeps these proposals.
	ProposalKindHostNotifyRemove = "host-notify-remove"
	// ProposalKindGrantRemove proposes GrantRemoveCommand for one standing grant; it is submitted as a
	// ProposalGrantRemoveRequest and stored as a ProposalGrantRemove.
	ProposalKindGrantRemove = "grant-remove"
	// ProposalKindCredentialDelete proposes CredentialDeleteCommand for a stored credential of a deploy service; its
	// content is a ProposalCredentialDelete.
	ProposalKindCredentialDelete = "credential-delete"
	// ProposalKindHookRemove proposes the removal of one webhook of a stack; it is submitted as a
	// ProposalHookRemoveRequest and stored as a ProposalHookRemove. The host service keeps these proposals.
	ProposalKindHookRemove = "hook-remove"
)

// ProposalNotifyRemove is the content of a proposal of kind ProposalKindNotifyRemove or ProposalKindHostNotifyRemove:
// the name of a channel that exists.
type ProposalNotifyRemove struct {
	Name string `json:"name"`
}

// ProposalGrantRemoveRequest is the content a user submits for a proposal of kind ProposalKindGrantRemove: the ID
// of a grant that exists.
type ProposalGrantRemoveRequest struct {
	ID string `json:"id"`
}

// ProposalGrantRemove is the stored content of a proposal of kind ProposalKindGrantRemove. The service fills User,
// Action and Stack from the grant as it is when the proposal is submitted, so an approval can refuse an ID that
// names another grant by then.
type ProposalGrantRemove struct {
	ID     string `json:"id"`
	User   string `json:"user"`
	Action string `json:"action"`
	Stack  string `json:"stack"`
}

// ProposalCredentialDelete is the content of a proposal of kind ProposalKindCredentialDelete: the name of a stored
// credential. It never holds the value.
type ProposalCredentialDelete struct {
	Name string `json:"name"`
}

// ProposalHookRemoveRequest is the content a user submits for a proposal of kind ProposalKindHookRemove: the ID of
// a webhook that exists.
type ProposalHookRemoveRequest struct {
	ID string `json:"id"`
}

// ProposalHookRemove is the stored content of a proposal of kind ProposalKindHookRemove. The service fills Stack
// and Instance from the webhook as it is when the proposal is submitted, so an approval can refuse an ID that names
// another webhook by then. It never holds the hash of a secret.
type ProposalHookRemove struct {
	ID       string `json:"id"`
	Stack    string `json:"stack"`
	Instance string `json:"instance"`
}

var hookIDPattern = regexp.MustCompile(`^h-[0-9a-f]{8}$`)

// ValidHookID reports whether id has the form of a webhook ID.
func ValidHookID(id string) bool { return hookIDPattern.MatchString(id) }

// CodeNoSuchHook answers a proposal of kind ProposalKindHookRemove that names a webhook the receiver does not have.
const CodeNoSuchHook = "no-such-hook"
