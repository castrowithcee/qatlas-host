package hostchange

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Only the settings listed here come from an old server, each with values that let everyone in who gets in now, name no
// program and no file, and never loosen what holds here unless a person asks for it.

// sshRule says which values of a setting may come. take come by default, ask only on choice for the reason why, and
// number accepts others, which want describes.
type sshRule struct {
	take, ask []string
	why       string
	number    func(string) bool
	want      string
}

var (
	yesOrNo = []string{"yes", "no"}

	sshRules = map[string]sshRule{
		"AllowAgentForwarding":       {take: yesOrNo},
		"AllowStreamLocalForwarding": {take: []string{"yes", "all", "no", "local", "remote"}},
		"AllowTcpForwarding":         {take: []string{"yes", "all", "no", "local", "remote"}},
		"ClientAliveCountMax":        {number: numberIn(1, 1000), want: "a number from 1 to 1000"},
		"ClientAliveInterval":        {take: []string{"0"}, number: timeIn(10, 86400), want: "0 or a time from 10 seconds to one day"},
		"Compression":                {take: []string{"yes", "delayed", "no"}},
		"DebianBanner":               {take: yesOrNo},
		"DisableForwarding":          {take: []string{"yes"}, ask: []string{"no"}, why: "it allows forwarding"},
		"GatewayPorts":               {take: []string{"no"}, ask: []string{"yes", "clientspecified"}, why: "it lets others reach the forwarded ports of a login"},
		"LogLevel":                   {take: []string{"INFO", "VERBOSE"}},
		"LoginGraceTime":             {number: timeIn(30, 600), want: "a time from 30 seconds to 10 minutes, so that there is time to log in"},
		"MaxAuthTries":               {number: numberIn(3, 6), want: "a number from 3 to 6: fewer can lock out a client with several keys, more help an attacker"},
		"MaxSessions":                {number: numberIn(2, 100), want: "a number from 2 to 100"},
		"MaxStartups":                {number: validMaxStartups, want: "at least 10 logins at a time"},
		"PermitUserRC":               {take: yesOrNo},
		"PrintLastLog":               {take: yesOrNo},
		"PrintMotd":                  {take: yesOrNo},
		"TCPKeepAlive":               {take: yesOrNo},
		"UseDNS":                     {take: yesOrNo},
		"X11Forwarding":              {take: []string{"no"}, ask: []string{"yes"}, why: "it lets programs here reach the screen of whoever logs in with it"},
	}
)

// Why other settings never come.
const (
	sshKeepsLogin   = "it decides who gets in and how, which the setup of this server keeps"
	sshKeepsAddress = "this server keeps the address and port that SSH listens on"
	sshKeepsCrypto  = "a client that knows none of these methods could not log in any more"
	sshKeepsProgram = "it runs a program or lets a client change how programs run"
	sshKeepsFile    = "it names a file of the old server"
	sshKeepsUnknown = "Qatlas Host does not know whether it is safe here, so set it by hand if you need it"
)

var sshNever = map[string][]string{
	sshKeepsLogin: {"AllowUsers", "AllowGroups", "DenyUsers", "DenyGroups", "PermitRootLogin", "PasswordAuthentication",
		"KbdInteractiveAuthentication", "ChallengeResponseAuthentication", "PubkeyAuthentication", "AuthenticationMethods",
		"PermitEmptyPasswords", "UsePAM", "PAMServiceName", "HostbasedAuthentication", "HostbasedUsesNameFromPacketOnly", "IgnoreRhosts",
		"GSSAPIAuthentication", "KerberosAuthentication", "AuthorizedKeysFile", "AuthorizedPrincipalsFile", "TrustedUserCAKeys",
		"RevokedKeys", "StrictModes", "PermitTTY", "PubkeyAuthOptions", "RefuseConnection", "PerSourcePenalties"},
	sshKeepsAddress: {"Port", "ListenAddress", "AddressFamily"},
	sshKeepsCrypto: {"Ciphers", "MACs", "KexAlgorithms", "GSSAPIKexAlgorithms", "HostKeyAlgorithms", "PubkeyAcceptedAlgorithms",
		"PubkeyAcceptedKeyTypes", "HostbasedAcceptedAlgorithms", "CASignatureAlgorithms", "RequiredRSASize"},
	sshKeepsProgram: {"AuthorizedKeysCommand", "AuthorizedKeysCommandUser", "AuthorizedPrincipalsCommand",
		"AuthorizedPrincipalsCommandUser", "ForceCommand", "Subsystem", "PermitUserEnvironment", "AcceptEnv", "SetEnv",
		"XAuthLocation", "SshdSessionPath", "SshdAuthPath"},
	sshKeepsFile: {"HostKey", "HostCertificate", "HostKeyAgent", "Banner", "ChrootDirectory", "PidFile", "ModuliFile", "SecurityKeyProvider"},
}

func neverRestored(name string) string {
	for why, names := range sshNever {
		if slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, name) }) {
			return why
		}
	}
	return sshKeepsUnknown
}

// sshRuleOf finds the rule of a setting and the way its name is written.
func sshRuleOf(name string) (string, sshRule, bool) {
	for n, r := range sshRules {
		if strings.EqualFold(n, name) {
			return n, r, true
		}
	}
	return "", sshRule{}, false
}

// judge returns the value as it may be written. off says why it comes only on choice, problem why it never does.
func (r sshRule) judge(value string) (clean, off, problem string) {
	same := func(v string) bool { return strings.EqualFold(v, value) }
	if i := slices.IndexFunc(r.take, same); i >= 0 {
		return r.take[i], "", ""
	}
	if i := slices.IndexFunc(r.ask, same); i >= 0 {
		return r.ask[i], r.why, ""
	}
	if r.number != nil && r.number(value) {
		return value, "", ""
	}
	if want := r.want; want != "" {
		return "", "", "Qatlas Host takes over only " + want
	}
	return "", "", "Qatlas Host takes over only the values " + strings.Join(append(slices.Clone(r.take), r.ask...), ", ")
}

var plainNumber = regexp.MustCompile(`^[0-9]{1,6}$`)

func numberIn(low, high int) func(string) bool {
	return func(v string) bool {
		n, err := strconv.Atoi(v)
		return err == nil && plainNumber.MatchString(v) && n >= low && n <= high
	}
}

var (
	sshTime     = regexp.MustCompile(`^([0-9]{1,6}[smhdwSMHDW]?){1,5}$`)
	sshTimePart = regexp.MustCompile(`([0-9]+)([smhdw]?)`)
	sshUnits    = map[string]int{"": 1, "s": 1, "m": 60, "h": 3600, "d": 86400, "w": 604800}
)

// timeIn accepts a time of sshd, such as 90, 5m or 1h30m, within the bounds in seconds.
func timeIn(low, high int) func(string) bool {
	return func(v string) bool {
		if !sshTime.MatchString(v) {
			return false
		}
		total := 0
		for _, p := range sshTimePart.FindAllStringSubmatch(strings.ToLower(v), -1) {
			n, _ := strconv.Atoi(p[1])
			total += n * sshUnits[p[2]]
		}
		return total >= low && total <= high
	}
}

// validMaxStartups accepts a number or start:rate:full that let ten logins at a time in.
func validMaxStartups(v string) bool {
	parts := strings.Split(v, ":")
	if !numberIn(10, 10000)(parts[0]) || len(parts) != 1 && len(parts) != 3 {
		return false
	}
	return len(parts) == 1 || numberIn(1, 100)(parts[1]) && numberIn(10, 10000)(parts[2])
}
