package service

import (
	"context"
	"fmt"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
)

// missingVerdict is the verdict for a folder that is missing or empty: a clone with an address, an empty local
// source without one.
func missingVerdict(url string) verdict {
	if url == "" {
		return verdict{kase: control.SourceCaseEmpty}
	}
	return verdict{kase: control.SourceCaseClone, url: url}
}

// refuseAdd is the refusal of source.add for a case that is not bound by it.
func refuseAdd(v verdict) error {
	switch v.kase {
	case control.SourceCaseReject:
		return control.NewError(control.CodeInvalid, fmt.Sprintf("%s. %s", v.reason, v.fix))
	case control.SourceCaseClone:
		return control.NewError(control.CodeInvalid,
			"the folder is missing or empty and an address was given; clone the repository into it with 'qhost repo set'")
	}
	return control.NewError(control.CodeInvalid,
		"the folder is a clone with a remote, which runs against that remote; bind it with 'qhost repo set'")
}

// addEmpty starts a repository in an empty folder, with one commit over an empty tree and no remote, and binds
// it as a local source. The folder exists already: the client creates it, because the service never creates
// folders or changes permissions. The caller holds setMu.
func (s *inspectService) addEmpty(ctx context.Context, a control.SourceAddArgs, access *control.SourceAccess) (any, error) {
	if _, err := os.Lstat(a.Path); err != nil {
		return nil, control.NewError(control.CodeInvalid, "the folder does not exist; create it first, 'sudo qhost source add' does that")
	}
	if !access.ServiceCanWrite {
		return nil, control.NewError(control.CodeInvalid, fmt.Sprintf("the service cannot write the folder; %s", sourceAddFix))
	}
	// Fail before .git exists when the folder cannot be bound.
	conf, _, err := s.repo.set.load()
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.set.newSourceConfig(conf, "", a.Path); err != nil {
		return nil, err
	}
	if _, err := gitrepo.InitEmpty(ctx, gitrepo.Config{Local: true}, a.Path); err != nil {
		return nil, control.NewError(control.CodeInvalid, fmt.Sprintf("the repository could not be started: %s", printable(err.Error())))
	}
	id, head, err := s.bindLocal(ctx, a.Path)
	if err != nil {
		return nil, err
	}
	return control.SourceAddResult{ID: id, Path: a.Path, Kind: control.SourceKindLocal, Head: head}, nil
}
