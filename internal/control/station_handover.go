package control

import (
	"encoding/base64"
	"regexp"
	"slices"
	"time"
)

// The questions about handovers, for a control station of StationRolePropose only. A handover moves one stack from the
// source, the host that gives it away, to the target: the station asks both and carries the encrypted archive from one to
// the other, which it cannot read. The deploy service of an engine keeps its side of the handover and answers the station
// that began it; every other handover is one that does not exist for it.
const (
	// StationHandoverOpenCommand begins a handover on the target, which makes its id and the key the archive is encrypted
	// for. Its arguments are StationHandoverOpenArgs.
	StationHandoverOpenCommand = "station.handover.open"
	// StationHandoverExportCommand proposes the export on the source. Its arguments are StationHandoverExportArgs.
	StationHandoverExportCommand = "station.handover.export"
	// StationHandoverStatusCommand asks either side how the handover stands. Its arguments are StationHandoverArgs.
	StationHandoverStatusCommand = "station.handover.status"
	// StationHandoverReadCommand reads a piece of the archive on the source. Its arguments are StationHandoverReadArgs, its
	// answer is a StationHandoverPiece.
	StationHandoverReadCommand = "station.handover.read"
	// StationHandoverWriteCommand writes a piece of the archive on the target. Its arguments are StationHandoverPiece.
	StationHandoverWriteCommand = "station.handover.write"
	// StationHandoverImportCommand proposes the import on the target, which must have the whole archive. Its arguments are
	// StationHandoverArgs.
	StationHandoverImportCommand = "station.handover.import"
	// StationHandoverRemoveCommand hands the receipt of the target to the source and proposes to remove the stack there. Its
	// arguments are StationHandoverRemoveArgs.
	StationHandoverRemoveCommand = "station.handover.remove"
	// StationHandoverEndCommand ends the handover on either side, the target first. Its arguments are
	// StationHandoverEndArgs.
	StationHandoverEndCommand = "station.handover.end"
)

var stationHandoverQuestions = []string{StationHandoverOpenCommand, StationHandoverExportCommand, StationHandoverStatusCommand,
	StationHandoverReadCommand, StationHandoverWriteCommand, StationHandoverImportCommand, StationHandoverRemoveCommand, StationHandoverEndCommand}

// StationHandoverQuestion reports whether command is a question about handovers. All but StationHandoverReadCommand answer
// a StationHandover.
func StationHandoverQuestion(command string) bool {
	return slices.Contains(stationHandoverQuestions, command)
}

// StationHandoverQuestions returns the commands of StationHandoverQuestion.
func StationHandoverQuestions() []string { return slices.Clone(stationHandoverQuestions) }

// StationHandoverTransfer reports whether command moves a piece of the archive, of which one session may ask more than of
// other questions.
func StationHandoverTransfer(command string) bool {
	return command == StationHandoverReadCommand || command == StationHandoverWriteCommand
}

const (
	// HandoverPieceBytes is the largest piece of an archive in one question or answer. In base64 it stays below
	// MaxResponseBytes.
	HandoverPieceBytes = 512 << 10
	// HandoverMaxBytes is the largest archive a handover takes, and what all archives a target keeps may have together.
	HandoverMaxBytes = 100 << 30
)

// StationMaxFrame bounds one request of a control station of role where the questions about handovers are answered: on the
// channel of a deploy service and in the forced command. StationMaxQuestion bounds each question once it is known.
func StationMaxFrame(role string) int {
	if role == StationRolePropose {
		return StationMaxRequest(role) + base64.StdEncoding.EncodedLen(HandoverPieceBytes)
	}
	return StationMaxRequest(role)
}

// StationMaxQuestion bounds the request with question of a control station of role: only a piece of an archive takes more
// than StationMaxRequest.
func StationMaxQuestion(role, question string) int {
	if question == StationHandoverWriteCommand {
		return StationMaxFrame(role)
	}
	return StationMaxRequest(role)
}

// StationHandoverOpenArgs name the stack, the engine it goes into and the name the station has for the source.
type StationHandoverOpenArgs struct {
	Stack      string `json:"stack"`
	Engine     string `json:"engine"`
	SourceName string `json:"source_name"`
}

// StationHandoverExportArgs name the handover with the id and the recipient the target made, the stack with its engine and
// the name the station has for the target.
type StationHandoverExportArgs struct {
	ID         string `json:"id"`
	Stack      string `json:"stack"`
	Engine     string `json:"engine"`
	Recipient  string `json:"recipient"`
	TargetName string `json:"target_name"`
}

// StationHandoverArgs name a handover and the engine whose deploy service keeps it.
type StationHandoverArgs struct {
	ID     string `json:"id"`
	Engine string `json:"engine"`
}

// StationHandoverReadArgs ask for the piece at Offset.
type StationHandoverReadArgs struct {
	ID     string `json:"id"`
	Engine string `json:"engine"`
	Offset int64  `json:"offset"`
}

// StationHandoverRemoveArgs carry the receipt from the StationHandover of the target.
type StationHandoverRemoveArgs struct {
	ID      string `json:"id"`
	Engine  string `json:"engine"`
	Receipt string `json:"receipt"`
}

// StationHandoverEndArgs end a handover. On the source, once the target may have the whole archive, Proof is the EndProof
// of the target, without which the source does not start the stack again by itself.
type StationHandoverEndArgs struct {
	ID     string `json:"id"`
	Engine string `json:"engine"`
	Proof  string `json:"proof,omitempty"`
}

// StationHandoverPiece is a piece of an archive, at most HandoverPieceBytes long, with the size and the SHA-256 checksum
// of the whole archive. It is the answer of the source and, unchanged but for the engine, the arguments for the target. The
// target takes the pieces in their order without a gap; one it has already is no error. EndSeal is the secret of the end of
// the handover, encrypted for the recipient by the source, which the station cannot read.
type StationHandoverPiece struct {
	ID      string `json:"id"`
	Engine  string `json:"engine"`
	Offset  int64  `json:"offset"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	Data    []byte `json:"data"`
	EndSeal []byte `json:"end_seal,omitempty"`
}

// maxHandoverSealBytes bounds the EndSeal of a piece.
const maxHandoverSealBytes = 1 << 10

// StationHandover is one side of a handover as the control station that began it sees it. State is one of the Handover
// states. Size and SHA256 are those of the whole encrypted archive, zero and empty until the side knows them, and Received
// is how much of it the target has. Receipt is set by the target in the state HandoverImported alone, EndProof, the secret
// of EndSeal, by the target in a state of HandoverOver alone.
type StationHandover struct {
	ID        string    `json:"id"`
	Engine    string    `json:"engine"`
	State     string    `json:"state"`
	Recipient string    `json:"recipient"`
	Size      int64     `json:"size,omitempty"`
	SHA256    string    `json:"sha256,omitempty"`
	Received  int64     `json:"received,omitempty"`
	Expires   time.Time `json:"expires"`
	Receipt   string    `json:"receipt,omitempty"`
	EndProof  string    `json:"end_proof,omitempty"`
}

// The codes of the refusals of a handover. A control station gets the text of StationHandoverText with them and nothing of
// the host.
const (
	// CodeHandoverState refuses what the state of the handover does not allow.
	CodeHandoverState = "handover-state"
	// CodeHandoverImporting and CodeHandoverImported refuse to end a handover on the target: the import runs, or its end is
	// not known, or the stack runs there.
	CodeHandoverImporting = "handover-importing"
	CodeHandoverImported  = "handover-imported"
	// CodeHandoverOffset refuses a piece that does not follow the last one or differs from what the target has there.
	CodeHandoverOffset = "handover-offset"
	// CodeHandoverChecksum refuses the last piece: the archive has another checksum and is written from the start again.
	CodeHandoverChecksum = "handover-checksum"
	// CodeHandoverSpace refuses an archive that is too large or finds no room.
	CodeHandoverSpace = "handover-space"
	// CodeHandoverLimit refuses a handover because the station has too many.
	CodeHandoverLimit = "handover-limit"
	// CodeHandoverReceipt refuses a receipt that is not the one of the archive.
	CodeHandoverReceipt = "handover-receipt"
	// CodeHandoverStarted refuses the removal: the stack was started or changed since the export.
	CodeHandoverStarted = "handover-started"
)

var stationHandoverTexts = map[string]string{
	CodeNotFound:          "no such handover",
	CodeNoSuchStack:       "this host has no such stack",
	CodeInvalid:           "the arguments of the handover are not valid",
	CodeProposalLimit:     "this host holds too many proposals of the control station",
	CodeBusy:              "another handover of the stack is open on this host",
	CodeOtherEngine:       "a stack of a rootless engine is not removed by qhost; it stays stopped",
	CodeNotAllowed:        ErrNotAllowed().Message,
	CodeHandoverState:     "the state of the handover does not allow this",
	CodeHandoverImporting: "the import runs or its end is not known, so the handover cannot end here",
	CodeHandoverImported:  "the stack runs on this host, so the handover cannot end here",
	CodeHandoverOffset:    "the piece does not follow what this host has; ask for the state first",
	CodeHandoverChecksum:  "the archive has another checksum; send it from the start again",
	CodeHandoverSpace:     "this host does not take an archive of this size",
	CodeHandoverLimit:     "this host holds too many handovers of the control station",
	CodeHandoverReceipt:   "the receipt is not the one of this handover",
	CodeHandoverStarted:   "the stack was started or changed since the export, so it is not removed",
}

// StationHandoverText is the fixed text of a refusal with code for a control station; false for every other code.
func StationHandoverText(code string) (string, bool) {
	text, ok := stationHandoverTexts[code]
	return text, ok
}

// ErrHandover is the refusal with code and its text of StationHandoverText.
func ErrHandover(code string) *Error { return NewError(code, stationHandoverTexts[code]) }

var (
	handoverID        = regexp.MustCompile(`^m-[0-9a-f]{32}$`)
	handoverSum       = regexp.MustCompile(`^[0-9a-f]{64}$`)
	handoverRecipient = regexp.MustCompile(`^age1[02-9ac-hj-np-z]{58}$`)
)

// maxHandoverNameChars bounds the name a station has for the other host.
const maxHandoverNameChars = 100

// ValidHandoverID reports whether id has the form of the id of a handover.
func ValidHandoverID(id string) bool { return handoverID.MatchString(id) }

// ValidHandoverSum reports whether sum has the form of a SHA-256 checksum, of a receipt or of its hash.
func ValidHandoverSum(sum string) bool { return handoverSum.MatchString(sum) }

// ValidHandoverRecipient reports whether recipient has the form of an X25519 recipient of age.
func ValidHandoverRecipient(recipient string) bool { return handoverRecipient.MatchString(recipient) }

// ValidHandoverName reports whether name can be shown as the name of the other host.
func ValidHandoverName(name string) bool {
	return name != "" && stationText(name, maxHandoverNameChars) == name
}

func validHandoverSize(size int64) bool { return size > 0 && size <= HandoverMaxBytes }

// StationHandoverCall are the arguments of a question about handovers.
type StationHandoverCall interface {
	// Target names the engine asked and the handover, which is empty for StationHandoverOpenArgs.
	Target() (engine, id string)
	// Valid reports whether the arguments have the form they must have. It tells nothing of the host.
	Valid() bool
}

func (a StationHandoverOpenArgs) Target() (engine, id string)   { return a.Engine, "" }
func (a StationHandoverExportArgs) Target() (engine, id string) { return a.Engine, a.ID }
func (a StationHandoverArgs) Target() (engine, id string)       { return a.Engine, a.ID }
func (a StationHandoverReadArgs) Target() (engine, id string)   { return a.Engine, a.ID }
func (a StationHandoverRemoveArgs) Target() (engine, id string) { return a.Engine, a.ID }
func (a StationHandoverEndArgs) Target() (engine, id string)    { return a.Engine, a.ID }
func (a StationHandoverPiece) Target() (engine, id string)      { return a.Engine, a.ID }

func (a StationHandoverOpenArgs) Valid() bool {
	return ValidStationStackName(a.Stack) && ValidHandoverName(a.SourceName)
}

func (a StationHandoverExportArgs) Valid() bool {
	return ValidHandoverID(a.ID) && ValidStationStackName(a.Stack) && ValidHandoverRecipient(a.Recipient) && ValidHandoverName(a.TargetName)
}

func (a StationHandoverArgs) Valid() bool { return ValidHandoverID(a.ID) }

func (a StationHandoverReadArgs) Valid() bool {
	return ValidHandoverID(a.ID) && a.Offset >= 0 && a.Offset < HandoverMaxBytes
}

func (a StationHandoverRemoveArgs) Valid() bool {
	return ValidHandoverID(a.ID) && ValidHandoverSum(a.Receipt)
}

func (a StationHandoverEndArgs) Valid() bool {
	return ValidHandoverID(a.ID) && (a.Proof == "" || ValidHandoverSum(a.Proof))
}

func (a StationHandoverPiece) Valid() bool {
	return ValidHandoverID(a.ID) && ValidHandoverSum(a.SHA256) && validHandoverSize(a.Size) && a.Offset >= 0 && a.Offset < a.Size &&
		len(a.Data) > 0 && len(a.Data) <= HandoverPieceBytes && int64(len(a.Data)) <= a.Size-a.Offset && len(a.EndSeal) <= maxHandoverSealBytes
}

// DecodeStationHandover decodes the arguments of a question of StationHandoverQuestion strictly; false for anything else.
func DecodeStationHandover(question string, raw []byte) (StationHandoverCall, bool) {
	switch question {
	case StationHandoverOpenCommand:
		return decodeHandover[StationHandoverOpenArgs](raw)
	case StationHandoverExportCommand:
		return decodeHandover[StationHandoverExportArgs](raw)
	case StationHandoverReadCommand:
		return decodeHandover[StationHandoverReadArgs](raw)
	case StationHandoverWriteCommand:
		return decodeHandover[StationHandoverPiece](raw)
	case StationHandoverRemoveCommand:
		return decodeHandover[StationHandoverRemoveArgs](raw)
	case StationHandoverEndCommand:
		return decodeHandover[StationHandoverEndArgs](raw)
	case StationHandoverStatusCommand, StationHandoverImportCommand:
		return decodeHandover[StationHandoverArgs](raw)
	}
	return nil, false
}

func decodeHandover[T StationHandoverCall](raw []byte) (StationHandoverCall, bool) {
	var a T
	err := DecodeStrict(raw, &a)
	return a, err == nil
}

// Checked returns h as the answer of the deploy service of engine about the handover id, any when id is empty, with nothing
// but values of the form they must have; false when one it needs has another form. The answer of a rootless instance comes
// from its user, who is not trusted.
func (h StationHandover) Checked(engine, id string) (StationHandover, bool) {
	if !ValidHandoverID(h.ID) || id != "" && h.ID != id || !slices.Contains(handoverStates, h.State) || !ValidHandoverRecipient(h.Recipient) ||
		h.Expires.Year() < 2000 || !h.validArchive() || !h.validReceipt() || !h.validProof() {
		return StationHandover{}, false
	}
	h.Engine, h.Expires = engine, h.Expires.UTC()
	return h, true
}

func (h StationHandover) validArchive() bool {
	known := validHandoverSize(h.Size) && ValidHandoverSum(h.SHA256)
	return (known || h.Size == 0 && h.SHA256 == "") && h.Received >= 0 && h.Received <= h.Size
}

func (h StationHandover) validReceipt() bool {
	if h.State == HandoverImported {
		return ValidHandoverSum(h.Receipt)
	}
	return h.Receipt == ""
}

func (h StationHandover) validProof() bool {
	return h.EndProof == "" || HandoverOver(h.State) && ValidHandoverSum(h.EndProof)
}

// Checked returns p as the answer of the deploy service of engine to a, which nothing else may be.
func (p StationHandoverPiece) Checked(engine string, a StationHandoverReadArgs) (StationHandoverPiece, bool) {
	if !p.Valid() || p.ID != a.ID || p.Offset != a.Offset {
		return StationHandoverPiece{}, false
	}
	p.Engine = engine
	return p, true
}
