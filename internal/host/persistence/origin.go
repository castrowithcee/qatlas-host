package persistence

import (
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// origin fills in what brought the trace: owners are the packages of the files, packages is when packages last changed
// and changeAt names the change of qhost that ran at a moment.
func (f *found) origin(owners map[string]pkgmgr.FileOwner, packages time.Time, changeAt func(time.Time, bool) string) {
	if f.Kind == KindRootAccount {
		return
	}
	owner, owned := owners[f.file]
	switch {
	case !owned:
	case !owner.Generated:
		f.ofPackage(owner, owners[f.path])
	case f.file == f.path && !f.written.After(packages):
		// Whatever writes the file after the last run of the package manager is not a package.
		f.Generated = owner.Package
	}
	if f.Kind != KindPreload && Explain(f.Trace) == Unexplained {
		f.Change = changeAt(f.written, f.ofUser)
	}
}

// ofPackage notes the package of the file that runs; at is that of the path itself, which differs for a link.
func (f *found) ofPackage(owner, at pkgmgr.FileOwner) {
	link := f.Kind == KindCron && f.file != f.path
	if link && (at.Package == "" || at.Generated) {
		return // a link of someone else to a program of a package is a cron job of someone else
	}
	f.Package, f.Content = owner.Package, f.compare(owner)
	if link && at.MD5+at.SHA256 != "" {
		f.Content = ContentChanged // the package brought a file here, not a link
	}
}

// compare holds the file against the checksum of its package. A file that could not be read counts as changed.
func (f *found) compare(o pkgmgr.FileOwner) string {
	have, want := f.sha256, o.SHA256
	if want == "" {
		have, want = f.md5, o.MD5
	}
	switch {
	case want == "":
		return ""
	case have == want:
		return ContentSame
	}
	return ContentChanged
}
