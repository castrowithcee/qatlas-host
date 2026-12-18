package clitext

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/helptopics"
)

// ApplyShortHelp moves the Long of each command that has a short form in one of the tables into its full help and sets
// the short form, wrapped to 80 columns and pointing to the manpage of the command, as Long. The tables are keyed by
// the command path without the program name ("" is the program itself). It runs once on the finished tree.
func ApplyShortHelp(root *cobra.Command, tables ...map[string]string) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		key := strings.TrimSpace(strings.TrimPrefix(c.CommandPath(), root.Name()))
		for _, table := range tables {
			short, ok := table[key]
			if !ok {
				continue
			}
			if c.Annotations == nil {
				c.Annotations = map[string]string{}
			}
			c.Annotations[cobracli.FullHelpAnnotation] = c.Long
			page := strings.ReplaceAll(c.CommandPath(), " ", "-")
			c.Long = helptopics.Wrap(short+"\n\nThe complete text is in the manual: man "+page+".", 80)
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}
