package oldaccounts

import (
	"regexp"
	"strings"
)

// Hash is the hash of a password. It prints as a placeholder, so that no message ever shows one by mistake.
type Hash string

const hashLabel = "<password hash>"

func (Hash) String() string               { return hashLabel }
func (Hash) GoString() string             { return hashLabel }
func (Hash) MarshalText() ([]byte, error) { return []byte(hashLabel), nil }

// Password is what shadow holds of an account.
type Password struct {
	// Hash is empty when no password lets the account in.
	Hash Hash
	// Locked says that the hash is there but locked.
	Locked bool
	// The days of shadow, each a number or empty: the last change, the bounds of the age and the end of the account.
	Changed, Min, Max, Warn, Inactive, Expire string
	// Problem says why the account comes back without its password.
	Problem string
}

// hashes are the forms of crypt(5) that are taken over. The old DES form is left out: it is short enough to be guessed.
var hashes = regexp.MustCompile(`^(` + strings.Join([]string{
	`\$g?y\$[./A-Za-z0-9]{1,16}\$[./A-Za-z0-9]{1,86}\$[./A-Za-z0-9]{43}`,
	`\$7\$[./A-Za-z0-9]{11,97}\$[./A-Za-z0-9]{43}`,
	`\$6\$(rounds=[1-9][0-9]{3,8}\$)?[./A-Za-z0-9]{1,16}\$[./A-Za-z0-9]{86}`,
	`\$5\$(rounds=[1-9][0-9]{3,8}\$)?[./A-Za-z0-9]{1,16}\$[./A-Za-z0-9]{43}`,
	`\$2[abxy]\$[0-3][0-9]\$[./A-Za-z0-9]{53}`,
	`\$1\$[./A-Za-z0-9]{1,8}\$[./A-Za-z0-9]{22}`,
}, "|") + `)$`)

var day = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})?$`)

func passwords(shadow []byte) map[string]Password {
	out := map[string]Password{}
	for _, r := range rows(shadow) {
		if _, twice := out[r[0]]; twice {
			out[r[0]] = Password{Problem: "it has more than one line in shadow"}
			continue
		}
		out[r[0]] = parsePassword(r)
	}
	return out
}

func parsePassword(r []string) Password {
	if len(r) != 9 {
		return Password{Problem: "its line in shadow is damaged"}
	}
	for i := 2; i < 8; i++ {
		if r[i] == "-1" {
			r[i] = ""
		}
		if !day.MatchString(r[i]) {
			return Password{Problem: "its line in shadow is damaged"}
		}
	}
	p := Password{Changed: r[2], Min: r[3], Max: r[4], Warn: r[5], Inactive: r[6], Expire: r[7]}
	hash := strings.TrimLeft(r[1], "!")
	switch {
	case r[1] == "":
		p.Problem = "its password was empty"
	case hash == "" || hash == "*":
	case hashes.MatchString(hash):
		p.Hash, p.Locked = Hash(hash), hash != r[1]
	default:
		p.Problem = "its password has a form that is not taken over"
	}
	return p
}
