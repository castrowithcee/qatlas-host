package hostchange

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io/fs"
	"math/big"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"time"
)

func demoCert(t *testing.T) (asPEM, asDER string) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Demo Root CA"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Date(2090, 1, 2, 0, 0, 0, 0, time.UTC), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), string(der)
}

func TestParseCertsTakesOnlyCertificates(t *testing.T) {
	asPEM, asDER := demoCert(t)
	private := "-----BEGIN " + "PRIVATE KEY-----\n"
	for name, c := range map[string]struct {
		backend, data string
		ok            bool
	}{
		"pem": {"apt", asPEM, true}, "der on dnf": {"dnf", asDER, true}, "der on apt": {"apt", asDER, false},
		"with a key": {"dnf", asPEM + private, false}, "text": {"dnf", "hello", false}, "broken block": {"apt", asPEM + "-----BEGIN CERTIFICATE-----\n", false},
		"with a comment": {"apt", "Demo Root CA\n" + asPEM, true}, "two": {"dnf", asPEM + asPEM, true},
		"hidden block": {"dnf", "x" + asPEM + asPEM, false}, "format of p11-kit": {"dnf", "[p11-kit-object-v1]\n" + asPEM, false},
	} {
		if _, problem := parseCerts(c.backend, []byte(c.data)); (problem == "") != c.ok {
			t.Errorf("%s: %q", name, problem)
		}
	}
	for p, ok := range map[string]bool{
		"/usr/local/share/ca-certificates/demo/own.crt": true, "/usr/local/share/ca-certificates/own.pem": false,
		"/usr/local/share/ca-certificates/.hidden.crt": false, "/etc/pki/ca-trust/source/anchors/own.crt": false,
	} {
		if got := certPathProblem("apt", p) == ""; got != ok {
			t.Errorf("%s: %v", p, got)
		}
	}
}

func TestRestoreServicesOffersAuthoritiesOnlyByChoice(t *testing.T) {
	asPEM, _ := demoCert(t)
	const folder = "/usr/local/share/ca-certificates"
	own, link, key := folder+"/own.crt", folder+"/link.crt", folder+"/key.crt"
	newServicesWorld(t, map[string]string{own: asPEM, link + "->": "/etc/shadow", key: asPEM + "PRIVATE KEY"})
	checks, err := CheckRestoreServices(context.Background(), "disk", "0123abcd")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range checks {
		notes := strings.Join(c.Notes, " ")
		switch c.Path {
		case own:
			if c.Group != ServiceGroupCA || !c.Off || c.Problem != "" || !strings.Contains(notes, "Demo Root CA, valid until 2090-01-02") {
				t.Errorf("%+v", c)
			}
		case link, key:
			if c.Problem == "" {
				t.Errorf("%+v", c)
			}
		}
	}
}

func TestRestoreServicesBringsAChosenAuthority(t *testing.T) {
	asPEM, _ := demoCert(t)
	const own = "/usr/local/share/ca-certificates/own.crt"
	w := newServicesWorld(t, map[string]string{own: asPEM})
	// The command of the store puts what lies in the folder into the bundle.
	program := restoreRun
	restoreRun = func(ctx context.Context, argv []string) ([]byte, error) {
		if argv[0] != "update-ca-certificates" {
			return program(ctx, argv)
		}
		w.ran = append(w.ran, argv[0])
		w.write(t, "/etc/ssl/certs/ca-certificates.crt", w.content(t, own))
		return nil, nil
	}
	if o := w.services(t, own)[own]; o.Status != RestoreApplied || !slices.Contains(w.ran, "update-ca-certificates") {
		t.Errorf("%+v %v", o, w.ran)
	}
	if fi, err := os.Stat(path.Join(w.root, own)); err != nil || fi.Mode().Perm() != fs.FileMode(0o644) {
		t.Errorf("%v %v", fi, err)
	}
	w.ran = nil
	if o := w.services(t, own)[own]; o.Status != RestorePresent || len(w.ran) != 0 {
		t.Errorf("second run: %+v %v", o, w.ran)
	}
}

func TestRestoreServicesTakesAnAuthorityBackWhenTheStoreIsNotRebuilt(t *testing.T) {
	asPEM, _ := demoCert(t)
	const own = "/usr/local/share/ca-certificates/own.crt"
	w := newServicesWorld(t, map[string]string{own: asPEM})
	w.fail["update-ca-certificates"] = true
	if o := w.services(t, own)[own]; o.Status != RestoreSkipped || !strings.Contains(o.Reason, "not rebuilt") {
		t.Errorf("%+v", o)
	}
	if _, err := os.Lstat(path.Join(w.root, own)); err == nil {
		t.Error("the certificate stayed")
	}
}
