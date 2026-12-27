package toolrelease

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"runtime"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/selfupdate"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const (
	// fetchTimeout bounds the whole download; the kit ends one without data after 30 seconds and limits every size.
	fetchTimeout = 10 * time.Minute
	// maxFile bounds one file of the tool.
	maxFile = 256 << 20
	// noVersion has every release count as older than the running program, since none is running: the kit then neither
	// leaves one out nor asks for an update over an earlier version first.
	noVersion = "v999999.0.0"
)

// APIBase is the GitHub API below which the repositories lie; only tests replace it.
var APIBase = "https://api.github.com/repos/"

// releaseVersion is the form of the version of a release.
var releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]{1,64})?$`)

// IsRelease says that Fetch can look for the version; a program built from a checkout has another one.
func IsRelease(version string) bool { return releaseVersion.MatchString(version) }

// Fetched is a release whose signature and checksum are verified.
type Fetched struct {
	Version string
	// Name is the file name of Archive.
	Name    string
	Archive []byte
	// Sums are the SHA-256 of the files to install, by entry.
	Sums map[string]string
}

// Fetch downloads and verifies a release. An empty version is the newest stable one, or the newest prerelease while there
// is no stable one. Nothing of it is returned without a valid signature.
func Fetch(ctx context.Context, rel recipe.Release, version string) (Fetched, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	c, err := client(rel)
	if err != nil {
		return Fetched{}, err
	}
	if version == "" {
		if version, err = newest(ctx, c); err != nil {
			return Fetched{}, fmt.Errorf("look for a release of %s: %w", rel.Program, err)
		}
	}
	target, err := c.Target(ctx, version)
	if err != nil {
		return Fetched{}, fmt.Errorf("release %s of %s: %w", version, rel.Program, err)
	}
	p, err := c.Prepare(ctx, target)
	if err != nil {
		return Fetched{}, fmt.Errorf("release %s of %s: %w", version, rel.Program, err)
	}
	out := Fetched{Version: version, Name: p.ArchiveName(), Archive: p.Archive(), Sums: map[string]string{}}
	files, err := unpack(out.Archive, Entries(rel))
	if err != nil {
		return Fetched{}, err
	}
	for entry, body := range files {
		out.Sums[entry] = sum(body)
	}
	return out, nil
}

func client(rel recipe.Release) (*selfupdate.Client, error) {
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		return nil, fmt.Errorf("there is no release of %s for %s", rel.Program, runtime.GOARCH)
	}
	c := &selfupdate.Client{
		RepositoryAPI: APIBase + rel.Repository, CurrentVersion: noVersion, MinimumVersion: "v0.0.1",
		ArchiveName: func(v string) string {
			return fmt.Sprintf("%s_%s_linux_%s.tar.gz", rel.Program, v, runtime.GOARCH)
		},
		UserAgent: "qhost", Namespace: rel.Namespace, SignatureAsset: "checksums.txt.sig", ProgramName: rel.Program,
		// The kit asks for them, but nothing is installed through it.
		TransitionArgs: []string{"none"},
	}
	for _, m := range rel.Man {
		c.Companions = append(c.Companions, selfupdate.Companion{Entry: "share/man/man1/" + m})
	}
	for _, line := range rel.Keys {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil {
			return nil, err
		}
		c.TrustedKeys = append(c.TrustedKeys, key)
	}
	return c, nil
}

// newest is the version of the newest stable release, else of the newest prerelease.
func newest(ctx context.Context, c *selfupdate.Client) (string, error) {
	list, err := c.List(ctx)
	if err != nil {
		return "", err
	}
	for _, e := range list {
		if !e.Prerelease {
			return e.Version, nil
		}
	}
	if len(list) == 0 {
		return "", errors.New("the repository has no complete, signed release for this system")
	}
	return list[0].Version, nil
}

// unpack returns the entries of a verified archive, whose paths the kit has checked.
func unpack(archive []byte, entries []string) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("open the archive: %w", err)
	}
	defer gz.Close()
	want, out := map[string]bool{}, map[string][]byte{}
	for _, e := range entries {
		want[e] = true
	}
	for r := tar.NewReader(gz); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read the archive: %w", err)
		}
		name := strings.TrimPrefix(h.Name, "./")
		if !want[name] || h.Typeflag != tar.TypeReg {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(r, maxFile+1))
		if err != nil {
			return nil, fmt.Errorf("read the archive: %w", err)
		}
		if len(body) > maxFile {
			return nil, fmt.Errorf("%s in the archive is too large", name)
		}
		out[name] = body
	}
	for _, e := range entries {
		if len(out[e]) == 0 {
			return nil, fmt.Errorf("the archive has no %s", e)
		}
	}
	return out, nil
}

func sum(body []byte) string {
	s := sha256.Sum256(body)
	return hex.EncodeToString(s[:])
}
