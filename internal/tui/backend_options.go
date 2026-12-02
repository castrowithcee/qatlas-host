package tui

import "github.com/castrowithcee/qatlas-host/internal/diagnose"

// WithDoctor sets the run of the doctor whose report a diagnostic package holds.
func (b *ChannelBackend) WithDoctor(d diagnose.DoctorRun) *ChannelBackend {
	b.doctor = d
	return b
}

// WithVersion sets the version of qhost that a diagnostic package states.
func (b *ChannelBackend) WithVersion(v string) *ChannelBackend {
	b.version = v
	return b
}
