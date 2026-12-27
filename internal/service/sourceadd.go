package service

import (
	"errors"
	"slices"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// add stores a further source and starts its engine. The stacks of stopped carry the stopped mark before the source is
// stored, so no engine ever runs without it, also after a restart.
func (s *sourceSet) add(c sourceConfig, conf sourcesConfig, rev configfile.Revision, stopped []string) (*source, error) {
	src, err := s.newSource(c)
	if err != nil {
		return nil, err
	}
	if len(stopped) > 0 {
		if err := src.eng.MarkStopped(stopped, true); err != nil {
			return nil, errors.New("the engine state of the source cannot be written")
		}
	}
	// Who binds the folder confirmed the stacks it holds now, whatever the limits say.
	if list, err := stacks.Load(c.Path); err == nil {
		if err := src.eng.Confirm(list...); err != nil {
			return nil, errors.New("the engine state of the source cannot be written")
		}
	}
	conf.Sources = append(slices.Clone(conf.Sources), c)
	if _, err := s.store.SaveIfUnchanged(conf, rev); err != nil {
		err = errors.New("the source configuration cannot be written")
		if len(stopped) > 0 {
			err = errors.Join(err, src.eng.MarkStopped(stopped, false))
		}
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, src)
	if s.ctx != nil && !s.closed {
		s.start(src)
	}
	return src, nil
}

// checkAddArgs refuses arguments of source.add that do not go together.
func checkAddArgs(a control.SourceAddArgs) error {
	if a.URL == "" && (a.Fingerprint != "" || a.ExpectState != "" || a.ExpectCommit != "") {
		return control.NewError(control.CodeInvalid, "a host key and an expected state need the address of the repository")
	}
	return nil
}

// stoppedStacks are the stacks of the folder that get the stopped mark, none without stopped. One that cannot be read
// is refused, since its name is not certain.
func stoppedStacks(dir string, stopped bool) ([]string, error) {
	if !stopped {
		return nil, nil
	}
	list, err := stacks.Load(dir)
	if err != nil {
		return nil, control.NewError(control.CodeUnreadable, "the stacks of the folder cannot be read, so they cannot be added stopped: "+printable(err.Error()))
	}
	names := make([]string, 0, len(list))
	for _, st := range list {
		if st.Err != nil {
			return nil, control.NewError(control.CodeUnreadable, "a stack of the folder cannot be read, so it cannot be added stopped: "+printable(st.Err.Error()))
		}
		names = append(names, st.Name)
	}
	return names, nil
}

// bind stores the source, with its stacks stopped when a asks for it, and wakes one that is bound already.
func (s *repoService) bind(existing *source, src sourceConfig, conf sourcesConfig, rev configfile.Revision, a control.RepoSetArgs) error {
	if existing != nil {
		existing.eng.Wake()
		return nil
	}
	stopped, err := stoppedStacks(a.Dir, a.Stopped)
	if err == nil {
		_, err = s.set.add(src, conf, rev, stopped)
	}
	return err
}

// addConfirmed stores the source of the folder that a confirmed, with its stacks stopped when a asks for it.
func (s *sourceSet) addConfirmed(c sourceConfig, a control.SourceAddArgs) error {
	stopped, err := stoppedStacks(a.Path, a.Stopped)
	if err != nil {
		return err
	}
	conf, rev, err := s.load()
	if err == nil {
		_, err = s.add(c, conf, rev, stopped)
	}
	return err
}

// confirmedAdd refuses, before anything is made, a folder that no longer holds the confirmed files, and one whose stacks
// cannot be bound stopped.
func confirmedAdd(a control.SourceAddArgs, plan *filePlan, access *control.SourceAccess) error {
	if err := confirmedFiles(a.Files, plan, access); err != nil {
		return err
	}
	_, err := stoppedStacks(a.Path, a.Stopped)
	return err
}
