package pkgmgr

import (
	"context"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// What a restore of a host asks the package manager about the sources and packages of another server. The files it
// judges come from a backup, so they are foreign input.

var (
	sourcePaths = map[string]*regexp.Regexp{
		"apt": regexp.MustCompile(`^/etc/apt/sources\.list\.d/[A-Za-z0-9][A-Za-z0-9._+-]{0,120}\.(list|sources)$`),
		"dnf": regexp.MustCompile(`^/etc/yum\.repos\.d/[A-Za-z0-9][A-Za-z0-9._+-]{0,120}\.repo$`),
	}
	keyPaths = map[string]*regexp.Regexp{
		"apt": regexp.MustCompile(`^(/etc/apt/keyrings|/etc/apt/trusted\.gpg\.d|/usr/share/keyrings|/usr/local/share/keyrings)/[A-Za-z0-9][A-Za-z0-9._+-]{0,120}$`),
		"dnf": regexp.MustCompile(`^/etc/pki/rpm-gpg/[A-Za-z0-9][A-Za-z0-9._+-]{0,120}$`),
	}
)

// ValidSourcePath reports whether p is a file of package sources of the package manager backend.
func ValidSourcePath(backend, p string) bool {
	re := sourcePaths[backend]
	return re != nil && re.MatchString(p)
}

// SourceFile is what one file of package sources says.
type SourceFile struct {
	// Hosts are scheme and host of its sources, for display.
	Hosts []string
	// Addresses identify its sources, to tell one that is configured already. They can hold the access to a private
	// source and are never shown.
	Addresses []string
	// Keys are the files of the signing keys it names.
	Keys []string
	// Problem says why the file is not taken over; empty when it is.
	Problem string
}

// InspectSource reads one file of package sources of a server with the given major release. A source that switches
// the check of signatures off, names no key of its own or one outside the folders for keys is not taken over.
func InspectSource(backend, file, major string, data []byte) SourceFile {
	var s SourceFile
	if strings.HasPrefix(path.Base(file), "qhost-") {
		s.Problem = "a recipe of qhost set it up, and it comes back with that recipe"
		return s
	}
	text := string(data)
	switch {
	case backend == "dnf":
		if slices.ContainsFunc(distributionFiles, func(p string) bool { return strings.HasPrefix(strings.ToLower(path.Base(file)), p) }) {
			s.Problem = "it belongs to the distribution"
			return s
		}
		inspectRepo(&s, major, text)
	case strings.HasSuffix(file, ".sources"):
		inspectDeb822(&s, text)
	default:
		inspectList(&s, text)
	}
	slices.Sort(s.Hosts)
	s.Hosts = slices.Compact(s.Hosts)
	slices.Sort(s.Keys)
	s.Keys = slices.Compact(s.Keys)
	switch {
	case s.Problem != "":
	case len(s.Addresses) == 0:
		s.Problem = "it switches on no source"
	case slices.ContainsFunc(s.Hosts, fromDistribution):
		s.Problem = "it holds sources of the distribution"
	case slices.ContainsFunc(s.Keys, func(k string) bool { return !keyPaths[backend].MatchString(k) }):
		s.Problem = "it names a key outside the folders for signing keys"
	}
	return s
}

const (
	problemUnsigned = "it switches the check of signatures off"
	problemNoKey    = "it names no signing key of its own; its key would have to be trusted for every source, add it by hand"
)

func (s *SourceFile) add(uri string, suites []string) {
	s.Hosts = append(s.Hosts, sourceOrigin(uri))
	for _, suite := range suites {
		s.Addresses = append(s.Addresses, strings.TrimRight(uri, "/")+" "+suite)
	}
}

// inspectList reads the lines "deb [options] address suite components".
func inspectList(s *SourceFile, text string) {
	for _, l := range strings.Split(text, "\n") {
		l, _, _ = strings.Cut(strings.TrimSpace(strings.ReplaceAll(l, "\t", " ")), "#")
		kind, rest, _ := strings.Cut(l, " ")
		if kind != "deb" && kind != "deb-src" {
			continue
		}
		var options string
		if rest = strings.TrimSpace(rest); strings.HasPrefix(rest, "[") {
			options, rest, _ = strings.Cut(rest[1:], "]")
		}
		signed := false
		for _, o := range strings.Fields(options) {
			key, value, _ := strings.Cut(o, "=")
			switch strings.ToLower(key) {
			case "signed-by":
				signed = true
				s.Keys = append(s.Keys, strings.Split(value, ",")...)
			case "trusted", "allow-insecure", "allow-weak":
				if on(value) {
					s.Problem = problemUnsigned
				}
			}
		}
		if f := strings.Fields(rest); len(f) > 1 {
			s.add(f[0], []string{kind + " " + f[1]})
			if !signed && s.Problem == "" {
				s.Problem = problemNoKey
			}
		}
	}
}

func on(value string) bool {
	return slices.Contains([]string{"yes", "true", "1", "on", "with", "enable"}, strings.ToLower(strings.TrimSpace(value)))
}

// inspectDeb822 reads the paragraphs of a .sources file that are not switched off.
func inspectDeb822(s *SourceFile, text string) {
	for _, fields := range deb822Paragraphs(text) {
		if v := strings.TrimSpace(fields["enabled"]); v != "" && !on(v) {
			continue
		}
		if on(fields["trusted"]) || on(fields["allow-insecure"]) || on(fields["allow-weak"]) {
			s.Problem = problemUnsigned
		}
		for _, uri := range strings.Fields(fields["uris"]) {
			var suites []string
			for _, t := range strings.Fields(fields["types"]) {
				for _, suite := range strings.Fields(fields["suites"]) {
					suites = append(suites, t+" "+suite)
				}
			}
			s.add(uri, suites)
		}
		s.signedBy(fields["signed-by"])
	}
}

// signedBy reads the field Signed-By, which names files of keys or holds the key itself.
func (s *SourceFile) signedBy(value string) {
	switch {
	case strings.TrimSpace(value) == "":
		if s.Problem == "" {
			s.Problem = problemNoKey
		}
	case !strings.Contains(value, "-----BEGIN"):
		s.Keys = append(s.Keys, strings.FieldsFunc(value, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' })...)
	}
}

// deb822Paragraphs returns the fields of each paragraph, with the names in lower case and continuation lines joined.
func deb822Paragraphs(text string) []map[string]string {
	var out []map[string]string
	cur, last := map[string]string{}, ""
	for _, l := range append(strings.Split(text, "\n"), "") {
		switch {
		case strings.TrimSpace(l) == "":
			if len(cur) > 0 {
				out = append(out, cur)
			}
			cur, last = map[string]string{}, ""
		case strings.HasPrefix(l, "#"):
		case l[0] == ' ' || l[0] == '\t':
			cur[last] += "\n" + strings.TrimSpace(l)
		default:
			key, value, _ := strings.Cut(l, ":")
			last = strings.ToLower(key)
			cur[last] = strings.TrimSpace(value)
		}
	}
	return out
}

// inspectRepo reads the sections of a repository file of dnf that are switched on.
func inspectRepo(s *SourceFile, major, text string) {
	for _, sec := range repoSections(text) {
		if v := strings.TrimSpace(sec["enabled"]); v != "" && !on(v) {
			continue
		}
		var addresses []string
		for _, key := range []string{"baseurl", "metalink", "mirrorlist"} {
			addresses = append(addresses, repoValues(sec[key])...)
		}
		if len(addresses) == 0 {
			continue
		}
		for _, u := range addresses {
			s.Hosts = append(s.Hosts, sourceOrigin(u))
			s.Addresses = append(s.Addresses, strings.TrimRight(u, "/"))
		}
		s.Addresses = append(s.Addresses, "id:"+sec["id"])
		if v := strings.TrimSpace(sec["gpgcheck"]); v != "" && !on(v) {
			s.Problem = problemUnsigned
		}
		keys := repoValues(sec["gpgkey"])
		if len(keys) == 0 && s.Problem == "" {
			s.Problem = problemNoKey
		}
		for _, k := range keys {
			k = strings.NewReplacer("$releasever_major", major, "${releasever_major}", major, "$releasever", major, "${releasever}", major).Replace(k)
			if file, ok := strings.CutPrefix(k, "file://"); ok {
				s.Keys = append(s.Keys, file)
			} else if !strings.HasPrefix(k, "https://") {
				s.Problem = "it loads its signing key without encryption"
			}
		}
	}
}

func repoValues(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\n' })
}

func repoSections(text string) []map[string]string {
	var out []map[string]string
	var cur map[string]string
	last := ""
	for _, l := range strings.Split(text, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case t == "" || t[0] == '#' || t[0] == ';':
		case t[0] == '[':
			cur, last = map[string]string{"id": strings.Trim(t, "[]")}, ""
			out = append(out, cur)
		case cur == nil:
		case l[0] == ' ' || l[0] == '\t':
			cur[last] += "\n" + t
		default:
			key, value, _ := strings.Cut(t, "=")
			last = strings.ToLower(strings.TrimSpace(key))
			cur[last] = strings.TrimSpace(value)
		}
	}
	return out
}

// Configured maps the address of each source that is switched on here to the file that holds it.
func Configured(env Env) (map[string]string, error) {
	be := Detect(env)
	if be == nil {
		return nil, ErrUnsupported
	}
	patterns := []string{"etc/apt/sources.list", "etc/apt/sources.list.d/*.list", "etc/apt/sources.list.d/*.sources"}
	if be.Name() == "dnf" {
		patterns = []string{"etc/yum.repos.d/*.repo"}
	}
	_, major := Release(env.FS)
	out := map[string]string{}
	for _, pattern := range patterns {
		files, err := fs.Glob(env.FS, pattern)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			data, err := fs.ReadFile(env.FS, f)
			if err != nil {
				return nil, err
			}
			var s SourceFile
			switch {
			case be.Name() == "dnf":
				inspectRepo(&s, major, string(data))
			case strings.HasSuffix(f, ".sources"):
				inspectDeb822(&s, string(data))
			default:
				inspectList(&s, string(data))
			}
			for _, a := range s.Addresses {
				out[a] = "/" + f
			}
		}
	}
	return out, nil
}

var majorOfVersion = regexp.MustCompile(`^[0-9]+`)

// Release returns the ID of the distribution and its release as /etc/os-release names them; for the RHEL family the
// release is the major version, since its sources serve every minor one.
func Release(fsys fs.FS) (id, version string) {
	data, err := fs.ReadFile(fsys, "etc/os-release")
	if err != nil {
		return "", ""
	}
	kv := map[string]string{}
	for _, l := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			kv[k] = strings.ToLower(strings.Trim(v, `"'`))
		}
	}
	return kv["ID"], ReleaseOf(kv["ID"], kv["VERSION_ID"])
}

// ReleaseOf is the part of the version of a distribution that its package sources depend on.
func ReleaseOf(id, version string) string {
	if slices.Contains([]string{"rhel", "rocky", "almalinux", "centos"}, id) {
		return majorOfVersion.FindString(version)
	}
	return version
}

// systemPackages are the packages that belong to the hardware, the start and the provider of a server, by backend.
var systemPackages = map[string]*regexp.Regexp{
	"apt": regexp.MustCompile(`^(linux-(image|headers|modules|firmware|generic|virtual|lowlatency|kvm|aws|azure|gcp|oracle|raspi|tools|cloud-tools|base|amd64|arm64|microsoft)(-.*)?|` +
		`.*-firmware|firmware-.*|(amd64|intel)-?(64-)?microcode|grub.*|shim(-.*)?|efibootmgr|mokutil|initramfs-tools.*|dracut.*|systemd-boot.*|` +
		`(lib)?nvidia-.*|dkms|.*-dkms|virtualbox-guest-.*|open-vm-tools.*|qemu-guest-agent|cloud-init|cloud-guest-utils|cloud-initramfs-.*|walinuxagent|` +
		`google-(compute-engine|guest)-.*|google-compute-engine|amazon-.*-agent|ec2-.*|hc-utils)$`),
	"dnf": regexp.MustCompile(`^(kernel(-.*)?|kmod-.*|akmod-.*|.*-firmware|microcode_ctl|grub2.*|grubby|shim.*|efibootmgr|mokutil|dracut.*|systemd-boot.*|` +
		`nvidia-.*|dkms|.*-dkms|virtualbox-guest-.*|open-vm-tools.*|qemu-guest-agent|cloud-init|cloud-utils.*|WALinuxAgent.*|google-(compute-engine|guest)-.*|` +
		`google-compute-engine|amazon-.*-agent|ec2-.*|hc-utils)$`),
}

// SystemPackage reports whether the package is a kernel, a driver, part of the boot loader or a tool of a provider.
func SystemPackage(backend, name string) bool {
	re := systemPackages[backend]
	return re != nil && re.MatchString(name)
}

// ValidRestoreName reports whether name can be installed by its name: apt reads a trailing "-" as a removal.
func ValidRestoreName(name string) bool {
	return ValidPackage(name) == nil && !strings.HasSuffix(name, "-")
}

// Available returns which of the named packages a source of this host offers. Names are validated already.
func Available(ctx context.Context, env Env, names []string) (map[string]bool, error) {
	be := Detect(env)
	if be == nil {
		return nil, ErrUnsupported
	}
	out := map[string]bool{}
	for chunk := range slices.Chunk(names, MaxPackages) {
		if be.Name() == "dnf" {
			raw, err := env.Run(ctx, "dnf", append([]string{"-q", "repoquery", "--available", "--queryformat", `%{name}\n`}, chunk...)...)
			if err != nil {
				return nil, err
			}
			for _, l := range lines(string(raw)) {
				out[l] = true
			}
			continue
		}
		raw, err := env.Run(ctx, "apt-cache", append([]string{"policy", "--"}, chunk...)...)
		if err != nil {
			return nil, err
		}
		name := ""
		for _, l := range strings.Split(string(raw), "\n") {
			if l != "" && l[0] != ' ' {
				name = strings.TrimSuffix(l, ":")
			} else if v, ok := strings.CutPrefix(strings.TrimSpace(l), "Candidate:"); ok && strings.TrimSpace(v) != "(none)" {
				out[name] = true
			}
		}
	}
	return out, nil
}
