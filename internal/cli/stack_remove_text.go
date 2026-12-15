package cli

import (
	"fmt"
	"strings"
)

// stackRemoveText is the plan for a person: what goes, what is lost, what stays.
func stackRemoveText(v stackRemoveView) string {
	var b strings.Builder
	line := func(format string, args ...any) { b.WriteString(plainText(fmt.Sprintf(format, args...)) + "\n") }
	list := func(title string, items []string) {
		if len(items) > 0 {
			line("  %s: %s", title, strings.Join(items, ", "))
		}
	}
	if v.nothing() {
		line("Nothing is left of the stack %s.", v.Stack)
		return b.String()
	}
	line("Plan to remove the stack %s", v.Stack)
	if v.Resumed {
		line("An earlier removal did not finish; this is what is left.")
	}
	line("")
	line("Removed:")
	list("containers", v.Containers)
	list("volumes", v.Volumes)
	if n := len(v.AnonymousVolumes); n > 0 {
		line("  anonymous volumes of these containers: %d", n)
	}
	list("networks", v.Networks)
	removeTextFolder(v, line, list)
	list("network with the reverse proxy", nonEmpty(v.ProxyNetwork))
	if v.Backups > 0 {
		line("  backups before updates: %d", v.Backups)
	}
	if v.Dumps {
		line("  dumps of its databases")
	}
	list("grants", v.Grants)
	list("update.promote_source in the settings of", v.PromoteRefs)
	list("routes", v.Routes)
	list("webhooks", v.Webhooks)
	removeTextRest(v, line)
	line("")
	return b.String()
}

// removeTextRest names what no commit keeps, what stays and what the reader has to know.
func removeTextRest(v stackRemoveView, line func(string, ...any)) {
	if len(v.Changes) > 0 {
		line("")
		line("Uncommitted changes that are lost:")
		for _, c := range v.Changes {
			line("  %s: %s", c.Kind, c.Path)
		}
		more(line, v.ChangesMore)
	}
	line("")
	line("Stays:")
	for _, k := range v.Keeps {
		line("  %s", strings.TrimPrefix(k.Name+": "+k.Reason, ": "))
	}
	for _, o := range v.FirewallPorts {
		if o.Closable {
			line("  port %s stays open in the firewall unless you have it closed", o)
		} else {
			line("  port %s stays open in the firewall: %s", o, o.Reason)
		}
	}
	for _, w := range v.Warnings {
		line("warning: %s", w)
	}
	for _, reason := range v.Blocked {
		line("blocked: %s", reason)
	}
}

func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

func more(line func(string, ...any), n int) {
	if n > 0 {
		line("  and %d more", n)
	}
}

func removeTextFolder(v stackRemoveView, line func(string, ...any), list func(string, []string)) {
	switch {
	case v.Root:
		line("  everything in the folder %s but .git and .qatlas; the source stays bound and empty:", v.Folder)
	case v.Folder != "":
		line("  folder %s with all its data:", v.Folder)
	}
	list("  in it", v.Entries)
	more(line, v.EntriesMore)
	list("settings file", nonEmpty(v.Settings))
	if c := v.Commit; c != nil {
		to := "on the local branch only, as the source has no remote"
		if c.Remote != "" {
			to = "pushed to " + c.Remote
		}
		line("  commit %q that deletes %s, %s", c.Message, strings.Join(c.Paths, " and "), to)
	}
}
