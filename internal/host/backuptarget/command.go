package backuptarget

import "strconv"

const (
	// CredentialDir holds the encrypted credentials of the targets, as systemd looks for them; root only, 0700.
	CredentialDir = "/etc/credstore.encrypted"

	credentialPrefix   = "qhost-backup-"
	unitCredentialRoot = "/run/credentials/"
	sftpBatch          = "sftp-batch"
)

// KeyCredential is the name of the encrypted key of the backups of a target, the name of its file and the name
// systemd checks when it decrypts it.
func KeyCredential(name string) string { return credentialPrefix + name + ".key" }

// AccessCredential is the name of the encrypted access to a target.
func AccessCredential(name string) string { return credentialPrefix + name + ".access" }

// CredentialPath is the file of a credential.
func CredentialPath(cred string) string { return CredentialDir + "/" + cred }

// EncryptArgv encrypts standard input into the credential file; the secret is never an argument.
func EncryptArgv(cred string) []string {
	return []string{"systemd-creds", "encrypt", "--name=" + cred, "-", CredentialPath(cred)}
}

// DecryptArgv writes the plain credential to standard output.
func DecryptArgv(cred string) []string {
	return []string{"systemd-creds", "decrypt", "--name=" + cred, CredentialPath(cred), "-"}
}

// UnitName is the transient unit that runs a job against the target.
func UnitName(name, job string) string { return credentialPrefix + name + "-" + job }

// StopArgv stops the units of the job of every target. Without one it succeeds, unlike a stop by the full name.
func StopArgv(job string) []string {
	return []string{"systemctl", "stop", UnitName("*", job) + ".service"}
}

// unitRun is the start of a systemd-run call that runs one program in the transient unit of the job with the output on
// the caller's terminal. systemd decrypts the credentials of the target into the private credential folder of the unit,
// which the second value names, and removes them when the unit ends.
func unitRun(name, job string, t Target, key bool) ([]string, string) {
	unit := UnitName(name, job)
	dir := CredentialFolder(unit + ".service")
	argv := []string{"systemd-run", "--quiet", "--pipe", "--wait", "--collect", "--unit=" + unit}
	creds := LoadCredentials(name, t)
	if !key {
		creds = creds[1:]
	}
	for _, c := range creds {
		argv = append(argv, "--property=LoadCredentialEncrypted="+c)
	}
	return argv, dir
}

// CredentialFolder is the private folder in which systemd decrypts the credentials of the unit, in memory and for
// the unit only.
func CredentialFolder(unit string) string { return unitCredentialRoot + unit + "/" }

// LoadCredentials are the values of LoadCredentialEncrypted= that a unit running the tool against the target needs:
// the key of the backups first, then the access where the target needs one.
func LoadCredentials(name string, t Target) []string {
	creds := []string{KeyCredential(name)}
	if t.NeedsAccess() {
		creds = append(creds, AccessCredential(name))
	}
	for i, c := range creds {
		creds[i] = c + ":" + CredentialPath(c)
	}
	return creds
}

// UnitArgv runs the command that op makes of the repository of the target in the transient unit of the job, without
// a cache; borg keeps its cache in the private /tmp of the unit, which goes with it.
func UnitArgv(name string, t Target, job string, op func(Repo) []string) []string {
	argv, dir := unitRun(name, job, t, true)
	r := Repo{Name: name, Target: t, Dir: dir}
	for _, e := range r.Env() {
		argv = append(argv, "--setenv="+e)
	}
	if t.Program() == ToolBorg {
		argv = append(argv, "--property=PrivateTmp=yes")
	}
	return append(append(argv, "--"), op(r)...)
}

// SpaceArgv shows the free space at the target: df for a local folder, the df of sftp on an SFTP server. S3 and a
// REST server report none, so it returns nil for them.
func SpaceArgv(name string, t Target) []string {
	switch t.Kind {
	case KindLocal:
		return []string{"df", "-h", "--output=size,used,avail,target", t.Path}
	case KindSFTP:
		argv, dir := unitRun(name, "space", t, false)
		argv = append(argv, "--property=SetCredential="+sftpBatch+":df -h "+t.Path, "--")
		argv = append(append(argv, sshpass(t, dir+AccessCredential(name))...), "sftp", "-b", dir+sftpBatch, "-P", strconv.Itoa(t.Port))
		return append(append(argv, sshOptions(t, dir+AccessCredential(name))...), t.User+"@"+t.Host)
	}
	return nil
}

func sshpass(t Target, file string) []string {
	if t.Auth == AuthPassword {
		return []string{"sshpass", "-f", file}
	}
	return nil
}

// sshOptions trust the host key the server shows first and keep it in the known hosts of root, then refuse a
// changed one.
func sshOptions(t Target, file string) []string {
	if t.Auth == AuthPassword {
		return []string{"-o", "PubkeyAuthentication=no", "-o", "StrictHostKeyChecking=accept-new"}
	}
	return []string{"-i", file, "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new"}
}
