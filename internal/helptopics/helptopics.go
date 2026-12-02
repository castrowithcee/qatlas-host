// Package helptopics holds the short guides that ship inside the binary. The command line prints them as help
// topics. A new topic is a new file that registers it in an init function with register; no other file changes.
// The text is plain ASCII with one line per paragraph, list item, or command; the kit fits it to the width where
// it is shown.
package helptopics

import (
	"sort"

	"github.com/castrowithcee/qatlas-kit/helptopics"
)

type entry struct {
	key   int
	topic helptopics.Topic
}

var registered []entry

// register adds a topic. The key orders the topics, lowest first, in steps of ten so that a topic fits between two.
func register(key int, t helptopics.Topic) {
	registered = append(registered, entry{key, t})
}

// All returns the topics in the order a newcomer reads them: by key, and by name for equal keys.
func All() []helptopics.Topic {
	entries := append([]entry(nil), registered...)
	sortEntries(entries)
	topics := make([]helptopics.Topic, len(entries))
	for i, e := range entries {
		topics[i] = e.topic
	}
	return topics
}

func sortEntries(entries []entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].key != entries[j].key {
			return entries[i].key < entries[j].key
		}
		return entries[i].topic.Name < entries[j].topic.Name
	})
}
