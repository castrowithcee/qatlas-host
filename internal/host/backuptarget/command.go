package backuptarget

import (
	"strconv"
	"strings"
)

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

// unitRun is the start of a systemd-run call that runs one program in the transient unit qhost-backup-<name>-<job>
// with the output on the caller's terminal. systemd decrypts the credentials of the target into the private
// credential folder of the unit, which the second value names, and removes them when the unit ends.
func unitRun(name, job string, t Target, key bool) ([]string, string) {
	unit := credentialPrefix + name + "-" + job
	dir := CredentialFolder(unit + ".service")
	argv := []string{"systemd-run", "--quiet", "--pipe", "--wait", "--collect", "--unit=" + unit}
	creds := LoadCredentials(name, t)
	if !key {
		creds = creds[1:]
	}
	for _, c := range creds {
		argv = append(argv, "--property=LoadCredentialEncrypted="+c)
	}
	for _, e := range ResticEnv(name, t, dir) {
		argv = append(argv, "--setenv="+e)
	}
	return argv, dir
}

// CredentialFolder is the private folder in which systemd decrypts the credentials of the unit, in memory and for
// the unit only.
func CredentialFolder(unit string) string { return unitCredentialRoot + unit + "/" }

// LoadCredentials are the values of LoadCredentialEncrypted= that a unit running restic against the target needs:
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

// ResticEnv is the environment restic needs for the target with the credentials in the folder dir: S3 takes the
// access key from the credentials file the environment names.
func ResticEnv(name string, t Target, dir string) []string {
	if t.Kind == KindS3 {
		return []string{"AWS_SHARED_CREDENTIALS_FILE=" + dir + AccessCredential(name)}
	}
	return nil
}

// ResticArgv runs restic with the arguments sub against the target, in the unit of the job, without a cache.
func ResticArgv(name string, t Target, job string, sub ...string) []string {
	argv, dir := unitRun(name, job, t, true)
	argv = append(argv, "--")
	argv = append(argv, Restic(name, t, dir, "")...)
	return append(argv, sub...)
}

// Restic is restic against the target with the credentials in the folder dir, with its cache in cacheDir or, when
// that is empty, without a cache. restic reads the key from its password file and a REST server with a user from
// its repository file; SFTP logs in through an ssh command with the private key or, for a password, through
// sshpass, which reads it from its file.
func Restic(name string, t Target, dir, cacheDir string) []string {
	argv := []string{"restic", "--no-cache"}
	if cacheDir != "" {
		argv = []string{"restic", "--cache-dir", cacheDir}
	}
	argv = append(argv, "--password-file", dir+KeyCredential(name))
	if t.Kind == KindREST && t.User != "" {
		argv = append(argv, "--repository-file", dir+AccessCredential(name))
	} else {
		argv = append(argv, "--repo", t.Repository())
	}
	if t.Kind == KindSFTP {
		ssh := append(sshpass(t, dir+AccessCredential(name)), "ssh", "-p", strconv.Itoa(t.Port))
		ssh = append(append(ssh, sshOptions(t, dir+AccessCredential(name))...), t.User+"@"+t.Host, "-s", "sftp")
		argv = append(argv, "--option", "sftp.command="+strings.Join(ssh, " "))
	}
	return argv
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
