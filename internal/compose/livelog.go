package compose

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const (
	// maxLiveLine bounds the text held for one line. A longer line is dropped whole and replaced by a notice,
	// because cutting it could split a secret in two halves that neither the redactor nor the reader sees.
	maxLiveLine = 16 << 10
	// maxLiveBlanks bounds the blank lines held back until a line with text follows.
	maxLiveBlanks = 1000
	// progressInterval is the least time between two lines written for text Docker overwrites in place.
	progressInterval = time.Second
)

// runLive runs c and writes its output to the run log line by line while the program runs. A runner that
// does not stream gets its captured output logged at the end.
func (x *Executor) runLive(ctx context.Context, log Logger, c Command, timeout time.Duration, label string) (Result, error) {
	lw := &lineWriter{log: log, now: time.Now}
	c.Live = lw
	res, err := x.run(ctx, log, c, timeout, label)
	lw.flush()
	if !lw.started {
		logOutput(log, res)
	}
	return res, err
}

// lineWriter turns a byte stream into run log entries: one "output:" entry, then one entry per line. Every
// entry is a whole line handed to the logger, which redacts it; nothing is written from a partial line before
// its end. Text that ends in a carriage return is a progress state: it is written at most once per
// progressInterval, and the last state of a line is always written.
type lineWriter struct {
	mu  sync.Mutex
	log Logger
	now func() time.Time

	cur      []byte
	over     bool // the current segment exceeded maxLiveLine
	overSize int
	// cand is the last segment of the current line that ended in a carriage return.
	cand     string
	hasCand  bool
	candSent bool
	lastProg time.Time
	blanks   int
	started  bool
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, b := range p {
		switch b {
		case '\n':
			w.endLine()
		case '\r':
			w.endSegment()
		default:
			w.add(b)
		}
	}
	return len(p), nil
}

func (w *lineWriter) add(b byte) {
	if w.over {
		w.overSize++
		return
	}
	if len(w.cur) >= maxLiveLine {
		w.over, w.overSize, w.cur = true, len(w.cur)+1, nil
		return
	}
	w.cur = append(w.cur, b)
}

// take returns the text of the current segment and clears it; ok is false for an empty segment.
func (w *lineWriter) take() (text string, ok bool) {
	switch {
	case w.over:
		text, ok = fmt.Sprintf("[line of %d bytes omitted]", w.overSize), true
	case len(w.cur) > 0:
		text, ok = string(w.cur), true
	}
	w.cur, w.over, w.overSize = w.cur[:0], false, 0
	return text, ok
}

func (w *lineWriter) endSegment() {
	text, ok := w.take()
	if !ok {
		return
	}
	w.cand, w.hasCand, w.candSent = text, true, false
	if now := w.now(); now.Sub(w.lastProg) >= progressInterval {
		w.lastProg, w.candSent = now, true
		w.emit(text)
	}
}

func (w *lineWriter) endLine() {
	if text, ok := w.take(); ok {
		w.emit(text)
	} else if w.hasCand && !w.candSent {
		w.emit(w.cand)
	} else if !w.hasCand {
		w.emit("")
	}
	w.hasCand = false
}

// flush writes the unfinished last line, if any.
func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if text, ok := w.take(); ok {
		w.emit(text)
	} else if w.hasCand && !w.candSent {
		w.emit(w.cand)
	}
	w.hasCand = false
}

// emit writes one line; blank lines wait for the next line with text, so trailing ones are never written.
func (w *lineWriter) emit(text string) {
	if text == "" {
		w.blanks = min(w.blanks+1, maxLiveBlanks)
		return
	}
	if !w.started {
		w.started = true
		w.log.Printf("output:")
	}
	for ; w.blanks > 0; w.blanks-- {
		w.log.Printf("%s", "")
	}
	w.log.Printf("%s", text)
}
