package hostservice

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

const (
	// profileSourceKey names the seed of the deploy key of the profile source in the credential store.
	profileSourceKey = "profile-source-key"
	// profileSourceDir holds the copy of a remote source, the confirmed host key and, during a fetch, the deploy key.
	profileSourceDir = "profile-source"
	// maxProfileFiles bounds the files of a source that are read; maxProfileProblem a text about one of them.
	maxProfileFiles   = 100
	maxProfileProblem = 300
)

// profileRepo is what the service reads from a repository; *gitrepo.Repo satisfies it.
type profileRepo interface {
	Fetch(ctx context.Context) error
	RemoteURL(ctx context.Context) (string, error)
	RemoteHead(ctx context.Context) (string, error)
	FilesAt(ctx context.Context, commit string) ([]gitrepo.TreeFile, error)
	FileAt(ctx context.Context, commit, path string) ([]byte, error)
}

// profileGit opens and clones repositories. Tests replace it, because git reaches no server there.
type profileGit struct {
	open  func(cfg gitrepo.Config, dir string) (profileRepo, error)
	clone func(ctx context.Context, cfg gitrepo.Config, url, dir string) error
}

var systemProfileGit = profileGit{
	open: func(cfg gitrepo.Config, dir string) (profileRepo, error) { return gitrepo.Open(cfg, dir) },
	clone: func(ctx context.Context, cfg gitrepo.Config, url, dir string) error {
		_, err := gitrepo.Clone(ctx, cfg, url, dir)
		return err
	},
}

func (p *profileSource) path(name string) string {
	return filepath.Join(p.stateDir, profileSourceDir, name)
}

func (p *profileSource) knownHosts() string { return p.path("known_hosts") }
func (p *profileSource) keyFile() string    { return p.path("key") }
func (p *profileSource) copyDir() string    { return p.path("repo") }

// cloneDir is where a clone is made before it takes the place of copyDir, so that an aborted one never counts.
func (p *profileSource) cloneDir() string { return p.path("repo.new") }

func (p *profileSource) gitConfig(local bool) gitrepo.Config {
	if local {
		return gitrepo.Config{Local: true}
	}
	return gitrepo.Config{KeyFile: p.keyFile(), KnownHosts: p.knownHosts()}
}

// repo opens the repository that holds the last state: the folder itself, or the copy of the remote one.
func (p *profileSource) repo(rec profileSourceRecord) (profileRepo, error) {
	if rec.Local {
		return p.git.open(p.gitConfig(true), rec.Source)
	}
	return p.git.open(p.gitConfig(false), p.copyDir())
}

// refresh brings the copy of a remote source up to date. A local one is read where it lies.
func (p *profileSource) refresh(ctx context.Context, rec profileSourceRecord) error {
	if rec.Local {
		return localProblem(rec.Source)
	}
	defer p.removeKeyFile()
	if err := p.writeKeyFile(); err != nil {
		return err
	}
	if repo, err := p.repo(rec); err == nil {
		if url, err := repo.RemoteURL(ctx); err == nil && url == rec.Source {
			// A branch that was renamed on the server leaves a copy that only a new clone can replace.
			if err := repo.Fetch(ctx); err == nil || !strings.Contains(err.Error(), "couldn't find remote ref") {
				return err
			}
		}
	}
	if err := os.RemoveAll(p.cloneDir()); err != nil {
		return err
	}
	if err := p.git.clone(ctx, p.gitConfig(false), rec.Source, p.cloneDir()); err != nil {
		_ = os.RemoveAll(p.cloneDir())
		return err
	}
	if err := os.RemoveAll(p.copyDir()); err != nil {
		return err
	}
	return os.Rename(p.cloneDir(), p.copyDir())
}

// read brings rec to the state of the source now. It changes nothing in rec when it fails.
func (p *profileSource) read(ctx context.Context, rec *profileSourceRecord) error {
	if err := p.refresh(ctx, *rec); err != nil {
		return err
	}
	repo, err := p.repo(*rec)
	if err != nil {
		return err
	}
	commit, err := repo.RemoteHead(ctx)
	if err != nil {
		if !rec.Local {
			// The copy of a repository that was empty is on no branch of the server; the next read clones again.
			_ = os.RemoveAll(p.copyDir())
		}
		return err
	}
	// The files of a commit never change; what fits can, but only with another version of this program.
	if commit == rec.Commit && commit == p.checked {
		return nil
	}
	tree, err := repo.FilesAt(ctx, commit)
	if err != nil {
		return err
	}
	pick, skipped := pickProfiles(tree)
	items := make([]profileSourceItem, len(pick))
	for i, f := range pick {
		if items[i], err = readProfileItem(ctx, repo, commit, f); err != nil {
			return err
		}
	}
	rec.Commit, rec.Files, rec.Skipped, p.checked = commit, items, skipped, commit
	return nil
}

// pickProfiles returns the YAML files that can be profiles, sorted, and counts those left out.
func pickProfiles(tree []gitrepo.TreeFile) (pick []gitrepo.TreeFile, skipped int) {
	for _, f := range tree {
		if !strings.HasSuffix(f.Path, ".yaml") && !strings.HasSuffix(f.Path, ".yml") {
			continue
		}
		if !f.Regular || !profile.ValidRepoPath(f.Path) {
			skipped++
			continue
		}
		pick = append(pick, f)
	}
	slices.SortFunc(pick, func(a, b gitrepo.TreeFile) int { return strings.Compare(a.Path, b.Path) })
	if len(pick) > maxProfileFiles {
		skipped += len(pick) - maxProfileFiles
		pick = pick[:maxProfileFiles]
	}
	return pick, skipped
}

func readProfileItem(ctx context.Context, repo profileRepo, commit string, f gitrepo.TreeFile) (profileSourceItem, error) {
	item := profileSourceItem{Path: f.Path}
	if f.Size > profile.MaxBytes {
		item.Problem = fmt.Sprintf("the file is larger than %d KiB", profile.MaxBytes>>10)
		return item, nil
	}
	data, err := repo.FileAt(ctx, commit, f.Path)
	if err != nil {
		return item, err
	}
	item.SHA256 = sha256Hex(data)
	item.Problem = profileProblem(data)
	item.Fits = item.Problem == ""
	return item, nil
}

// profileProblem says why data does not fit as a stored profile, without any value of it; empty means it fits.
func profileProblem(data []byte) string {
	err := profile.CheckStored(data)
	if err == nil {
		return ""
	}
	text := maskText(err.Error())
	if r := []rune(text); len(r) > maxProfileProblem {
		text = string(r[:maxProfileProblem]) + "..."
	}
	return text
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// deployKey reads the key of the source from the credential store.
func (p *profileSource) deployKey() (ed25519.PrivateKey, error) {
	if p.vault == nil {
		return nil, errVaultOff
	}
	text, err := p.vault.Value(profileSourceKey)
	if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, credentials.ErrNotFound
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

func (p *profileSource) makeDeployKey() (ed25519.PrivateKey, error) {
	if p.vault == nil {
		return nil, errVaultOff
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return key, p.vault.Set(profileSourceKey, base64.StdEncoding.EncodeToString(key.Seed()))
}

func publicKeyLine(key ed25519.PrivateKey) (string, error) {
	pub, err := ssh.NewPublicKey(key.Public())
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " qhost-profiles", nil
}

// writeKeyFile puts the deploy key into a private file for the one call of git that follows; ssh takes it from
// nowhere else. The caller removes it again.
func (p *profileSource) writeKeyFile() error {
	key, err := p.deployKey()
	if err != nil {
		return err
	}
	block, err := ssh.MarshalPrivateKey(key, "qhost-profiles")
	if err != nil {
		return err
	}
	data := pem.EncodeToMemory(block)
	defer clear(data)
	p.removeKeyFile()
	return configfile.WriteNewPrivateFile(p.keyFile(), data)
}

func (p *profileSource) removeKeyFile() {
	if err := os.Remove(p.keyFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		p.log.Error("the deploy key of the profile source cannot be removed from its file", "error", err)
	}
}

// localProblem says why the service cannot read the repository at path and what to do, nil when it can. The service
// never changes its owner or permissions.
func localProblem(path string) error {
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrPermission):
		dir := closedFolder(path)
		return fmt.Errorf("the host service runs as the user qhost, who may not pass the folder %s. Allow it, for example with "+
			"'sudo setfacl -m u:qhost:x %s', or keep the repository in another place; qhost changes no permissions of it", dir, dir)
	case err != nil && (strings.HasPrefix(path, "/tmp/") || strings.HasPrefix(path, "/var/tmp/")):
		return fmt.Errorf("the host service sees no folder %s: it has a temporary folder of its own, so keep the repository in another place", path)
	case err != nil:
		return fmt.Errorf("there is no folder %s on this host", path)
	case !fi.IsDir():
		return fmt.Errorf("%s is not a folder", path)
	}
	dir := gitDirOf(path)
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); dir == path && errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the folder %s holds no Git repository", path)
	}
	if entry := firstUnreadable(dir); entry != "" {
		return fmt.Errorf("the host service runs as the user qhost, who may not read %s. Allow it, for example with "+
			"'sudo setfacl -R -m u:qhost:rX %s', or keep the repository in another place; qhost changes no permissions of it", entry, path)
	}
	return nil
}

// closedFolder is the first folder from the root on the way to path that cannot be passed.
func closedFolder(path string) string {
	dir := "/"
	for _, part := range strings.Split(strings.Trim(path, "/"), "/") {
		next := filepath.Join(dir, part)
		if _, err := os.Stat(next); err != nil {
			break
		}
		dir = next
	}
	return dir
}

// firstUnreadable is the first entry below dir that this process may not read, empty when it may read all.
func firstUnreadable(dir string) string {
	blocked := ""
	_ = filepath.WalkDir(dir, func(entry string, d fs.DirEntry, err error) error {
		mode := uint32(4) // read
		switch {
		case d != nil && d.Type()&fs.ModeSymlink != 0:
			return nil
		case d != nil && d.IsDir():
			mode |= 1 // pass
		}
		if errors.Is(err, fs.ErrPermission) || errors.Is(syscall.Access(entry, mode), syscall.EACCES) {
			blocked = entry
			return fs.SkipAll
		}
		return nil
	})
	return blocked
}

// gitDirOf is the folder git keeps its data in: .git, or the folder itself for a bare repository.
func gitDirOf(path string) string {
	if dir := filepath.Join(path, ".git"); !errors.Is(syscall.Access(dir, 0), syscall.ENOENT) {
		return dir
	}
	return path
}

// sourceFailure words a failed read for a person. The text of git is foreign, so it is masked.
func sourceFailure(err error) string {
	text := maskText(err.Error())
	for _, c := range []struct {
		is  bool
		say string
	}{
		{errors.Is(err, credentials.ErrLocked), "the vault of the host service is locked, so its deploy key cannot be read; open it with 'sudo qhost vault unlock', then fetch again"},
		{errors.Is(err, credentials.ErrNotFound), "the deploy key is missing; set the source again with 'sudo qhost profile source set'"},
		{errors.Is(err, context.DeadlineExceeded), "git did not finish in time"},
		{errors.Is(err, gitrepo.ErrOutputLimit), "the repository has more files than qhost lists; use one that holds the profiles only"},
	} {
		if c.is {
			return c.say
		}
	}
	switch {
	case strings.Contains(text, "Permission denied"):
		return "the Git server refused the deploy key; enter the public key of 'qhost profile source key' on the Git platform with read access, then fetch again (" + text + ")"
	case strings.Contains(text, "Host key verification failed"), strings.Contains(text, "REMOTE HOST IDENTIFICATION HAS CHANGED"):
		return "the Git server does not show the confirmed host key any more; check why, and only then confirm the new one with 'sudo qhost profile source set' (" + text + ")"
	case strings.Contains(text, "git is not installed"):
		return "git is not installed on this host; install the package git, then fetch again"
	}
	return text
}
