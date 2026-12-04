package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/proposals"
)

// moveBlockedLimit bounds the text of the blocks in the refusal of a proposal.
const moveBlockedLimit = 800

// normalizeSourceMove checks a proposal of kind source-move with the preview of source.move, which reads and
// writes nothing: every block of the preview refuses the proposal, as it stops the move. The preview of the
// client adds the file system of other engines and their containers; those blocks stop the move when it is
// approved. The content keeps the folders, the new stack and its ports and the binding to the state of the
// preview, never a value of a file.
func (p *proposalHooks) normalizeSourceMove(ctx context.Context, content json.RawMessage) (any, *control.Error) {
	var c control.ProposalSourceMoveInput
	if err := proposals.DecodeStrict(content, &c); err != nil {
		return nil, invalid("the content of a %s proposal must be a JSON object with the fields path and into only", control.ProposalKindSourceMove)
	}
	if err := checkDirShape(c.Path); err != nil {
		return nil, invalid("the path is not valid: %s", err)
	}
	if err := checkDirShape(c.Into); err != nil {
		return nil, invalid("the source is not valid: %s", err)
	}
	if p.mover == nil {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	raw, _ := json.Marshal(control.SourceMoveArgs{Path: c.Path, Into: c.Into})
	answer, err := p.mover.handleMove(ctx, raw)
	if err != nil {
		var ce *control.Error
		if errors.As(err, &ce) {
			return nil, ce
		}
		p.log.Error("proposals: preview the move", "error", err)
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	res, ok := answer.(control.SourceMoveResult)
	if !ok {
		return nil, control.NewError(control.CodeInternal, "internal error")
	}
	if res.Target != "" && !sameDevice(c.Path, c.Into) {
		res.Blocks = append(res.Blocks, control.SourceMoveIssue{Code: control.MoveOtherFilesystem,
			Reason: "the folder and the source are on different file systems, so the folder cannot be moved by renaming it"})
	}
	if len(res.Blocks) > 0 {
		var parts []string
		for _, b := range res.Blocks {
			parts = append(parts, b.Code+": "+b.Reason)
		}
		text := strings.Join(parts, "; ")
		if r := []rune(text); len(r) > moveBlockedLimit {
			text = string(r[:moveBlockedLimit]) + "..."
		}
		return nil, invalid("the move is blocked; nothing was stored. %s", printable(text))
	}
	return control.ProposalSourceMove{Path: res.Path, Into: res.Into, Target: res.Target, Stack: res.NewProject,
		Ports: res.PublishedPorts, Running: len(res.Running), Base: res.Binding()}, nil
}

// sameDevice says the two paths are on different devices only when both can be read; a path the service cannot
// look at counts as the same, because the client checks again when the move is approved.
func sameDevice(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	if errA != nil || errB != nil {
		return true
	}
	sa, okA := ia.Sys().(*syscall.Stat_t)
	sb, okB := ib.Sys().(*syscall.Stat_t)
	return !okA || !okB || sa.Dev == sb.Dev
}
