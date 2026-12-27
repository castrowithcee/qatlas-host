package hostservice

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/heavy"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/breakinrun"
	"github.com/castrowithcee/qatlas-host/internal/host/filecheck"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/loginsession"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/host/securitystore"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/security/firewall"
)

var errSecurityOff = control.NewError(control.CodeInternal,
	"the security watch is off; see the log of the host service")

// startSecurity opens the security store and starts the watch, when cfg turns it on. A store that cannot be
// opened leaves the watch off with the reason in the log, and the service goes on. The returned function waits for
// the watch to end with ctx and closes the store.
func (s *server) startSecurity(ctx context.Context, cfg Config, now func() time.Time) func() {
	if !cfg.SecurityWatch && cfg.security == nil {
		return func() {}
	}
	store, err := securitystore.Open(filepath.Join(cfg.StateDir, securitystore.File))
	if err != nil {
		s.log.Error("the security store cannot be opened, the service goes on without the security watch", "error", err)
		return func() {}
	}
	hooks := securityHooks{Auth: s.helper.AuthEvents, Keys: s.helper.SSHKeys, Persistence: s.helper.Persistence, Programs: readProgramCheck, Files: readFileCheck, FilesOn: fileCheckOn, Admins: adminNames, Ports: listeningPorts,
		Assess: s.assessHost, Schedule: readSchedule(cfg.Schedule), Bans: s.readBans, Updates: readUpdates, Line: &heavy.Line{},
		WaysIn: s.helper.Admins, Sessions: func(ctx context.Context) ([]loginsession.Session, error) {
			return loginsession.List(ctx, loginsession.System)
		}, Reaction: readReaction, React: breakinrun.Client{}.React}
	if cfg.security != nil {
		hooks = *cfg.security
	}
	w := &securityWatch{store: store, knownPath: filepath.Join(cfg.Endpoint.Dir, breakinrun.KnownFile), hooks: hooks, now: now, log: s.log, proposals: s.proposals, recordOwn: func(action string, start time.Time) {
		s.record(auditlog.Fields{ClientUID: uint32(os.Getuid()), Action: action}, start, "")
	}, recordChange: func(f auditlog.Fields, start time.Time, code string) {
		f.ClientUID = uint32(os.Getuid())
		s.record(f, start, code)
	}}
	a := &securityAssessor{store: store, hooks: hooks, now: now, log: s.log, warned: map[string]bool{}}
	if s.notify != nil {
		w.submit, a.submit = s.notify.submit, s.notify.submit
	}
	s.security = w
	var wg sync.WaitGroup
	wg.Go(func() { w.run(ctx) })
	if hooks.Assess != nil {
		wg.Go(func() { a.run(ctx) })
	}
	return func() { wg.Wait(); _ = store.Close() }
}

func readProgramCheck(now time.Time) (programcheck.Report, bool, error) {
	return programcheck.Read(programcheck.ResultPath, now)
}

func readFileCheck(now time.Time) (filecheck.Report, bool, error) {
	return filecheck.Read(filecheck.ResultPath, now)
}

func fileCheckOn() bool { _, err := os.Stat(filecheck.ConfigPath); return err == nil }

// readSchedule returns the read of the schedule of the host from its files.
func readSchedule(p schedule.Paths) func() (schedule.Schedule, error) {
	return func() (schedule.Schedule, error) {
		s, _, err := schedule.Read(p)
		return s, err
	}
}

// adminNames lists the accounts in the administrator group, read without root.
func adminNames() ([]string, error) {
	users, err := hostadmin.NewHost(false).Users()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, u := range users {
		if u.Admin {
			names = append(names, u.Name)
		}
	}
	return names, nil
}

func listeningPorts() []securityPort {
	var out []securityPort
	for _, p := range firewall.Listening(os.DirFS("/")) {
		out = append(out, securityPort{Proto: p.Protocol, Address: p.Address, Port: p.Port})
	}
	return out
}

// securityCommands registers the commands of the watch with the add of the registry.
func (s *server) securityCommands(add func(name, action string, class control.Class, h control.Handler) error) error {
	return cmp.Or(
		add(control.HostSecurityCommand, auditlog.OperationSecurityRead, control.ClassRead, handler(s.securityRead)),
		add(control.HostSecurityKnownCommand, auditlog.OperationSecurityChange, control.ClassChange, handler(s.securityKnown)),
		add(control.HostSecurityClearCommand, auditlog.OperationSecurityChange, control.ClassChange, handler(s.securityClear)),
		add(control.HostSecurityAcceptCommand, auditlog.OperationSecurityChange, control.ClassChange, handler(s.securityAccept)))
}

// securityRead answers with the anomalies of the watch, newest first. It never asks the root helper.
func (s *server) securityRead(c *call) (any, error) {
	var a control.HostSecurityArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	if a.Limit < 0 || a.Limit > control.HostSecurityMaxLimit {
		return nil, badRequest()
	}
	if a.Limit == 0 {
		a.Limit = control.HostSecurityDefaultLimit
	}
	if s.security == nil {
		return nil, errSecurityOff
	}
	list, err := s.security.store.Recent(context.Background(), a.Limit)
	if err != nil {
		s.log.Error("the anomalies cannot be read", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	open, err := s.security.store.OpenSuspicions(context.Background())
	if err != nil {
		s.log.Error("the suspicions cannot be read", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	found, err := s.security.store.OpenTraceFindings(context.Background())
	if err != nil {
		s.log.Error("the findings cannot be read", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	programs, err := s.security.store.OpenProgramFindings(context.Background())
	if err != nil {
		s.log.Error("the findings cannot be read", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	res := control.HostSecurityResult{Anomalies: make([]control.HostAnomaly, 0, len(list)), ProgramCheck: s.security.programCheck()}
	res.FileCheck, res.FileGroups = s.security.fileCheck()
	res.Reaction = s.security.reactionSetting()
	for _, x := range programs {
		res.Programs = append(res.Programs, control.HostProgramFinding{ID: x.ID, Time: x.Time, Path: maskText(x.Path),
			Package: maskText(x.Target), Gone: x.Gone})
	}
	if res.Suspicions, err = s.suspicions(open); err != nil {
		return nil, err
	}
	for _, x := range found {
		res.Findings = append(res.Findings, control.HostTraceFinding{ID: x.ID, Time: x.Time, Kind: x.Kind, Path: maskText(x.Path),
			User: maskText(x.User), Target: maskText(x.Target), Gone: x.Gone})
	}
	for _, x := range list {
		res.Anomalies = append(res.Anomalies, control.HostAnomaly{ID: x.ID, Time: x.Time, Kind: x.Kind, User: maskText(x.User),
			Address: maskText(x.Address), Detail: maskText(x.Detail), Count: x.Count, Known: x.Known})
	}
	return res, nil
}

// suspicions are the open suspicions with the countermeasures that qhost proposed for each.
func (s *server) suspicions(open []securitystore.Suspicion) (out []control.HostSuspicion, err error) {
	if len(open) == 0 {
		return nil, nil
	}
	made, gaps, err := s.security.countermeasures()
	if err != nil {
		return nil, err
	}
	reacted, err := s.security.reactions(context.Background())
	if err != nil {
		s.log.Error("the reactions cannot be read", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	for _, x := range open {
		out = append(out, control.HostSuspicion{ID: x.ID, Time: x.Time, User: maskText(x.User), Address: maskText(x.Address), Failures: x.Failures,
			BannedBy: maskText(x.BannedBy), Reason: maskText(x.Reason()), Proposals: made[x.ID], Gaps: gaps[x.ID], Reactions: reacted[x.ID]})
	}
	return out, nil
}

// securityKnown marks a client address as a known origin. Only a request of the class change reaches it, so the
// access decision before it is the check for the administrator right; this is the only writer of the list.
func (s *server) securityKnown(c *call) (any, error) {
	var a control.HostSecurityKnownArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	key, ok := breakin.OriginKey(a.Address)
	if !ok {
		return nil, control.NewError(control.CodeInvalid, "the address is not an IP address")
	}
	if s.security == nil {
		return nil, errSecurityOff
	}
	changed, err := s.security.store.MarkKnown(context.Background(), key, s.now())
	if err != nil {
		s.log.Error("the origin cannot be marked as known", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	s.security.shareKnown(context.Background())
	return control.HostSecurityKnownResult{Address: key, Changed: changed}, nil
}

// securityClear closes an open suspicion with the reason of the administrator, root only as securityKnown.
func (s *server) securityClear(c *call) (any, error) {
	var a control.HostSecurityClearArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(a.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > control.HostSecurityMaxReasonChars || strings.IndexFunc(reason, unicode.IsControl) >= 0 {
		return nil, control.NewError(control.CodeInvalid, "the reason is one line of 1 to "+
			strconv.Itoa(control.HostSecurityMaxReasonChars)+" printable characters")
	}
	if s.security == nil {
		return nil, errSecurityOff
	}
	switch err := s.security.store.ClearSuspicion(context.Background(), a.ID, reason, s.now()); {
	case errors.Is(err, securitystore.ErrNoSuspicion):
		return nil, control.NewError(control.CodeInvalid, err.Error())
	case err != nil:
		s.log.Error("the suspicion cannot be cleared", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	s.security.retireOf(a.ID)
	return control.HostSecurityClearResult{ID: a.ID}, nil
}

// securityAccept marks an open finding as known, root only as securityKnown.
func (s *server) securityAccept(c *call) (any, error) {
	var a control.HostSecurityAcceptArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	if s.security == nil {
		return nil, errSecurityOff
	}
	switch err := s.security.store.AcceptTrace(context.Background(), a.ID, s.now()); {
	case errors.Is(err, securitystore.ErrNoTraceFinding):
		return nil, control.NewError(control.CodeInvalid, err.Error())
	case err != nil:
		s.log.Error("the finding cannot be marked as known", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	return control.HostSecurityAcceptResult{ID: a.ID}, nil
}

// storageInfo is the entry of the store in the storage overview.
func (w *securityWatch) storageInfo(ctx context.Context) (control.StorageInfo, error) {
	size, err := w.store.Size()
	if err != nil {
		return control.StorageInfo{}, err
	}
	info := control.StorageInfo{Key: storeSecurity, Name: "Security anomalies, findings and known origins", SizeBytes: size,
		Retention: control.StorageRetention{Seconds: int64(securitystore.Retention / time.Second),
			Detail: "anomalies, cleared suspicions, fixed findings and the score history; failed logins for 25 hours; open suspicions, known origins, administrators, keys, ports, programs that run by themselves and open findings, also of changed program files, are kept"}}
	if t, ok, err := w.store.Oldest(ctx); err != nil {
		return info, err
	} else if ok {
		info.Oldest = &t
	}
	return info, nil
}
