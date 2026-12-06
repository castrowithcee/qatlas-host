package notifier

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
)

// digestMessage writes the notification of several collected events: their number and stacks in the subject,
// then per stack each event with the times it was reported. A not-ready of the monitor and the ready after it
// count as one event. A text over the limit of the chat services ends
// after the events that fit with "… and N more". A digest never goes to a webhook, so it has no JSON.
func digestMessage(ps []pending) kitnotify.Message {
	ps = slices.Clone(ps)
	for i := range ps {
		ps[i].ev.Stack = originStack(ps[i].ev)
	}
	ps = pairOutages(ps)
	order := groupOrder(ps)
	stacks := 1
	for i := 1; i < len(order); i++ {
		if order[i].ev.Stack != order[i-1].ev.Stack {
			stacks++
		}
	}
	subject := strconv.Itoa(len(ps)) + " events for stack " + ps[0].ev.Stack
	if len(ps) == 1 {
		subject = "1 event for stack " + ps[0].ev.Stack
	}
	if stacks > 1 {
		subject = strconv.Itoa(len(ps)) + " events for " + strconv.Itoa(stacks) + " stacks"
	}
	m := kitnotify.Message{Subject: subject, Text: digestText(order, len(order))}
	if textUnits(m) <= kitnotify.MaxText-textMargin {
		return m
	}
	// The longest cut text that fits: its length grows with the number of events shown.
	shown := sort.Search(len(order)-1, func(n int) bool {
		m.Text = digestText(order, n+1)
		return textUnits(m) > kitnotify.MaxText-textMargin
	})
	m.Text = digestText(order, shown)
	return m
}

// groupOrder sorts the events by stack and then by event, both in the order they first came, and keeps the
// order of the times within.
func groupOrder(ps []pending) []pending {
	var stacks, events []string
	for _, p := range ps {
		if !slices.Contains(stacks, p.ev.Stack) {
			stacks = append(stacks, p.ev.Stack)
		}
		if !slices.Contains(events, p.ev.Type) {
			events = append(events, p.ev.Type)
		}
	}
	out := slices.Clone(ps)
	groups := duringGroups(ps)
	var phrases []string
	for _, p := range ps {
		if g := groups[p.ev.Stack]; !slices.Contains(phrases, g) {
			phrases = append(phrases, g)
		}
	}
	slices.SortStableFunc(out, func(a, b pending) int {
		if c := slices.Index(phrases, groups[a.ev.Stack]) - slices.Index(phrases, groups[b.ev.Stack]); c != 0 {
			return c
		}
		if c := slices.Index(stacks, a.ev.Stack) - slices.Index(stacks, b.ev.Stack); c != 0 {
			return c
		}
		return slices.Index(events, a.ev.Type) - slices.Index(events, b.ev.Type)
	})
	return out
}

// digestText lists the first n of the grouped events, one line per stack and event with its times.
func digestText(order []pending, n int) string {
	var b strings.Builder
	groups := duringGroups(order)
	for i, p := range order[:n] {
		switch {
		case i == 0 || p.ev.Stack != order[i-1].ev.Stack:
			if i > 0 {
				b.WriteString("\n\n")
			}
			if g := groups[p.ev.Stack]; g != "" && (i == 0 || g != groups[order[i-1].ev.Stack]) {
				b.WriteString(strings.ToUpper(g[:1]) + g[1:] + ":\n")
			}
			b.WriteString("Stack " + p.ev.Stack + ":\n- ")
		case p.ev.Type != order[i-1].ev.Type:
			b.WriteString("\n- ")
		default:
			b.WriteString(", ")
		}
		if p.note != "" {
			b.WriteString(p.note)
			continue
		}
		if i == 0 || p.ev.Stack != order[i-1].ev.Stack || p.ev.Type != order[i-1].ev.Type {
			b.WriteString(p.ev.Type + ": ")
		}
		b.WriteString(utc(p.at))
	}
	if n < len(order) {
		b.WriteString("\n… and " + strconv.Itoa(len(order)-n) + " more")
	}
	return b.String()
}
