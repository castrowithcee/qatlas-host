package hostchange

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// The export and the import of a stack that a control station hands over to another host. They are the actions stack.export
// and stack.import with an argument more: the archive lies in the folder of the handover and is encrypted for the key of
// the other host, not with a passphrase. Only the approval of the handover runs them (WithStackHandover).

const (
	// StackExportRecipient begins the argument of stack.export that names the public key of the other host.
	StackExportRecipient = "recipient="

	// StackImportHandover is the argument of stack.import that says the archive is that of a handover.
	StackImportHandover = "handover"

	stackExportReceipt = "<receipt>"
	stackImportKey     = "<key of the handover>"
)

var (
	stackRecipient    = regexp.MustCompile(`^age1[02-9ac-hj-np-z]{58}$`)
	stackReceipt      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	stackIdentity     = regexp.MustCompile(`^AGE-SECRET-KEY-1[02-9AC-HJ-NP-Z]{58}$`)
	stackHandoverFile = regexp.MustCompile(`/handover/m-[0-9a-f]{32}/stack\.tar\.age$`)
)

// StackHandover is what the approval of a handover and the action it runs tell each other.
type StackHandover struct {
	// MaxBytes is what the archive of an export may have at most.
	MaxBytes int64
	// Size and SHA256 are those of the archive an export wrote.
	Size   int64
	SHA256 string
	// Restored says that the stack is as it was before an export that failed; without it nobody knows.
	Restored bool
	// Stuck says that an import that failed could not be taken back, so that the stack may still be on the host.
	Stuck bool
}

type stackHandoverKey struct{}

// WithStackHandover lets an export or an import of a run with this context work for a handover.
func WithStackHandover(ctx context.Context, h *StackHandover) context.Context {
	return context.WithValue(ctx, stackHandoverKey{}, h)
}

// StackHandoverOf is the handover of ctx, nil outside of one.
func StackHandoverOf(ctx context.Context) *StackHandover {
	h, _ := ctx.Value(stackHandoverKey{}).(*StackHandover)
	return h
}

// restored notes for the handover of ctx, if there is one, whether the stack is as it was.
func restored(ctx context.Context, back bool) {
	if h := StackHandoverOf(ctx); h != nil {
		h.Restored = back
	}
}

func checkHandoverFile(file string) error {
	if err := checkCleanPath(file); err != nil {
		return err
	}
	if !stackHandoverFile.MatchString(file) {
		return Argf("%s is not the archive of a handover", file)
	}
	return nil
}

// needsHandover refuses the work for a handover that no approval of one runs.
func needsHandover(ctx context.Context) error {
	if StackHandoverOf(ctx) == nil {
		return Refusef("only the approval of a handover does this: approve its proposal with 'sudo qhost proposal approve <id>'")
	}
	return nil
}

// writeHandover writes the archive into its file, which the deploy service made, and reads it back: it must be on the disk
// as it was written. Nobody on this host can open it.
func writeHandover(ctx context.Context, parts StackExportParts, receipt string) error {
	h := StackHandoverOf(ctx)
	if h == nil || parts.Archive == nil {
		return errors.New("there is no handover to export for")
	}
	f, err := parts.Archive(os.O_WRONLY)
	if err != nil {
		return fmt.Errorf("open the archive of the handover: %w", err)
	}
	w := &countedWriter{to: f, left: h.MaxBytes, limit: h.MaxBytes}
	sum := sha256.New()
	err = parts.Write(ctx, io.MultiWriter(w, sum), receipt)
	if err == nil {
		err = f.Sync()
	}
	if err = cmp.Or(err, f.Close()); err != nil {
		return err
	}
	size, want := h.MaxBytes-w.left, hex.EncodeToString(sum.Sum(nil))
	if f, err = parts.Archive(os.O_RDONLY); err != nil {
		return fmt.Errorf("open the archive of the handover: %w", err)
	}
	defer f.Close()
	back := sha256.New()
	n, err := io.Copy(back, f)
	if err != nil {
		return fmt.Errorf("the finished archive cannot be read back: %w", err)
	}
	if n != size || hex.EncodeToString(back.Sum(nil)) != want {
		return errors.New("the finished archive is not on the disk as it was written")
	}
	h.Size, h.SHA256 = size, want
	return ctx.Err()
}

// countedWriter refuses what goes beyond the limit.
type countedWriter struct {
	to          io.Writer
	left, limit int64
}

func (w *countedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, fmt.Errorf("the archive is larger than %d bytes, the most a handover takes", w.limit)
	}
	n, err := w.to.Write(p)
	w.left -= int64(n)
	return n, err
}

func handoverExportSentence(r StackExportRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Export the stack %s for the host with the key %s, to hand it over. ", r.Stack, r.Recipient)
	if r.Engine != "" {
		fmt.Fprintf(&b, "It runs in the rootless engine %s; every file must belong to the range of its user, else the export ends before anything stops. ", r.Engine)
	}
	fmt.Fprintf(&b, "The deploy service first stops everything of the stack but its databases, dumps the databases and then stops them too, so that all data fits together. "+
		"The stack stays stopped until the handover ends; it starts again when the handover ends without it on the other host. If a step fails, it starts again at once when it ran before. "+
		"The archive %s holds the whole stack folder with secrets.env and the data folders, the settings of the stack, its named volumes, the dumps, and a list of its images, routes and ports. "+
		"It is encrypted for that key: nobody but the other host can open it, not this host and not the control station that carries it.", r.File)
	return b.String()
}

// forHandover says in the sentence of an import what is different when the archive is that of a handover.
func (r StackImportRequest) forHandover(sentence string) string {
	if !r.Handover {
		return sentence
	}
	return strings.NewReplacer("opens the archive with its passphrase", "opens the archive with the key this host made for the handover",
		", the archive and the old host stay as they are", " and the archive stay as they are; the old host then starts the stack again", "The archive and the old host stay as they are.", "The old host then starts the stack again.").Replace(sentence)
}
