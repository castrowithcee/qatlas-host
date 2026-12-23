package hostchange

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Own certificate authorities. Each is a trust anchor, so it comes only by choice, only as a certificate and only into
// the folder that the trust store of this system reads.

// certStore is where a system keeps its own authorities and how it makes them count.
type certStore struct {
	folder string
	// bundle is the file of all authorities that update builds.
	bundle string
	update []string
}

// certStores are the stores by package manager.
var certStores = map[string]certStore{
	"apt": {"/usr/local/share/ca-certificates", "/etc/ssl/certs/ca-certificates.crt", []string{"update-ca-certificates"}},
	"dnf": {"/etc/pki/ca-trust/source/anchors", "/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem", []string{"update-ca-trust", "extract"}},
}

const (
	maxSubject = 200
	reasonCA   = "a trust anchor: this server then trusts every certificate that it signs, only on your choice"
)

var certName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+-]{0,120}$`)

// certEntry reports a path in a folder of own authorities of either family.
func certEntry(p string) bool {
	for _, s := range certStores {
		if p != s.folder && lexicallyUnder(s.folder, p) {
			return true
		}
	}
	return false
}

// certPathProblem says why the certificate at p cannot go to the store of this system, empty when it can.
func certPathProblem(backend, p string) string {
	s, ok := certStores[backend]
	rel, under := strings.CutPrefix(p, s.folder+"/")
	if !ok || !under {
		return "this server reads no certificate authorities there"
	}
	names := strings.Split(rel, "/")
	switch {
	case slices.ContainsFunc(names, func(n string) bool { return !certName.MatchString(n) }):
		return "its name is not usable for a certificate"
	case backend == "apt" && path.Ext(p) != ".crt":
		return "update-ca-certificates reads only names that end in .crt"
	case backend == "dnf" && len(names) > 1:
		return "this server reads no certificate authorities there"
	}
	return ""
}

// parseCerts are the certificates of a file, or why it is none that the store of this system takes.
func parseCerts(backend string, data []byte) ([]*x509.Certificate, string) {
	const none = "it is no certificate in PEM or DER form"
	if bytes.Contains(data, []byte("PRIVATE KEY")) {
		return nil, "it holds a private key, which never goes into the trust store"
	}
	var out []*x509.Certificate
	rest := data
	for {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			break
		}
		c, err := x509.ParseCertificate(block.Bytes)
		if block.Type != "CERTIFICATE" || err != nil {
			return nil, none
		}
		out = append(out, c)
	}
	switch {
	// The tools of the system find a block that does not begin its line, which Decode passes over, and p11-kit reads
	// its own format out of any file: neither may add what the entry does not name.
	case bytes.Count(data, []byte("-----BEGIN")) != len(out), bytes.Contains(data, []byte("[p11-kit")):
		return nil, none
	case len(out) > 0:
		return out, ""
	}
	c, err := x509.ParseCertificate(data)
	switch {
	case err != nil:
		return nil, none
	case backend == "apt":
		return nil, "it is in DER form, and update-ca-certificates takes only PEM"
	}
	return []*x509.Certificate{c}, ""
}

// certNote names the holder and the end of a certificate, which is foreign text.
func certNote(c *x509.Certificate) string {
	subject := strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, c.Subject.String())
	if r := []rune(subject); len(r) > maxSubject {
		subject = string(r[:maxSubject])
	}
	day := c.NotAfter.UTC().Format(time.DateOnly)
	if time.Now().After(c.NotAfter) {
		return fmt.Sprintf("subject %s, expired on %s", subject, day)
	}
	return fmt.Sprintf("subject %s, valid until %s", subject, day)
}

// checkCert reads the certificate of the entry out of the snapshot and fills in what a restore does with it.
func (f restoreFrom) checkCert(ctx context.Context, c *ServiceCheck, backend string, plain bool) error {
	if c.Problem != "" {
		return nil
	}
	if c.Problem = certPathProblem(backend, c.Path); c.Problem != "" {
		return nil
	}
	if !plain {
		c.Problem = "it is no plain file in the snapshot"
		return nil
	}
	data, ok, err := snapshotFile(ctx, f.name, f.target, f.snapshot, c.Path)
	switch {
	case errors.Is(err, ErrSourceTooLarge):
		c.Problem = "the file is too large"
		return nil
	case err != nil:
		return err
	case !ok:
		c.Problem = "the snapshot does not hold it"
		return nil
	}
	certs, problem := parseCerts(backend, data)
	if c.Problem = problem; problem != "" {
		return nil
	}
	for _, cert := range certs {
		c.Notes = append(c.Notes, certNote(cert))
	}
	if here, ok := hostFile(c.Path); ok && !bytes.Equal(here, data) {
		c.Problem = "a file of this name is here with other content"
	}
	return nil
}

// trusted reports whether the bundle of the store holds each of the certificates.
func (s certStore) trusted(certs []*x509.Certificate) bool {
	data, _ := hostFile(s.bundle)
	have := map[string]bool{}
	for {
		var block *pem.Block
		if block, data = pem.Decode(data); block == nil {
			break
		}
		have[string(block.Bytes)] = true
	}
	return !slices.ContainsFunc(certs, func(c *x509.Certificate) bool { return !have[string(c.Raw)] })
}

// restoreCerts adds the chosen authorities and rebuilds the trust store of this system.
func (s *serviceRestore) restoreCerts(ctx context.Context, entries []string) error {
	store := certStores[s.backend]
	var take []string
	for _, p := range entries {
		if reason := certPathProblem(s.backend, p); reason != "" {
			s.done(p, RestoreSkipped, reason)
		} else {
			take = append(take, p)
		}
	}
	if len(take) == 0 {
		return nil
	}
	rules := copyRules{leaveOut: plainFiles, noRights: func(string) bool { return true }}
	if _, err := s.fetch(ctx, store.folder, rules); err != nil {
		return err
	}
	for _, p := range take {
		if err := ctx.Err(); err != nil {
			return err
		}
		s.restoreCert(ctx, store, p)
	}
	return nil
}

func (s *serviceRestore) restoreCert(ctx context.Context, store certStore, p string) {
	from := unpackStage + p
	fi, err := os.Lstat(from)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxRestoreFile {
		s.done(p, RestoreSkipped, "the snapshot does not hold it as a plain file of a certificate's size")
		return
	}
	data, err := os.ReadFile(from)
	if err != nil {
		s.done(p, RestoreSkipped, err.Error())
		return
	}
	certs, problem := parseCerts(s.backend, data)
	if problem != "" {
		s.done(p, RestoreSkipped, problem)
		return
	}
	if err := errors.Join(restoreChown(from, 0, 0), os.Chmod(from, fs.FileMode(0o644))); err != nil {
		s.done(p, RestoreSkipped, err.Error())
		return
	}
	placed, err := s.takeOver(ctx, p, nil)
	if err != nil || len(placed.conflicts) > 0 || len(placed.paths) == 0 && store.trusted(certs) {
		s.report(p, placed, err)
		return
	}
	if out, uerr := restoreRun(ctx, store.update); uerr != nil {
		reason := "the trust store was not rebuilt: " + oneLine(string(out)+" "+uerr.Error())
		if terr := s.takeBack(placed); terr != nil {
			reason += "; " + terr.Error()
		}
		s.done(p, RestoreSkipped, reason)
		return
	}
	s.done(p, RestoreApplied, "this server trusts it now")
}
