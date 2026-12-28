package notifier

import "strconv"

// securityMessage writes the notification of an event of the security watch. Each says what was seen, where and
// when, and what to do next, so an admin who did not cause it can act.
func securityMessage(ev Event) (string, []string) {
	when := "Time: " + utc(ev.Time)
	switch ev.Type {
	case EventBreakInSuspicion:
		return "Host: suspicion of a break-in from " + ev.Address, breakInText(ev, when)
	case EventBreakInReaction:
		return reactionMessage(ev)
	case EventAutostartAdded:
		return "Host: new program that starts by itself for " + ev.User, []string{
			"A new or changed service, timer or cron job runs a program for the account " + ev.User + ", and neither a package nor qhost brought it: " + ev.Detail,
			"If you or someone you know set it up, accept it: qhost host security show, then sudo qhost host security accept <id>. If not, check what it runs and remove it.", when}
	case EventRootAccessAdded:
		what := "The account " + ev.User + " has UID 0, so it has all rights of root (" + ev.Detail + ")."
		if ev.Cause == "preload" {
			what = "Every program on the host now loads a library named by " + ev.Detail + " (owner " + ev.User + ")."
		}
		return "Host: new way to get the rights of root", []string{what,
			"If you did not set this up, the host may be broken into: check it and remove the entry. If you did, accept it: qhost host security show, then sudo qhost host security accept <id>.", when}
	case EventProgramChanged:
		title := "Host: a program file differs from its package"
		if ev.Count > 1 {
			title = "Host: " + strconv.Itoa(ev.Count) + " program files differ from their packages"
		}
		return title, []string{
			"The daily check found program files whose content is not what their package installed: " + ev.Detail,
			"Someone may have replaced them, for example to hide a break-in. Updates and changed configuration do not cause this.",
			"If you changed a file on purpose, accept it: qhost host security show, then sudo qhost host security accept <id>. If not, reinstall its package (apt-get install --reinstall or dnf reinstall) and check the host.", when}
	case EventSystemFilesChanged:
		title := "Host: a system file changed"
		if ev.Count > 1 {
			title = "Host: " + strconv.Itoa(ev.Count) + " system files changed"
		}
		return title, []string{
			"The daily check found changes that neither an update nor qhost made: " + ev.Detail,
			"If you or someone you know made them, accept them: qhost host security show, then sudo qhost host security accept <id>.",
			"If nobody did, the host may be broken into: check what changed.", when}
	case EventLoginNewOrigin:
		return "Host: SSH login from a new address " + ev.Address, []string{
			"The account " + ev.User + " logged in over SSH from " + ev.Address + ", an address that has not logged in to this host before.",
			"If it was you or someone you know, mark the address as known in qhost. If not, change the password or key of the account and check the host.", when}
	case EventLoginRoot:
		return "Host: SSH login as root from " + ev.Address, []string{
			"The account " + ev.User + ", which has the rights of root, logged in over SSH from " + ev.Address + ".", when}
	case EventLoginFailures:
		return "Host: " + strconv.Itoa(ev.Count) + " failed SSH logins from " + ev.Address, []string{
			strconv.Itoa(ev.Count) + " SSH logins from " + ev.Address + " failed within a short time, which looks like guessing of passwords.",
			"A blocking tool such as fail2ban can ban such addresses.", when}
	case EventAdminAdded:
		return "Host: new administrator " + ev.User, []string{
			"The account " + ev.User + " now has the right to administer this host (it joined the administrator group).",
			"If you did not expect this, remove the account from the group and check how it got there.", when}
	case EventSSHKeyAdded:
		return "Host: new SSH key for " + ev.User, []string{
			"A new SSH key can log in as " + ev.User + ". Fingerprint: " + ev.Detail,
			"If you did not add it, remove it from the authorized_keys file of the account.", when}
	}
	return "Host: new open port " + ev.Detail, []string{
		"Something now listens on " + ev.Detail + " and can be reached from other machines unless the firewall blocks it.",
		"If you did not expect this, find the program that opened it.", when}
}

// breakInText is the text of a suspicion of a break-in: what was seen, the countermeasures that are ready and what to do.
func breakInText(ev Event, when string) []string {
	text := []string{"The account " + ev.User + " logged in over SSH from " + ev.Address + " after " + ev.Detail + ". Someone may have guessed the password."}
	if ev.Proposals > 0 {
		n := strconv.Itoa(ev.Proposals) + " countermeasures are"
		if ev.Proposals == 1 {
			n = "1 countermeasure is"
		}
		until := "Nothing runs until you approve it in Overview > Proposals"
		if ev.Reacting {
			until = "The automatic reaction is on: Qatlas Host now ends this login and blocks the address by itself, and a second message says how that " +
				"went. Everything else runs only when you approve it in Overview > Proposals"
		}
		text = append(text, n+" ready as proposals. "+until+", one by one or several together. "+
			"On the command line qhost host security show lists them, and sudo qhost host apply --proposal <id> applies one.")
	}
	if ev.NoBlockingTool {
		text = append(text, "No tool is installed that can block the address. The recipe fail2ban does: sudo qhost software install fail2ban.")
	}
	return append(text, "If it was not you, change the password or key of the account and check the host. Then clear the suspicion with a reason: sudo qhost host security clear.", when)
}
