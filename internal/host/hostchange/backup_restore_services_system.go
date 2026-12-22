package hostchange

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

// sudo rules, the own lines of /etc/hosts and the host name, which are merged rather than copied.

// accountNames are the names of the accounts or groups of this server.
func accountNames(file string) []string {
	data, _ := hostFile(file)
	var names []string
	for _, line := range strings.Split(string(data), "\n") {
		if name, _, ok := strings.Cut(line, ":"); ok {
			names = append(names, name)
		}
	}
	return names
}

// sudoRefusal says why the sudo rules cannot be taken over: each account and group they name must be here. A form it
// cannot read is refused.
func sudoRefusal(data string, users, groups []string) string {
	aliases := []string{"ALL"}
	for _, line := range strings.Split(strings.ReplaceAll(data, "\\\n", " "), "\n") {
		alias, named, reason := sudoLine(strings.TrimSpace(line))
		if alias != "" {
			aliases = append(aliases, alias)
		}
		for _, who := range named {
			who = strings.TrimPrefix(strings.TrimSpace(who), "!")
			group, isGroup := strings.CutPrefix(who, "%")
			switch {
			case who == "" || slices.Contains(aliases, who):
			case isGroup && slices.Contains(groups, group):
			case !isGroup && slices.Contains(users, who):
			default:
				reason = fmt.Sprintf("it names %q, which is no account or group here", who)
			}
		}
		if reason != "" {
			return reason
		}
	}
	return ""
}

var sudoNumber = regexp.MustCompile(`^#\d`)

// sudoNamesNobody are the aliases whose lines name no one who gets rights.
var sudoNamesNobody = []string{"Cmnd_Alias", "Host_Alias", "Runas_Alias"}

// sudoLine is who a line of sudo rules gives rights, with the name of the alias it defines, or why it is refused.
func sudoLine(line string) (alias string, named []string, reason string) {
	f := strings.Fields(line)
	switch {
	case strings.HasPrefix(line, "#include") || strings.HasPrefix(line, "@"):
		return "", nil, "it includes other files"
	case len(f) == 0 || strings.HasPrefix(line, "#") && !sudoNumber.MatchString(line):
		return "", nil, ""
	case strings.HasPrefix(f[0], "Defaults") || slices.Contains(sudoNamesNobody, f[0]):
		return "", nil, ""
	case f[0] == "User_Alias":
		name, members, ok := strings.Cut(strings.TrimPrefix(line, f[0]), "=")
		if !ok || strings.Contains(members, ":") {
			return "", nil, "it has a User_Alias that cannot be checked"
		}
		return strings.TrimSpace(name), strings.Split(members, ","), ""
	}
	// The list of who goes on as long as a comma joins its parts.
	who := f[0]
	for i := 1; i < len(f) && (strings.HasSuffix(who, ",") || strings.HasPrefix(f[i], ",")); i++ {
		who += f[i]
	}
	return "", strings.Split(who, ","), ""
}

// restoreSudo brings one file of sudoers.d, checked alone before and with the whole configuration after.
func (s *serviceRestore) restoreSudo(ctx context.Context, p string) {
	from := unpackStage + p
	data, err := os.ReadFile(from)
	if err != nil {
		s.done(p, RestoreSkipped, "the snapshot does not hold it as a file")
		return
	}
	if reason := sudoRefusal(string(data), accountNames("/etc/passwd"), accountNames("/etc/group")); reason != "" {
		s.done(p, RestoreSkipped, reason)
		return
	}
	if out, err := restoreRun(ctx, []string{"visudo", "-c", "-f", from}); err != nil {
		s.done(p, RestoreSkipped, "visudo refuses it: "+string(out)+" "+err.Error())
		return
	}
	if err := errors.Join(restoreChown(from, 0, 0), os.Chmod(from, 0o440)); err != nil {
		s.done(p, RestoreSkipped, err.Error())
		return
	}
	placed, err := s.takeOver(ctx, p, nil)
	if err == nil && len(placed.paths) > 0 {
		if out, cerr := restoreRun(ctx, []string{"visudo", "-c"}); cerr != nil {
			err = errors.Join(fmt.Errorf("taken back, visudo refuses the whole configuration: %s %v", out, cerr), s.takeBack(placed))
			placed = placement{}
		}
	}
	s.report(p, placed, err, "admin rights")
}

// ownHostLines are the lines of the old hosts file that are not the usual ones of a system. The line with the name of
// the old server, which providers write with its address, would lead that name to the old address.
func ownHostLines(data, oldName string) [][]string {
	short, _, _ := strings.Cut(oldName, ".")
	var out [][]string
	for _, line := range strings.Split(data, "\n") {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		if len(f) < 2 || f[0] == "127.0.1.1" || slices.ContainsFunc(f[1:], func(n string) bool {
			return strings.HasPrefix(n, "localhost") || strings.HasPrefix(n, "ip6-") || short != "" && (n == oldName || n == short)
		}) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// restoreHosts appends the own lines of the old hosts file whose names are not here yet.
func (s *serviceRestore) restoreHosts(_ context.Context, p string) {
	old, err := os.ReadFile(unpackStage + p)
	if err != nil {
		s.done(p, RestoreSkipped, "the snapshot does not hold it as a file")
		return
	}
	oldName, _ := os.ReadFile(unpackStage + etcDir + "/hostname")
	have, _ := hostFile(p)
	known := map[string][]string{}
	for _, line := range strings.Split(string(have), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if f := strings.Fields(line); len(f) > 1 {
			for _, n := range f[1:] {
				known[n] = append(known[n], f[0])
			}
		}
	}
	var add, differ []string
	for _, f := range ownHostLines(string(old), strings.TrimSpace(string(oldName))) {
		var missing []string
		for _, n := range f[1:] {
			switch {
			case known[n] == nil:
				missing = append(missing, n)
			case !slices.Contains(known[n], f[0]):
				differ = append(differ, n)
			}
		}
		if len(missing) > 0 {
			add = append(add, f[0]+"\t"+strings.Join(missing, " "))
			for _, n := range missing {
				known[n] = append(known[n], f[0])
			}
		}
	}
	var notes []string
	if len(differ) > 0 {
		notes = append(notes, "these names have another address here and stay: "+strings.Join(differ, " "))
	}
	status := RestorePresent
	if len(add) > 0 {
		text := strings.TrimRight(string(have), "\n") + "\n" + strings.Join(add, "\n") + "\n"
		if err := s.rewrite(p, []byte(text)); err != nil {
			s.done(p, RestoreSkipped, err.Error())
			return
		}
		status, notes = RestoreApplied, append(notes, fmt.Sprintf("%d lines added", len(add)))
	}
	s.done(p, status, strings.Join(notes, "; "))
}

// rewrite replaces the file at p of this server in one step, after keeping it.
func (s *serviceRestore) rewrite(p string, data []byte) error {
	dest := path.Join(restoreRoot, p)
	mode := os.FileMode(0o644)
	if fi, err := os.Lstat(dest); err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("%s here is no regular file and stays", p)
		}
		mode = fi.Mode().Perm()
		if err := s.keep(p); err != nil {
			return err
		}
	}
	label, err := restoreLabels.PlaceLabel(dest)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(path.Dir(dest), ".qhost-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if err = errors.Join(err, f.Chmod(mode), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), dest); err != nil {
		return err
	}
	return restoreLabels.SettleTree(context.Background(), dest, label)
}

var hostNameForm = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,62}[A-Za-z0-9])?$`)

// restoreHostname gives this server the name of the old one.
func (s *serviceRestore) restoreHostname(ctx context.Context, p string) {
	data, err := os.ReadFile(unpackStage + p)
	name := strings.TrimSpace(string(data))
	if err != nil || !hostNameForm.MatchString(name) {
		s.done(p, RestoreSkipped, "the snapshot holds no usable host name")
		return
	}
	have, _ := hostFile(p)
	if strings.TrimSpace(string(have)) == name {
		s.done(p, RestorePresent, "")
		return
	}
	if err := s.keep(p); err != nil {
		s.done(p, RestoreSkipped, err.Error())
		return
	}
	if out, err := restoreRun(ctx, []string{"hostnamectl", "set-hostname", "--", name}); err != nil {
		s.done(p, RestoreSkipped, string(out)+" "+err.Error())
		return
	}
	s.done(p, RestoreApplied, "the name of this server is the old one now; /etc/hosts may still name the previous one")
}
