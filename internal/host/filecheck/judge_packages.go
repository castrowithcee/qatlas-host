package filecheck

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// What the scripts of packages and the triggers of the package manager do is in no list of files. Each rule here names a
// source that proves it, or the narrowest set of files and times.

var (
	// broughtSuffixes mark a configuration file of the package that was put beside the one of the administrator, keptSuffixes
	// the one of the administrator that made room for that of the package.
	broughtSuffixes = []string{".dpkg-dist", ".dpkg-new", ".ucf-dist", ".rpmnew"}
	keptSuffixes    = []string{".dpkg-old", ".dpkg-bak", ".ucf-old", ".rpmsave", ".rpmorig"}
)

// leftover explains both sides of a configuration file that packages replaced or left alone, and one that ucf keeps, by
// their content.
func (j *judge) leftover(ctx context.Context, c *change, now Now) bool {
	if c.kind == Deleted || !c.asSeen(now) || now.Mode&unix.S_IFMT != unix.S_IFREG || !j.safeRights(c, now, nil) {
		return false
	}
	for _, s := range broughtSuffixes {
		if base, ok := strings.CutSuffix(c.path, s); ok {
			return j.hasContent(ctx, c, j.in.Files[j.in.Canon(base)].FileOwner) || j.ofUcf(ctx, c, base)
		}
	}
	for _, s := range keptSuffixes {
		if base, ok := strings.CutSuffix(c.path, s); ok {
			of := j.byPath[base]
			return of != nil && of.was.sha256 != "" && of.was.sha256 == c.is.sha256
		}
	}
	return j.ofUcf(ctx, c, c.path)
}

// ucfHashes holds lines "checksum  path" of the configuration files that packages of Debian bring through ucf, each with
// the content of the package; ucfPackages lines "package path".
const (
	ucfHashes   = "/var/lib/ucf/hashfile"
	ucfPackages = "/var/lib/ucf/registry"
)

func (j *judge) ofUcf(ctx context.Context, c *change, base string) bool {
	if !strings.HasPrefix(base, "/etc/") {
		return false
	}
	sum := ucfField(j.host, ucfHashes, func(f []string) (string, bool) { return f[0], f[1] == base })
	pkg := ucfField(j.host, ucfPackages, func(f []string) (string, bool) { return f[0], f[1] == base })
	return sum != "" && slices.ContainsFunc(j.movedPackages(), func(p string) bool {
		name, _, _ := strings.Cut(packageName(p), ":")
		return name == pkg
	}) && j.hasContent(ctx, c, pkgmgr.FileOwner{MD5: sum})
}

func ucfField(h Host, file string, pick func(f []string) (string, bool)) string {
	data, _ := h.small(file, "")
	for line := range strings.Lines(string(data)) {
		if f := strings.Fields(line); len(f) == 2 {
			if v, ok := pick(f); ok {
				return v
			}
		}
	}
	return ""
}

// movedPackages are the packages with their versions that were installed since.
func (j *judge) movedPackages() []string {
	var out []string
	before := j.known.Packages[:j.known.Installed]
	for p := range j.in.Times {
		if _, ok := slices.BinarySearch(before, p); !ok {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

var (
	alternatives = "/etc/alternatives/"
	systemdLinks = regexp.MustCompile(`^/etc/systemd/(?:system|user)/`)
	// alternativeUsers are where a name of the alternatives lies.
	alternativeUsers = regexp.MustCompile(`^/usr/(?:s?bin|share|lib(?:64|exec)?)/`)
)

// link explains the links that installation scripts make in /etc: the alternatives and what turns a service or a part of a
// configuration on. A new one has to lead to a file of a package that came or changed since, a deleted one must have led to
// a file that went.
func (j *judge) link(_ context.Context, c *change, now Now) bool {
	e := c.is
	if c.kind == Deleted {
		e = c.was
	}
	if e.mode&unix.S_IFMT != unix.S_IFLNK || c.kind != Deleted && !c.asSeen(now) {
		return false
	}
	to := follow(c.path, e.link)
	switch {
	case strings.HasPrefix(c.path, "/etc/"):
	case alternativeUsers.MatchString(c.path) && strings.HasPrefix(to, alternatives):
	default:
		return false
	}
	if c.kind == Deleted {
		return j.left(c.path, c.was.link)
	}
	if to == "/dev/null" && systemdLinks.MatchString(c.path) {
		// A package that was removed but left its configuration has its services masked.
		return j.gone("/usr/lib/systemd/system/" + path.Base(c.path))
	}
	end := j.in.Canon(j.end(c.path, e.link))
	_, owned := j.in.Files[end]
	return owned && (j.moved(end) || c.kind == Changed && j.left(c.path, c.was.link))
}

// left reports whether the link led to a file of a package that is gone, or to a name of the alternatives that is. That the
// package is new is not enough: a service can also be turned off by hand after its update.
func (j *judge) left(p, link string) bool {
	to := j.in.Canon(follow(p, link))
	if j.gone(to) {
		return true
	}
	of := j.byPath[to]
	return strings.HasPrefix(to, alternatives) && of != nil && of.kind == Deleted && j.left(of.path, of.was.link)
}

// end follows a chain of links to what is none, whether it exists or not.
func (j *judge) end(p, link string) string {
	for range 8 {
		p = follow(p, link)
		now, err := j.host.now(p)
		if err != nil || now.Link == "" {
			return p
		}
		link = now.Link
	}
	return p
}

// generatedFiles are what the tools of the distribution build from the files of packages after an update. No source tells
// their content, so they count only with the time: they were written while packages were installed and not touched since.
// Someone who changes one of these in just those minutes is not noticed.
var generatedFiles = regexp.MustCompile(`^(?:` + strings.Join([]string{
	// The kernel: the image for the boot, the entries of the boot menu, the indexes of the modules and modules built here.
	`/boot/(?:initrd\.img|initramfs|symvers)-[^/]+`, `/boot/(?:initrd\.img|vmlinuz)(?:\.old)?`,
	`/boot/grub2?/(?:grub\.cfg|(?:[a-z0-9_]+-(?:pc|efi)|fonts|locale)/[^/]+)`, `/boot/loader/entries/[^/]+\.conf`,
	`/boot/efi/EFI/[^/]+/[^/]+`,
	`/usr/lib/modules/[^/]+/(?:modules\.[a-z.]+|(?:updates/dkms|extra|weak-updates)/.+)`,
	// The certificates that programs trust, built from the package ca-certificates.
	`/etc/ssl/certs/.+`, `/etc/ca-certificates\.conf`, `/etc/pki/ca-trust/extracted/.+`,
	// The rules of SELinux and the policies for encryption of the RHEL family.
	`/etc/selinux/[a-z]+/.+`, `/etc/crypto-policies/(?:back-ends|state)/[^/]+`,
	// Indexes and caches.
	`/(?:etc|usr/lib)/udev/hwdb\.bin`, `/usr/lib(?:64)?/(?:.+/)?(?:giomodule\.cache|loaders\.cache|gconv-modules\.cache|locale-archive)`,
	`/usr/lib/locale/.+`, `/usr/share/info/dir`, `/usr/share/mime/.+`, `/usr/share/applications/mimeinfo\.cache`,
	`/usr/share/glib-2\.0/schemas/gschemas\.compiled`, `/usr/share/icons/[^/]+/icon-theme\.cache`, `/usr/share/vim/[^/]+/doc/tags`,
	`/etc/mailcap`, `/etc/shells`,
}, "|") + `)$`)

// hostKeys are made when the SSH server is installed.
var hostKeys = regexp.MustCompile(`^/etc/(?:ssh/ssh_host_[a-z0-9]+_key(?:\.pub)?|machine-id)$`)

func (j *judge) generated(_ context.Context, c *change, now Now) bool {
	if !generatedFiles.MatchString(c.path) && (c.kind != New || !hostKeys.MatchString(c.path)) {
		return false
	}
	if c.kind == Deleted {
		return len(j.spans) > 0
	}
	return c.asSeen(now) && j.safeRights(c, now, nil) && j.whileInstalling(now.Changed)
}

// ownUpdate is how long after the program its update writes the other files.
const ownUpdate = 15 * time.Minute

// own explains the units and files that qhost writes for itself outside of its journal: by their content, or, after an
// update of qhost, by the time of the update.
func (j *judge) own(_ context.Context, c *change, now Now) bool {
	if c.kind != Deleted && (!c.asSeen(now) || !j.safeRights(c, now, nil)) {
		return false
	}
	if c.kind != Deleted && j.host.Own != nil && now.Mode&unix.S_IFMT == unix.S_IFREG {
		if data, ok := j.host.small(c.path, c.is.sha256); ok && j.host.Own(c.path, data) {
			return true
		}
	}
	if j.known.Program == j.host.Program || !slices.Contains(j.host.Files, c.path) || len(j.host.Files) == 0 {
		return false
	}
	program, err := j.host.now(j.host.Files[0])
	return err == nil && now.Changed.Sub(program.Changed).Abs() <= ownUpdate
}
