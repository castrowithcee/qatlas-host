package hostchange

import (
	"fmt"
	"io/fs"
	"strings"
	"syscall"
)

// notedPaths collects what a step left out or changed, each note once with how many entries it met and an example.
type notedPaths struct {
	list  []string
	count map[string]int
	first map[string]string
}

func (n *notedPaths) add(note, example string) {
	if n.count == nil {
		n.count, n.first = map[string]int{}, map[string]string{}
	}
	if n.count[note] == 0 {
		n.list, n.first[note] = append(n.list, note), example
	}
	n.count[note]++
}

func (n notedPaths) String() string {
	out := make([]string, len(n.list))
	for i, note := range n.list {
		out[i] = fmt.Sprintf("%s: %s", note, n.first[note])
		if more := n.count[note] - 1; more > 0 {
			out[i] += fmt.Sprintf(" and %d more", more)
		}
	}
	return strings.Join(out, "; ")
}

// deviceNumber is the file system of an entry.
func deviceNumber(fi fs.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev)
	}
	return 0
}
