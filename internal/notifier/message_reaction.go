package notifier

import "time"

// EventBreakInReaction is what qhost did by itself about a suspicion of a break-in, or why it did nothing. Only the channels
// of the host select it; it comes at once from the host service, once for each suspicion, while an administrator has the
// automatic reaction on.
const EventBreakInReaction = "break-in-reaction"

// ReactionUnclear is a reaction whose run broke off, so its changes may have been made or not.
const ReactionUnclear = "unclear"

// ReactionInfo describes an EventBreakInReaction. Block and Session are the states of breakinrun.Step, Until is the end of
// the block and BlockID its entry in the journal of the host changes. Reason is the code of a reaction that did nothing.
type ReactionInfo struct {
	Block   string    `json:"block,omitempty"`
	Session string    `json:"session,omitempty"`
	Until   time.Time `json:"until,omitzero"`
	BlockID string    `json:"block_journal_id,omitempty"`
	Reason  string    `json:"reason,omitempty"`
}

const reactionDone = "done"

var reactionReasons = map[string]string{
	"off":         "an administrator switched the reaction off in the meantime.",
	"known":       "an administrator marked the address as known in the meantime.",
	"own-address": "the address belongs to this host itself, so it says nothing about who logged in.",
	"limit":       "there were 10 reactions in the last hour. Until the hour is over there are only messages and proposals.",
	"busy":        "another change of the host was running all the time.",
	"too-old":     "the login was too long ago, so the session and the address may belong to somebody else by now.",
	"not-confirmed": "the log of the system and the blocking tools do not confirm the suspicion. If the log is complete, the host service may have been " +
		"tampered with.",
	ReactionUnclear: "the run broke off, so it is unclear what was done. See the latest changes with sudo qhost host journal.",
}

func reactionMessage(ev Event) (string, []string) {
	r := ev.Reaction
	if r == nil {
		r = &ReactionInfo{Reason: ReactionUnclear}
	}
	login := "The account " + ev.User + " logged in over SSH from " + ev.Address + ", which looks like a break-in."
	proposals := "The proposals for this suspicion wait for you: qhost host security show lists them."
	when := "Time: " + utc(ev.Time)
	if r.Reason != "" {
		why, ok := reactionReasons[r.Reason]
		if !ok {
			why = "the reaction could not run. Check the host with sudo qhost doctor."
		}
		return "Host: no automatic reaction to the login from " + ev.Address, []string{login, "Qatlas Host did nothing by itself: " + why, proposals, when}
	}
	title := "Host: automatic reaction to the login from " + ev.Address
	if r.Block == "failed" || r.Session == "failed" {
		title = "Host: automatic reaction to the login from " + ev.Address + " failed in part"
		if r.Block != reactionDone && r.Session != reactionDone {
			title = "Host: automatic reaction to the login from " + ev.Address + " failed"
		}
	}
	text := []string{login, reactionBlockText(ev.Address, r), reactionSessionText(r.Session)}
	if r.Block == reactionDone {
		lift := "If it was you or someone you know, lift the block"
		if r.BlockID != "" {
			lift += " with sudo qhost host undo " + r.BlockID
		}
		text = append(text, lift+" from another address or the console of your provider, or wait for its end. "+
			"sudo qhost host security known "+ev.Address+" keeps the address from being hit again.")
	}
	return title, append(text, "The account and its SSH keys are as they were. "+proposals, when)
}

func reactionBlockText(address string, r *ReactionInfo) string {
	switch r.Block {
	case reactionDone:
		return "Qatlas Host blocked the address " + address + " until " + utc(r.Until) + ". The block ends by itself."
	case "nothing":
		return "The address " + address + " was blocked for at least as long already, so that block stays."
	}
	return "The address " + address + " could not be blocked."
}

func reactionSessionText(state string) string {
	switch state {
	case reactionDone:
		return "Qatlas Host ended the session of that login with every program it started."
	case "nothing":
		return "The session of that login had ended already."
	case "no-session":
		return "No session of that login was found. It may be over already."
	}
	return "The session of that login could not be ended, so someone may still be logged in."
}
