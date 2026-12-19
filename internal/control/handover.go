package control

import (
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"time"
)

// The states of a handover on the target.
const (
	// HandoverOpen takes the archive.
	HandoverOpen = "open"
	// HandoverComplete has the whole archive with the right checksum.
	HandoverComplete       = "complete"
	HandoverImportProposed = "import-proposed"
	// HandoverImporting runs since an administrator approved the import.
	HandoverImporting = "importing"
	// HandoverImported: the first run of the stack succeeded on the target. It is final.
	HandoverImported = "imported"
)

// The states of a handover on the source.
const (
	HandoverExportProposed = "export-proposed"
	// HandoverExporting runs since an administrator approved the export.
	HandoverExporting = "exporting"
	// HandoverReady has the archive, HandoverDelivered gave its last piece out, so the target may have all of it.
	HandoverReady     = "ready"
	HandoverDelivered = "delivered"
	// HandoverRemoveProposed and what follows had the right receipt: the stack runs on the target.
	HandoverRemoveProposed = "remove-proposed"
	HandoverRemoving       = "removing"
	HandoverRemoved        = "removed"
	// HandoverKept leaves the stack on the source, stopped. It is final.
	HandoverKept = "kept"
	// HandoverReturning starts the stack on the source again and goes on to the state in which the handover ended.
	HandoverReturning = "returning"
)

// The states of a handover that ended without a stack on the target, on either side.
const (
	HandoverRejected = "rejected"
	HandoverFailed   = "failed"
	HandoverExpired  = "expired"
	HandoverEnded    = "ended"
	// HandoverNeedsAdmin does not end by itself: on the source nobody told whether the stack runs on the target, or it did
	// not start again; on the target an import broke off and left the stack there.
	HandoverNeedsAdmin = "needs-admin"
)

var handoverStates = []string{HandoverOpen, HandoverComplete, HandoverImportProposed, HandoverImporting, HandoverImported,
	HandoverExportProposed, HandoverExporting, HandoverReady, HandoverDelivered, HandoverRemoveProposed, HandoverRemoving, HandoverRemoved,
	HandoverKept, HandoverReturning, HandoverRejected, HandoverFailed, HandoverExpired, HandoverEnded, HandoverNeedsAdmin}

// HandoverStates returns every state of a handover.
func HandoverStates() []string { return slices.Clone(handoverStates) }

// The sides of a handover: HandoverSource gives the stack away, HandoverTarget takes it.
const (
	HandoverSource = "source"
	HandoverTarget = "target"
)

// The kinds of the proposals of a handover. Only a control station submits them, through the questions about handovers; no
// grant covers them, and each is approved on its own.
const (
	// ProposalKindStackHandoverExport stops a stack and encrypts it for the target. Its content is a ProposalHandoverExport.
	ProposalKindStackHandoverExport = "stack-handover-export"
	// ProposalKindStackHandoverImport imports the archive on the target. Its content is a ProposalHandoverImport.
	ProposalKindStackHandoverImport = "stack-handover-import"
	// ProposalKindStackHandoverRemove removes the stack from the source, where it was taken over. Its content is a
	// ProposalHandoverRemove.
	ProposalKindStackHandoverRemove = "stack-handover-remove"
)

// HandoverProposalKinds returns the kinds of the proposals of a handover.
func HandoverProposalKinds() []string {
	return []string{ProposalKindStackHandoverExport, ProposalKindStackHandoverImport, ProposalKindStackHandoverRemove}
}

// ProposalHandoverExport is the content of a proposal of kind ProposalKindStackHandoverExport. TargetName is the name the
// control station has for the target, not proven by anything; HandoverFingerprint of the recipient is the same on both hosts.
type ProposalHandoverExport struct {
	ID         string `json:"id"`
	Stack      string `json:"stack"`
	TargetName string `json:"target_name"`
	Recipient  string `json:"recipient"`
}

// ProposalHandoverImport is the content of a proposal of kind ProposalKindStackHandoverImport. The archive is not trusted:
// anyone who knows the recipient can make one.
type ProposalHandoverImport struct {
	ID         string `json:"id"`
	Stack      string `json:"stack"`
	SourceName string `json:"source_name"`
	Recipient  string `json:"recipient"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
}

// ProposalHandoverRemove is the content of a proposal of kind ProposalKindStackHandoverRemove.
type ProposalHandoverRemove struct {
	ID         string `json:"id"`
	Stack      string `json:"stack"`
	TargetName string `json:"target_name"`
}

// HandoverFingerprint is the fingerprint of a recipient for a person who compares it on both hosts.
func HandoverFingerprint(recipient string) string {
	sum := sha256.Sum256([]byte(recipient))
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// The commands about handovers on the channel for administrators. An approval runs HandoverBeginCommand, the work of the
// kind and HandoverDoneCommand.
const (
	// HandoverListCommand lists the handovers of the service, or the one named. It takes HandoverListArgs and answers a
	// HandoverListResult without a key, a receipt or a path.
	HandoverListCommand = "handover.list"
	// HandoverOpenCommand answers where the archive lies on the target with the private key that opens it, as long as the
	// import is proposed or runs. It takes HandoverArgs and answers a HandoverArchive. Only root may run it.
	HandoverOpenCommand = "handover.open"
	// HandoverBeginCommand begins the export, the import or the removal whose proposal is being approved. It takes
	// HandoverArgs and answers a HandoverWork. Whoever runs it holds the lock of the work (package handover, Hold) until
	// HandoverDoneCommand answered; work whose lock is free counts as broken off. Only root may run it.
	HandoverBeginCommand = "handover.begin"
	// HandoverDoneCommand reports the end of what HandoverBeginCommand began. It takes HandoverDoneArgs and answers a
	// HandoverInfo. The same report twice is no error. Only root may run it.
	HandoverDoneCommand = "handover.done"
)

// HandoverDoneTimeout is how long a client should wait for HandoverBeginCommand and HandoverDoneCommand, which can wait for
// the container engine.
const HandoverDoneTimeout = 5 * time.Minute

// HandoverListArgs are the arguments of HandoverListCommand; an empty ID asks for all.
type HandoverListArgs struct {
	ID string `json:"id,omitempty"`
}

// HandoverListResult answers HandoverListCommand, the newest handover first.
type HandoverListResult struct {
	Handovers  []HandoverInfo   `json:"handovers"`
	Unreadable []UnreadableInfo `json:"unreadable,omitempty"`
}

// HandoverInfo is a handover as an administrator of the host sees it. Peer is the name the control station has for the other
// host. Fingerprint is HandoverFingerprint of the recipient; it and SHA256 are the same on both hosts. Proposal is the open
// or latest proposal. Note says in words what an administrator has to know, such as why the handover failed.
type HandoverInfo struct {
	ID          string    `json:"id"`
	Side        string    `json:"side"`
	State       string    `json:"state"`
	Stack       string    `json:"stack"`
	Station     string    `json:"station"`
	Peer        string    `json:"peer"`
	Fingerprint string    `json:"fingerprint"`
	Size        int64     `json:"size,omitempty"`
	SHA256      string    `json:"sha256,omitempty"`
	Received    int64     `json:"received,omitempty"`
	Created     time.Time `json:"created"`
	Expires     time.Time `json:"expires"`
	Proposal    string    `json:"proposal,omitempty"`
	Note        string    `json:"note,omitempty"`
	// Engine is the engine of the deploy service that keeps the handover; the interface sets it, the service does not.
	Engine string `json:"engine,omitempty"`
}

// HandoverArgs name a handover with its stack and, for HandoverBeginCommand, the proposal being approved. Receipt is the
// one of the archive that an import begins with: the service keeps it, so that an administrator can still report an import
// whose end nobody reported.
type HandoverArgs struct {
	ID       string `json:"id"`
	Stack    string `json:"stack"`
	Proposal string `json:"proposal,omitempty"`
	Receipt  string `json:"receipt,omitempty"`
}

// HandoverWork answers HandoverBeginCommand. Dir is the private folder of the handover, File the archive in it, which the
// service made empty for an export, and MaxBytes what the archive may have at most. The folder of a rootless instance
// belongs to its user: root opens it and the file without following a link and checks the checksum of what it reads.
type HandoverWork struct {
	HandoverInfo
	Recipient string `json:"recipient"`
	Dir       string `json:"dir"`
	File      string `json:"file"`
	MaxBytes  int64  `json:"max_bytes"`
}

// HandoverArchive answers HandoverOpenCommand. Identity is the private key in the text form of age: it is never shown,
// logged or written.
type HandoverArchive struct {
	HandoverInfo
	Dir      string `json:"dir"`
	File     string `json:"file"`
	Identity string `json:"identity"`
}

// The outcomes of HandoverDoneArgs.
const (
	HandoverOutcomeDone   = "done"
	HandoverOutcomeFailed = "failed"
	// HandoverOutcomeRetry: nothing was changed and the proposal is open again.
	HandoverOutcomeRetry = "retry"
)

// HandoverDoneArgs are the arguments of HandoverDoneCommand. A finished export names Size and SHA256 of the encrypted
// archive and the SHA-256 checksum of the receipt; a finished import the receipt from the manifest, or none for the one it
// began with. Restarted says that a
// failed export left the stack as it was before; otherwise the service starts it when it ran. Message is the reason of a
// failure for the administrators.
type HandoverDoneArgs struct {
	ID            string `json:"id"`
	Stack         string `json:"stack"`
	Outcome       string `json:"outcome"`
	Size          int64  `json:"size,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
	ReceiptSHA256 string `json:"receipt_sha256,omitempty"`
	Receipt       string `json:"receipt,omitempty"`
	Restarted     bool   `json:"restarted,omitempty"`
	Message       string `json:"message,omitempty"`
}
