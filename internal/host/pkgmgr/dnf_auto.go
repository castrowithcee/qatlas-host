package pkgmgr

import "context"

// AutoSpec is empty: automatic updates through dnf-automatic are not supported yet.
func (dnf) AutoSpec() AutoSpec { return AutoSpec{} }

func (dnf) AutoUpdates(context.Context, Env) (AutoUpdates, error) { return AutoUpdates{}, ErrNoAuto }
