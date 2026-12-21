package handover

import (
	"bytes"
	"crypto/subtle"
	"io"

	"filippo.io/age"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The proof of the end. Once the target may have the whole archive, the source starts the stack again by itself only with
// a secret that the target gives away when its side ended without the stack. The source makes the secret with the export,
// encrypts it for the recipient and keeps only its checksum; the station carries it with each piece and cannot read it.

// newEndSeal makes the secret of the end and returns its checksum and the secret encrypted for recipient.
func newEndSeal(recipient string) (sum string, seal []byte, err error) {
	to, err := age.ParseX25519Recipient(recipient)
	if err != nil {
		return "", nil, err
	}
	secret := NewReceipt()
	var out bytes.Buffer
	w, err := age.Encrypt(&out, to)
	if err != nil {
		return "", nil, err
	}
	if _, err := io.WriteString(w, secret); err != nil {
		return "", nil, err
	}
	if err := w.Close(); err != nil {
		return "", nil, err
	}
	return ReceiptSum(secret), out.Bytes(), nil
}

// unseal opens the secret of the end with the private key of the target id.
func (m *Manager) unseal(id string, seal []byte) (string, error) {
	key, err := m.store.identity(id)
	if err != nil {
		return "", m.internal("read the key", err)
	}
	identity, err := age.ParseX25519Identity(key)
	if err != nil {
		return "", m.internal("read the key", err)
	}
	r, err := age.Decrypt(bytes.NewReader(seal), identity)
	if err != nil {
		return "", control.ErrHandover(control.CodeInvalid)
	}
	secret, err := io.ReadAll(io.LimitReader(r, 128))
	if err != nil || !control.ValidHandoverSum(string(secret)) {
		return "", control.ErrHandover(control.CodeInvalid)
	}
	return string(secret), nil
}

// proven reports whether proof is the secret of the end of r. A record of a release before the proof has none.
func (r *record) proven(proof string) bool {
	return r.EndSHA256 != "" && proof != "" && subtle.ConstantTimeCompare([]byte(ReceiptSum(proof)), []byte(r.EndSHA256)) == 1
}

// endDelivered ends a handover whose target may have the whole archive. Without the proof of the target that its side
// ended, the stack stays stopped and an administrator decides.
func (m *Manager) endDelivered(r *record, proof, note string) error {
	switch {
	case r.proven(proof):
		return m.giveBack(r, control.HandoverEnded, note)
	case r.State == control.HandoverNeedsAdmin:
		return nil
	}
	r.Note = note + " without proof that the other host ended it, so the other host may have the stack: start it here with 'sudo qhost stack start' only when it does not run there"
	return m.move(r, control.HandoverNeedsAdmin)
}
