package hostchange

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
)

// A change whose process ended before Seal left the state that Capture recorded, which does not say how far the change
// came. Definition.CutOff reads that from the host. What the change made is told from what somebody else made since by
// the content: that of a file qhost writes is recorded before (fileState.Writes), that of a file another program writes
// is compared with what the change asked of it.

type deadlineKey struct{}

// withDeadline tells Capture whether the change has a deadline.
func withDeadline(ctx context.Context, has bool) context.Context {
	return context.WithValue(ctx, deadlineKey{}, has)
}

// writes records the content that the change writes to the file, only for a change with a deadline.
func (st *fileState) writes(ctx context.Context, content []byte) {
	if has, _ := ctx.Value(deadlineKey{}).(bool); has {
		st.Writes = content
	}
}

// settle fills in After from the file as it is now, or sets Left if somebody else wrote it. made tells the content the
// change had another program write; nil where only qhost writes the file.
func (st *fileState) settle(made func(now []byte) bool) error {
	sealed := st.After
	st.After, st.Left, st.Wrote = &fileResult{}, false, ""
	now, err := captureFileOrMissingFolder(st.Path)
	if _, refused := isRefusal(err); refused { // a link, another kind of file or binary content, which no change here writes
		st.Left = true
		return nil
	}
	if err != nil {
		return err
	}
	sum := sha256Hex(now.Content)
	switch {
	case !now.Existed:
		st.Left = st.Existed
	case st.Existed && bytes.Equal(now.Content, st.Content), sealed != nil && sealed.SHA256 == sum, st.halfWritten(now.Content),
		made != nil && made(now.Content):
		st.After = &fileResult{Exists: true, Meta: now.Meta, SHA256: sum}
	default:
		st.Left = true
	}
	return nil
}

// settleOnly is settle for a change of this one file. A file that somebody else wrote is then named by the restore, which
// leaves it, since nothing else of the change would tell of it.
func (st *fileState) settleOnly(made func(now []byte) bool) error {
	if st.After == nil && st.Writes == nil && made == nil {
		return nil // an entry of a release that did not record what the change writes
	}
	if err := st.settle(made); err != nil || !st.Left {
		return err
	}
	now, err := resultOf(st.Path)
	if err != nil {
		return err
	}
	st.After, st.Left = now.foreign(), false
	return nil
}

// foreign is the result with a checksum that no file has.
func (r fileResult) foreign() *fileResult {
	if r.Exists {
		r.SHA256 = strings.Repeat("0", sha256.Size*2)
	}
	return &r
}

// cutOffFile completes the state of a change of one file whose content is recorded in Writes.
func cutOffFile(_ context.Context, st *fileState) error { return st.settleOnly(nil) }

// halfWritten says that now is what the change writes, or what its write or the restore leaves when it stops halfway.
func (st *fileState) halfWritten(now []byte) bool {
	return len(st.Writes) > 0 && (overwritten(now, st.Content, st.Writes) || overwritten(now, st.Writes, st.Content))
}

// overwritten says that now is the content of a file that held old and was written in place with content, in whole or up to
// any point.
func overwritten(now, old, content []byte) bool {
	n := 0
	for n < len(now) && n < len(content) && now[n] == content[n] {
		n++
	}
	return bytes.Equal(now, content) || bytes.Equal(now[n:], old[min(n, len(old)):])
}

// errNothingStands is the answer of a function of cutOff when the host is as before the change.
var errNothingStands = errors.New("nothing of the change stands")

// cutOff builds a Definition.CutOff from a function that completes the state of type T.
func cutOff[T any](complete func(ctx context.Context, st *T) error) func(context.Context, json.RawMessage) (json.RawMessage, error) {
	return func(ctx context.Context, prev json.RawMessage) (json.RawMessage, error) {
		var st T
		if err := decodeState(prev, &st); err != nil {
			return nil, err
		}
		if err := complete(ctx, &st); errors.Is(err, errNothingStands) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		return json.Marshal(st)
	}
}
