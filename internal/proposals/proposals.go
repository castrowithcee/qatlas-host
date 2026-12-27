// Package proposals keeps proposals of changes below the state directory of a service: one private file each,
// replaced atomically, with their lifecycle from open to applied. It knows no kind of proposal. The service
// that owns a store hands it the normalization of its kinds and registers the commands at its own channel.
package proposals

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-kit/approval"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	dirName = "proposals"
	// fingerprintLabel separates the fingerprints of proposals from every other hash of the same bytes.
	fingerprintLabel = "qhost/proposal/v1"
	// maxStored bounds the files of the store, so a stream of submissions and withdrawals cannot fill the
	// disk. Closed proposals are dropped after keep.
	maxStored = 500
	keep      = 2 * control.ProposalLifetime
	// maxTextChars bounds the text of a reason or a failure that is shown to others.
	maxTextChars = 300
	// recordSchema is the format number of a proposal file. Format 2 adds the reason of a proposal and lets a
	// stack-settings proposal name only the sections it changes, format 3 adds the control station that submitted a
	// proposal, format 4 adds the outcome of the run of a profile, format 5 the rest of a profile that an order assigned,
	// format 6 the origin of a proposal of qhost itself. Only a record with one is written as 4 to 6, so every other one
	// stays readable for a program of format 3.
	recordSchema = 6
)

// prefixRe is the form of an id prefix: lower-case letters and a dash.
var prefixRe = regexp.MustCompile(`^[a-z]+-$`)

// Normalizer checks the content of one kind of proposal and returns it in its canonical form, the one the
// fingerprint covers. It refuses an unknown kind and never runs, evaluates or expands the content. The context
// carries the peer of the submission (control.PeerUID) for a kind whose content is about the submitter.
type Normalizer func(ctx context.Context, kind string, content json.RawMessage) (any, *control.Error)

// record is the file of one proposal. Content is the normalized content of its kind, the one the fingerprint
// covers.
type record struct {
	Schema        int             `json:"schema"`
	ID            string          `json:"id"`
	Kind          string          `json:"kind"`
	Content       json.RawMessage `json:"content"`
	Reason        string          `json:"reason,omitempty"`
	Fingerprint   string          `json:"fingerprint"`
	SubmitterUID  uint32          `json:"submitter_uid"`
	SubmitterName string          `json:"submitter_name"`
	// Station is the id of the control station that submitted the proposal, StationEnded that its coupling ended.
	Station      string `json:"station,omitempty"`
	StationEnded bool   `json:"station_ended,omitempty"`
	// Origin and Suspicion are those of control.ProposalInfo.
	Origin    string    `json:"origin,omitempty"`
	Suspicion int64     `json:"suspicion,omitempty"`
	Submitted time.Time `json:"submitted"`
	State     string    `json:"state"`
	// Decided is when the approval was accepted or the proposal was rejected; Message is the reason or failure.
	Decided time.Time `json:"decided,omitzero"`
	Message string    `json:"message,omitempty"`
	// Outcome is what the run of an applied ProposalKindStationProfile reported.
	Outcome *control.ProposalProfileOutcome `json:"outcome,omitempty"`
}

// Store keeps the proposals of one service. It never touches what a proposal names.
type Store struct {
	dir       string
	passwd    string
	now       func() time.Time
	log       *slog.Logger
	normalize Normalizer
	// prefix starts every id of the store; idRe is the form of its ids.
	prefix string
	idRe   *regexp.Regexp
	// onSubmitted, if set, is told of every proposal the store kept.
	onSubmitted func(Submission)
	mu          sync.Mutex
}

// Option changes a store from its defaults.
type Option func(*Store)

// IDPrefix makes the ids of the store start with prefix instead of control.DeployProposalIDPrefix, so the ids of
// two stores never collide and an id names its store. A prefix that is not lower-case letters and a dash is a
// programming error and panics.
func IDPrefix(prefix string) Option {
	if !prefixRe.MatchString(prefix) {
		panic(fmt.Sprintf("proposals: invalid id prefix %q", prefix))
	}
	return func(s *Store) { s.prefix = prefix }
}

// New returns the store below stateDir. passwd is the file that names the submitters; a nil now means the
// system clock.
func New(stateDir, passwd string, now func() time.Time, log *slog.Logger, normalize Normalizer, opts ...Option) *Store {
	if now == nil {
		now = time.Now
	}
	s := &Store{dir: filepath.Join(stateDir, dirName), passwd: passwd, now: now, log: log, normalize: normalize,
		prefix: control.DeployProposalIDPrefix}
	for _, o := range opts {
		o(s)
	}
	s.idRe = regexp.MustCompile(`^` + regexp.QuoteMeta(s.prefix) + `[0-9a-f]{16}$`)
	return s
}

// Commands returns the commands of the store with the access each needs, by command name.
func (s *Store) Commands() map[string]control.Command {
	return map[string]control.Command{
		control.ProposalSubmitCommand:   {Class: control.ClassPropose, Scope: control.ScopeDeploy, Handle: s.Submit},
		control.ProposalWithdrawCommand: {Class: control.ClassPropose, Scope: control.ScopeDeploy, Handle: s.Withdraw},
		control.ProposalApproveCommand:  {Class: control.ClassChange, Scope: control.ScopeDeploy, Handle: s.Approve},
		control.ProposalRejectCommand:   {Class: control.ClassChange, Scope: control.ScopeDeploy, Handle: s.Reject},
		control.ProposalResultCommand:   {Class: control.ClassChange, Scope: control.ScopeDeploy, Handle: s.Result},
		control.ProposalListCommand:     {Class: control.ClassRead, Scope: control.ScopeDeploy, Handle: s.List},
		control.ProposalShowCommand:     {Class: control.ClassRead, Scope: control.ScopeDeploy, Handle: s.Show},
	}
}

// Register adds the commands of the store to r.
func (s *Store) Register(r *control.Registry) error {
	for name, c := range s.Commands() {
		if err := r.Register(name, c); err != nil {
			return err
		}
	}
	return nil
}

// Invalid is the answer for content that does not pass the check of its kind.
func Invalid(format string, a ...any) *control.Error {
	return control.NewError(control.CodeInvalid, fmt.Sprintf(format, a...))
}

// DecodeStrict decodes one JSON value and refuses a field the target does not name and trailing data.
func DecodeStrict(raw json.RawMessage, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

// Printable shortens s and replaces what a terminal could interpret, so text of others can be shown and
// logged safely.
func Printable(s string) string { return printable(s, maxTextChars) }

// printable is Printable with a limit of limit characters.
func printable(s string, limit int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n == limit {
			b.WriteString("...")
			break
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
		n++
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// decodeArgs reads the arguments strictly and answers with a fixed text, so a malformed request never echoes
// what it carried.
func decodeArgs(raw json.RawMessage, into any) error {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return control.NewError(control.CodeBadRequest, "the arguments are not valid")
	}
	return nil
}

// Submit normalizes and stores a proposal of the peer. The size is checked before anything is decoded, and at
// most control.ProposalMaxOpen proposals of one submitter may be open.
func (s *Store) Submit(ctx context.Context, raw json.RawMessage) (any, error) {
	uid, ok := control.PeerUID(ctx)
	if !ok {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	// The size is checked before anything is decoded.
	if len(raw) > control.ProposalMaxBytes {
		return nil, control.NewError(control.CodeTooLarge, "a proposal may hold at most 64 KiB")
	}
	var a control.ProposalSubmitArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	rec, err := s.SubmitAs(ctx, Submitter{UID: uid}, a)
	if err != nil {
		return nil, err
	}
	return rec.ProposalInfo, nil
}

// newRecord checks and normalizes a submission and returns the record to store, without an id. The reason is
// cut and cleaned like every text of others. The fingerprint covers it, the control station and the origin only when they
// are set.
func (s *Store) newRecord(ctx context.Context, by Submitter, a control.ProposalSubmitArgs) (record, error) {
	if utf8.RuneCountInString(a.Reason) > control.ProposalMaxReasonChars {
		return record{}, Invalid("the reason may hold at most %d characters", control.ProposalMaxReasonChars)
	}
	reason := printable(a.Reason, control.ProposalMaxReasonChars)
	content, cerr := s.normalize(ctx, a.Kind, a.Content)
	if cerr != nil {
		return record{}, cerr
	}
	data, err := json.Marshal(content)
	if err != nil {
		return record{}, err
	}
	rec := record{Kind: a.Kind, Content: data, Reason: reason, SubmitterUID: by.UID, SubmitterName: s.userName(by.UID),
		Station: by.Station, Submitted: s.now().UTC().Truncate(time.Second), State: control.ProposalOpen}
	if by.Qhost {
		rec.SubmitterName, rec.Origin, rec.Suspicion = control.ProposalQhostName, control.ProposalOriginQhost, by.Suspicion
	}
	rec.Fingerprint, err = fingerprint(rec.Kind, data, reason, rec.Station, rec.Origin, rec.Suspicion)
	return rec, err
}

// fingerprint covers what a person decides about.
func fingerprint(kind string, content json.RawMessage, reason, station, origin string, suspicion int64) (string, error) {
	return approval.Fingerprint(fingerprintLabel, struct {
		Kind      string          `json:"kind"`
		Content   json.RawMessage `json:"content"`
		Reason    string          `json:"reason,omitempty"`
		Station   string          `json:"station,omitempty"`
		Origin    string          `json:"origin,omitempty"`
		Suspicion int64           `json:"suspicion,omitempty"`
	}{kind, content, reason, station, origin, suspicion})
}

// Bound reports whether the fingerprint of p is that of the very content, reason, control station and origin p shows. A reader
// that checks it need not trust the service that a later read of the same fingerprint holds the same change.
func Bound(p control.ProposalShowResult) bool {
	fp, err := fingerprint(p.Kind, p.Content, p.Reason, p.Station, p.Origin, p.Suspicion)
	return err == nil && fp == p.Fingerprint
}

// List answers every proposal, the newest first.
func (s *Store) List(_ context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, bad, err := s.load()
	if err != nil {
		return nil, s.internal("read the proposals", err)
	}
	sortNewest(all)
	res := control.ProposalListResult{Proposals: make([]control.ProposalInfo, 0, len(all)), Unreadable: bad}
	for _, r := range all {
		res.Proposals = append(res.Proposals, s.info(r))
	}
	return res, nil
}

// Show answers one proposal with its normalized content.
func (s *Store) Show(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.ProposalIDArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(a.ID)
	if err != nil {
		return nil, err
	}
	return control.ProposalShowResult{ProposalInfo: s.info(rec), Content: rec.Content}, nil
}

// Withdraw closes an open proposal at the request of its submitter or root.
func (s *Store) Withdraw(ctx context.Context, raw json.RawMessage) (any, error) {
	uid, ok := control.PeerUID(ctx)
	if !ok {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	var a control.ProposalIDArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(a.ID)
	if err != nil {
		return nil, err
	}
	if uid != 0 && !(Submitter{UID: uid}).owns(rec) {
		return nil, control.NewError(control.CodeNotSubmitter, "only the submitter or root may withdraw a proposal; root can run 'qhost proposal withdraw' or 'qhost proposal reject'")
	}
	if err := s.transition(rec, control.ProposalWithdrawn); err != nil {
		return nil, err
	}
	rec.State = control.ProposalWithdrawn
	return s.info(rec), nil
}

// Approve accepts the approval of an open proposal whose fingerprint is the one the person was shown. It
// runs before anything is applied: from here on the proposal can be neither withdrawn, rejected nor approved
// again, and it waits for its result. After ProposalApprovalWindow without a result it counts as failed.
func (s *Store) Approve(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.ProposalApproveArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(a.ID)
	if err != nil {
		return nil, err
	}
	if st := s.stateOf(rec); st != control.ProposalOpen {
		return nil, control.NewError(control.CodeInvalid, fmt.Sprintf("the proposal is %s, not open", st))
	}
	if a.Fingerprint != rec.Fingerprint {
		return nil, control.NewError(control.CodeProposalChanged, "the proposal is not the one that was shown")
	}
	rec.State, rec.Decided = control.ProposalApproving, s.now().UTC().Truncate(time.Second)
	if err := s.save(rec); err != nil {
		return nil, s.internal("store the proposal", err)
	}
	return s.info(rec), nil
}

// Reject closes an open proposal as rejected with an optional reason the submitter can read.
func (s *Store) Reject(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.ProposalRejectArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(a.ID)
	if err != nil {
		return nil, err
	}
	if st := s.stateOf(rec); st != control.ProposalOpen {
		return nil, control.NewError(control.CodeInvalid, fmt.Sprintf("the proposal is %s, not open", st))
	}
	rec.State, rec.Decided, rec.Message = control.ProposalRejected, s.now().UTC().Truncate(time.Second), Printable(a.Reason)
	if err := s.save(rec); err != nil {
		return nil, s.internal("store the proposal", err)
	}
	return s.info(rec), nil
}

// Result records the outcome of an approved proposal. It also takes a result that arrives after the window
// ran out, because the outcome that happened is the truth.
func (s *Store) Result(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.ProposalResultArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.find(a.ID)
	if err != nil {
		return nil, err
	}
	if err := takesResult(rec, a); err != nil {
		return nil, err
	}
	if a.Fingerprint != rec.Fingerprint {
		return nil, control.NewError(control.CodeProposalChanged, "the proposal is not the one that was approved")
	}
	switch {
	case a.Applied:
		rec.State, rec.Message, rec.Outcome = control.ProposalApplied, "", a.Profile
	case a.Moot:
		rec.State, rec.Message = control.ProposalWithdrawn, Printable(a.Message)
	case a.Retry:
		// A refusal that may pass later: the proposal is open again, with the reason as its note.
		rec.State, rec.Decided, rec.Message = control.ProposalOpen, time.Time{}, Printable(a.Message)
	default:
		rec.State, rec.Message = control.ProposalFailed, Printable(a.Message)
		if rec.Message == "" {
			rec.Message = "the change failed"
		}
	}
	if err := s.save(rec); err != nil {
		return nil, s.internal("store the proposal", err)
	}
	return s.info(rec), nil
}

// takesResult refuses a report that rec does not take in its state.
func takesResult(rec record, a control.ProposalResultArgs) error {
	if a.Profile != nil && (rec.Kind != control.ProposalKindStationProfile || !a.Applied || !a.Profile.Plausible()) {
		return Invalid("the outcome of the run is not plausible")
	}
	// The numbers of a run may follow the report that the profile was applied.
	late := a.Profile != nil && rec.State == control.ProposalApplied && rec.Outcome == nil
	if rec.State != control.ProposalApproving && !late {
		return control.NewError(control.CodeInvalid, fmt.Sprintf("the proposal is %s, not being approved", rec.State))
	}
	return nil
}

func (s *Store) transition(rec record, to string) error {
	if st := s.stateOf(rec); st != control.ProposalOpen {
		return control.NewError(control.CodeInvalid, fmt.Sprintf("the proposal is %s, not open", st))
	}
	rec.State = to
	if err := s.save(rec); err != nil {
		return s.internal("store the proposal", err)
	}
	return nil
}

// stateOf is the state shown for a record: an open proposal past its lifetime is expired, whatever the clock
// said when it was stored.
func (s *Store) stateOf(r record) string {
	switch {
	case r.State == control.ProposalOpen && !s.now().Before(r.Submitted.Add(control.ProposalLifetime)):
		return control.ProposalExpired
	case r.State == control.ProposalApproving && !s.now().Before(r.Decided.Add(control.ProposalApprovalWindow)):
		return control.ProposalFailed
	}
	return r.State
}

func (s *Store) info(r record) control.ProposalInfo {
	st, msg := s.stateOf(r), Printable(r.Message)
	if st == control.ProposalFailed && r.State == control.ProposalApproving {
		msg = "the approval did not finish"
	}
	return control.ProposalInfo{ID: r.ID, Kind: r.Kind, State: st, Fingerprint: r.Fingerprint,
		SubmitterUID: r.SubmitterUID, SubmitterName: Printable(r.SubmitterName), Station: r.Station, Origin: r.Origin, Suspicion: r.Suspicion, Submitted: r.Submitted,
		Expires: r.Submitted.Add(control.ProposalLifetime), Reason: printable(r.Reason, control.ProposalMaxReasonChars), Message: msg}
}

func (s *Store) internal(what string, err error) error {
	s.log.Error("proposals: "+what, "error", err)
	return control.NewError(control.CodeInternal, "internal error")
}
