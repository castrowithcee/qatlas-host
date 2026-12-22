package hostchange

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// InviteOwnServer stands behind the role and InviteKeepKeys in the arguments of control.invite when the station may run
// actions without an approval from the start. Behind it come the SHA256 fingerprint of the host key in the token and the
// groups, each by name, so that the invitation gives what was shown and never what a later version adds.
const InviteOwnServer = "own-server"

const (
	// stepPermissionsInvite puts the permissions of an invitation, the groups Argv[4:] for the single-use key Argv[2] and
	// the host key Argv[3], in the place of all those of the station Argv[1].
	stepPermissionsInvite = "station-permissions-invite"
	// stepPermissionsPrune drops the permissions of invitations that are gone.
	stepPermissionsPrune = "station-permissions-prune"
)

// parseOwnServer reads the arguments behind InviteOwnServer.
func parseOwnServer(role string, args []string) (host string, groups []string, err error) {
	if role != StationRolePropose {
		return "", nil, Argf("%s needs the role %s: a station of the role %s runs nothing on this host", InviteOwnServer, StationRolePropose, role)
	}
	if len(args) < 2 || !stationperms.ValidKey(args[0]) {
		return "", nil, Argf("%s needs the fingerprint of the host key in the token (SHA256:...) and at least one group of actions: %s",
			InviteOwnServer, strings.Join(stationperms.Groups(), ", "))
	}
	host, groups = args[0], args[1:]
	for i, g := range groups {
		if len(stationperms.Actions(g)) == 0 {
			return "", nil, Argf("there is no group %s; the groups are %s", g, strings.Join(stationperms.Groups(), ", "))
		}
		if slices.Contains(groups[:i], g) {
			return "", nil, Argf("the group %s is named twice", g)
		}
	}
	return host, groups, nil
}

// permissions are those the invitation gives, none for one that needs an approval for every change.
func (a inviteArgs) permissions() []stationperms.Permission {
	return invitedPermissions(a.id, a.blob, a.host, a.groups)
}

func invitedPermissions(id, blob, host string, groups []string) []stationperms.Permission {
	var out []stationperms.Permission
	for _, g := range groups {
		out = append(out, stationperms.Permission{Station: id, Group: g, Invitation: blob, Host: host})
	}
	return out
}

// permissionsSentence says what the station may run without an approval once it is coupled.
func (a inviteArgs) permissionsSentence() string {
	if len(a.groups) == 0 {
		return "The station starts without a permission to run actions without an approval; what an earlier station of this id held is removed. "
	}
	var each []string
	for _, g := range a.groups {
		each = append(each, g+" ("+strings.Join(stationperms.Actions(g), ", ")+")")
	}
	note := ""
	if slices.Contains(a.groups, stationperms.GroupStacks) {
		note = " " + rootlessStacksNote
	}
	return "Own server: once the station is coupled, it may run these actions on this host without an approval: " + strings.Join(each, "; ") +
		"." + note + " Whoever takes over this control station can do all of this on this host. Only the key that is coupled with this token gets the " +
		"permissions, and a swap of that key ends them; an invitation that ends unused gives nothing. What an earlier station of this id " +
		"held is removed. "
}

// permissionsStep makes the permissions of the invitation the only ones of its id.
func (a inviteArgs) permissionsStep() Command {
	if len(a.groups) == 0 {
		return clearPermissions(a.id)
	}
	return Command{Argv: append([]string{stepPermissionsInvite, a.id, a.blob, a.host}, a.groups...), Builtin: true}
}

// checkPermissions confirms that the id of the invitation holds what the invitation gives and nothing else.
func (a inviteArgs) checkPermissions() error {
	list, err := readPermissions()
	if err != nil {
		return err
	}
	if !slices.Equal(slices.DeleteFunc(list, func(p stationperms.Permission) bool { return p.Station != a.id }), a.permissions()) {
		return fmt.Errorf("the permissions of the control station %s are not as wanted after the change", a.id)
	}
	return nil
}

func runPermissionsInvite(args []string) error {
	if len(args) < 4 {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepPermissionsInvite)
	}
	id := args[0]
	return editPermissions(func(list []stationperms.Permission) []stationperms.Permission {
		list = slices.DeleteFunc(list, func(p stationperms.Permission) bool { return p.Station == id })
		return append(list, invitedPermissions(id, args[1], args[2], args[3:])...)
	})
}

// runPermissionsPrune leaves a file that cannot be used as it is; without its invitation such a permission allows nothing.
func runPermissionsPrune(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("built-in step %s has the wrong arguments", stepPermissionsPrune)
	}
	return editUsablePermissions(func(list []stationperms.Permission) []stationperms.Permission { return list })
}

// dropEnded drops the permissions of invitations whose id has neither an invitation nor a station in keyFile, the
// content of the key file of the role propose: they were never redeemed and can never be again.
func dropEnded(list []stationperms.Permission, keyFile []byte) []stationperms.Permission {
	return slices.DeleteFunc(list, func(p stationperms.Permission) bool { return p.Invitation != "" && !hasStationID(keyFile, p.Station) })
}

// voucherMark precedes the voucher at the end of the comment of a station line, as stationkeys reads it.
const voucherMark = " voucher="

// stationVoucher is the form of the base64 of an ed25519 signature. Whether a voucher holds for the key of its line is
// not checked where the line is written but at every order, by who runs it.
var stationVoucher = regexp.MustCompile(`^[A-Za-z0-9+/]{86}==$`)

// VoucherComment is the end of the comment of a station line for voucher, empty for none; stationkeys reads the same form.
func VoucherComment(voucher string) string {
	if voucher == "" {
		return ""
	}
	return voucherMark + voucher
}

// cutVoucher takes the voucher off the comment of a station line; one of another form stays.
func cutVoucher(comment string) string {
	if rest, voucher, ok := strings.Cut(comment, voucherMark); ok && stationVoucher.MatchString(voucher) {
		return rest
	}
	return comment
}
