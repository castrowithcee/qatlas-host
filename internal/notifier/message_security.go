package notifier

import "strconv"

// securityMessage writes the notification of an event of the security watch. Each says what was seen, where and
// when, and what to do next, so an admin who did not cause it can act.
func securityMessage(ev Event) (string, []string) {
	when := "Time: " + utc(ev.Time)
	switch ev.Type {
	case EventBreakInSuspicion:
		return "Host: suspicion of a break-in from " + ev.Address, []string{
			"The account " + ev.User + " logged in over SSH from " + ev.Address + " after " + ev.Detail + ". Someone may have guessed the password.",
			"If it was not you, change the password or key of the account and check the host. Then clear the suspicion with a reason: sudo qhost host security clear.", when}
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
