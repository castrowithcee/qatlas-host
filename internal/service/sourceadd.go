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
	if a.URL != "" && a.Stopped {
		return control.NewError(control.CodeInvalid, "only a folder without an address can be added with its stacks stopped")
	}
	return nil
}

// stoppedStacks are the stacks of the folder that get the stopped mark, none without a.Stopped. One that cannot be read
// is refused, since its name is not certain.
func stoppedStacks(a control.SourceAddArgs) ([]string, error) {
	if !a.Stopped {
		return nil, nil
	}
	list, err := stacks.Load(a.Path)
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
