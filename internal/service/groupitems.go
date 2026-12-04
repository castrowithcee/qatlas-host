package service

import (
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// groupItems joins the items of the variables of one update group that offer the same version into one item,
// at the place of the first: Variable lists the variables joined by commas, as the group is shown elsewhere,
// so a notice names a group once. Items outside a group, and those of a group with another result, stay.
func groupItems(items []engine.UpdateItem, rules *stacks.Rules) []engine.UpdateItem {
	if rules == nil {
		return items
	}
	var out []engine.UpdateItem
	var groups []string // the group of each item in out
	for _, it := range items {
		group, _ := rules.Update.GroupOf(it.Variable)
		i := -1
		for j, o := range out {
			if group != "" && groups[j] == group && o.Current == it.Current && o.Selected == it.Selected && o.Status == it.Status {
				i = j
				break
			}
		}
		if i < 0 {
			out, groups = append(out, it), append(groups, group)
			continue
		}
		out[i].Variable += "," + it.Variable
	}
	return out
}
