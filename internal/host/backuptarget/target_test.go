package backuptarget

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The SFTP login of the tests; expected repositories and commands are built from it.
const (
	sftpUser  = "u100"
	sftpHost  = "backup.example.org"
	sftpLogin = sftpUser + "@" + sftpHost
)

// withLogin is an invented address with user and password, built at run time.
func withLogin(scheme, host string) string {
	return (&url.URL{Scheme: scheme, User: url.UserPassword("demo", "pw"), Host: host, Path: "/"}).String()
}

// invented makes a secret value at run time, so no test holds a constant that looks like a real one.
func invented(t *testing.T) string {
	t.Helper()
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b[:])
}

func TestParseArgsReadsEachKindAndArgsWritesItBack(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		settings []string
		repo     string
	}{
		{"local", []string{"path=/srv/backup"}, "/srv/backup"},
		{"sftp", []string{"host=" + sftpHost, "user=" + sftpUser, "auth=key", "path=backups/host1"}, "sftp:" + sftpLogin + ":backups/host1"},
		{"sftp", []string{"host=192.0.2.10", "port=23", "user=demo", "auth=password", "path=/data"}, "sftp:demo@192.0.2.10:/data"},
		{"s3", []string{"endpoint=https://s3.example.com", "bucket=demo-backups", "path=host1"}, "s3:https://s3.example.com/demo-backups/host1"},
		{"s3", []string{"endpoint=http://s3.example.com:9000", "bucket=demo-backups"}, "s3:http://s3.example.com:9000/demo-backups"},
		{"rest", []string{"url=https://rest.example.net:8000/host1/", "user=demo"}, "rest:https://rest.example.net:8000/host1/"},
		{"rest", []string{"url=http://rest.example.net:8000"}, "rest:http://rest.example.net:8000"},
	} {
		got, err := ParseArgs(tc.kind, tc.settings)
		if err != nil {
			t.Errorf("%s %v: %v", tc.kind, tc.settings, err)
			continue
		}
		if got.Repository() != tc.repo {
			t.Errorf("%s: repository %q, want %q", tc.kind, got.Repository(), tc.repo)
		}
		args := got.Args()
		again, err := ParseArgs(args[0], args[1:])
		if err != nil || again != got {
			t.Errorf("%s: Args %v reads back as %+v, %v", tc.kind, args, again, err)
		}
	}
}

func TestParseArgsRefusesWhatCouldEscapeAnArgument(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		settings []string
	}{
		{"tape", nil},
		{"local", []string{"path=relative/dir"}},
		{"local", []string{"path=/"}},
		{"local", []string{"path=/srv/../etc"}},
		{"local", []string{"path=/srv/with space"}},
		{"local", []string{"path=/srv/a", "path=/srv/b"}},
		{"local", []string{"host=backup.example.org", "path=/srv/a"}},
		{"local", []string{"path"}},
		{"sftp", []string{"host=backup.example.org", "user=u1", "auth=key"}},
		{"sftp", []string{"host=-oProxyCommand=x", "user=u1", "auth=key", "path=b"}},
		{"sftp", []string{"host=backup.example.org", "user=u1 -i", "auth=key", "path=b"}},
		{"sftp", []string{"host=backup.example.org", "user=u1", "auth=agent", "path=b"}},
		{"sftp", []string{"host=backup.example.org", "user=u1", "auth=key", "path=../b"}},
		{"sftp", []string{"host=backup.example.org", "user=u1", "auth=key", "path=b", "port=70000"}},
		{"s3", []string{"endpoint=s3.example.com", "bucket=demo-backups"}},
		{"s3", []string{"endpoint=" + withLogin("https", "s3.example.com"), "bucket=demo-backups"}},
		{"s3", []string{"endpoint=https://s3.example.com/x", "bucket=demo-backups"}},
		{"s3", []string{"endpoint=https://s3.example.com", "bucket=Demo_Backups"}},
		{"s3", []string{"endpoint=https://s3.example.com", "bucket=demo-backups", "path=/abs"}},
		{"rest", []string{"url=" + withLogin("https", "rest.example.net")}},
		{"rest", []string{"url=ftp://rest.example.net/"}},
		{"rest", []string{"url=https://rest.example.net/?a=b"}},
	} {
		if got, err := ParseArgs(tc.kind, tc.settings); err == nil {
			t.Errorf("%s %v accepted as %+v", tc.kind, tc.settings, got)
		}
	}
	for _, name := range []string{"", "Offsite", "1st", "with space", "a.b", strings.Repeat("a", 33)} {
		if ValidName(name) {
			t.Errorf("name %q accepted", name)
		}
	}
}

func TestNewKeyIsLongRandomAndConfirmedByItsLastGroup(t *testing.T) {
	key, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^([a-z2-7]{4}-){7}[a-z2-7]{4}$`).MatchString(key) {
		t.Fatalf("key %q", key)
	}
	if other, _ := NewKey(); other == key {
		t.Fatal("two keys are the same")
	}
	if ConfirmPart(key) != key[len(key)-4:] || ConfirmPart("abcdefgh") != "efgh" {
		t.Fatalf("confirm part of %q is %q", key, ConfirmPart(key))
	}
}

func TestParseInputRefusesAKeyThatWasNotConfirmed(t *testing.T) {
	key, _ := NewKey()
	for _, input := range []string{
		`{"key":"` + key + `"}`,
		`{"key":"` + key + `","confirm":""}`,
		`{"key":"` + key + `","confirm":"zzzz"}`,
		`{"key":"` + key + `","confirm":"` + key + `"}`,
	} {
		if _, err := ParseInput([]byte(input)); !errors.Is(err, ErrNotConfirmed) {
			t.Errorf("%s: %v", strings.Replace(input, key, "<key>", 1), err)
		}
	}
	if _, err := ParseInput([]byte(`{"key":"short","confirm":"short"}`)); err == nil {
		t.Error("a short key was accepted")
	}
	if _, err := ParseInput([]byte(`{"key":"` + key + `","confirm":"` + ConfirmPart(key) + `","extra":1}`)); err == nil {
		t.Error("an unknown field was accepted")
	}
	in, err := ParseInput([]byte(`{"key":"` + key + `","confirm":"` + ConfirmPart(key) + `"}`))
	if err != nil || in.Key != key {
		t.Fatalf("%+v %v", in, err)
	}
}

func TestAccessContentHoldsTheSecretInTheFormItsReaderExpects(t *testing.T) {
	pw, id, secret := invented(t), invented(t), invented(t)
	sftpPW, _ := ParseArgs("sftp", []string{"host=backup.example.org", "user=u100", "auth=password", "path=b"})
	s3, _ := ParseArgs("s3", []string{"endpoint=https://s3.example.com", "bucket=demo-backups"})
	rest, _ := ParseArgs("rest", []string{"url=https://rest.example.net:8000/host1/", "user=demo"})
	local, _ := ParseArgs("local", []string{"path=/srv/backup"})
	for _, tc := range []struct {
		t    Target
		a    Access
		want string
	}{
		{sftpPW, Access{Password: pw}, pw + "\n"},
		{s3, Access{KeyID: id, SecretKey: secret}, "[default]\naws_access_key_id = " + id + "\naws_secret_access_key = " + secret + "\n"},
		{rest, Access{Password: pw}, "rest:https://demo:" + pw + "@rest.example.net:8000/host1/\n"},
		{local, Access{Password: pw}, ""},
	} {
		got, err := AccessContent(tc.t, tc.a)
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: %q %v", tc.t.Kind, got, err)
		}
	}
	for _, tc := range []struct {
		t Target
		a Access
	}{
		{sftpPW, Access{}}, {sftpPW, Access{Password: "two\nlines"}}, {s3, Access{KeyID: id}}, {s3, Access{KeyID: "a b", SecretKey: secret}}, {rest, Access{}},
	} {
		if _, err := AccessContent(tc.t, tc.a); err == nil {
			t.Errorf("%s %+v accepted", tc.t.Kind, tc.a)
		}
	}
}

func TestResticRunsInAUnitThatReadsTheSecretsFromItsCredentialFolder(t *testing.T) {
	sftpKey, _ := ParseArgs("sftp", []string{"host=backup.example.org", "port=23", "user=u100", "auth=key", "path=backups"})
	got := ResticArgv("offsite", sftpKey, "init", "init")
	dir := "/run/credentials/qhost-backup-offsite-init.service/"
	want := []string{"systemd-run", "--quiet", "--pipe", "--wait", "--collect", "--unit=qhost-backup-offsite-init",
		"--property=LoadCredentialEncrypted=qhost-backup-offsite.key:/etc/credstore.encrypted/qhost-backup-offsite.key",
		"--property=LoadCredentialEncrypted=qhost-backup-offsite.access:/etc/credstore.encrypted/qhost-backup-offsite.access",
		"--", "restic", "--no-cache", "--password-file", dir + "qhost-backup-offsite.key", "--repo", "sftp:" + sftpLogin + ":backups",
		"--option", "sftp.command=ssh -p 23 -i " + dir + "qhost-backup-offsite.access -o IdentitiesOnly=yes -o BatchMode=yes " +
			"-o StrictHostKeyChecking=accept-new " + sftpLogin + " -s sftp",
		"init"}
	if !slices.Equal(got, want) {
		t.Fatalf("sftp:\n got  %q\n want %q", got, want)
	}

	s3, _ := ParseArgs("s3", []string{"endpoint=https://s3.example.com", "bucket=demo-backups"})
	got = ResticArgv("cloud", s3, "check", "cat", "config")
	if !slices.Contains(got, "--setenv=AWS_SHARED_CREDENTIALS_FILE=/run/credentials/qhost-backup-cloud-check.service/qhost-backup-cloud.access") ||
		!slices.Contains(got, "s3:https://s3.example.com/demo-backups") {
		t.Fatalf("s3: %q", got)
	}
	rest, _ := ParseArgs("rest", []string{"url=https://rest.example.net/", "user=demo"})
	got = ResticArgv("rest", rest, "check", "cat", "config")
	if i := slices.Index(got, "--repository-file"); i < 0 || got[i+1] != "/run/credentials/qhost-backup-rest-check.service/qhost-backup-rest.access" ||
		slices.Contains(got, "--repo") {
		t.Fatalf("rest: %q", got)
	}
	local, _ := ParseArgs("local", []string{"path=/srv/backup"})
	got = ResticArgv("disk", local, "init", "init")
	if slices.ContainsFunc(got, func(a string) bool { return strings.Contains(a, ".access") }) || !slices.Contains(got, "/srv/backup") {
		t.Fatalf("local: %q", got)
	}
}

func TestSpaceIsMeasuredWhereTheTargetHasOne(t *testing.T) {
	local, _ := ParseArgs("local", []string{"path=/srv/backup"})
	if got := SpaceArgv("disk", local); !slices.Equal(got, []string{"df", "-h", "--output=size,used,avail,target", "/srv/backup"}) {
		t.Errorf("local: %q", got)
	}
	sftpPW, _ := ParseArgs("sftp", []string{"host=backup.example.org", "user=u100", "auth=password", "path=backups"})
	got := strings.Join(SpaceArgv("box", sftpPW), " ")
	dir := "/run/credentials/qhost-backup-box-space.service/"
	if !strings.Contains(got, "--property=SetCredential=sftp-batch:df -h backups -- sshpass -f "+dir+"qhost-backup-box.access sftp -b "+dir+"sftp-batch -P 22") ||
		strings.Contains(got, ".key") {
		t.Errorf("sftp: %s", got)
	}
	s3, _ := ParseArgs("s3", []string{"endpoint=https://s3.example.com", "bucket=demo-backups"})
	if SpaceArgv("cloud", s3) != nil {
		t.Error("s3 has a space command")
	}
}

func TestStateRefusesAnotherFormatAndBadTargets(t *testing.T) {
	local, _ := ParseArgs("local", []string{"path=/srv/backup"})
	data, err := NewState().With("disk", &local).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	st, err := ParseState(data)
	if err != nil || st.Targets["disk"] != local || !strings.Contains(string(data), `"format": 1`) {
		t.Fatalf("%s: %+v %v", data, st, err)
	}
	for _, bad := range []string{
		`{"format":2,"targets":{}}`,
		`{"targets":{}}`,
		`{"format":1,"targets":{"disk":{"kind":"local","path":"relative"}}}`,
		`{"format":1,"targets":{"Disk":{"kind":"local","path":"/srv"}}}`,
		`{"format":1,"targets":{},"secret":"x"}`,
	} {
		if _, err := ParseState([]byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if st, err := ParseState(nil); err != nil || len(st.Targets) != 0 {
		t.Errorf("empty: %+v %v", st, err)
	}
}
