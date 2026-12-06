package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Whether a deploy service follows the channels of the host is shown on its Notifications page and switched there.
// The service keeps the setting; only root switches it, so without root the change runs `notify follow` through sudo.

// actFollowHost switches the following; a sign, since every letter is the key of an action already. Its key is the
// one of actFollow, which acts on other pages only.
const actFollowHost kittui.ActionID = "followhost"

func followHostKeys() []kittui.Action {
	return []kittui.Action{act(actFollowHost, kittui.LevelLetter, textKeyFollowHost, "~")}
}

// notifyPage is the read of the page: the channels and, when the service knows the setting, whether it follows.
type notifyPage struct {
	list   control.NotifyListResult
	follow control.NotifyFollowInfo
	known  bool
}

// readNotifyPage reads the channels and, for an instance, the follow setting; a service that cannot answer the setting leaves it
// unknown, which hides it, and the channels still show.
func readNotifyPage(ctx context.Context, b Backend, instance bool) (any, error) {
	list, err := b.Notifications(ctx)
	if err != nil || !instance {
		return notifyPage{list: list}, err
	}
	fb, ok := b.(NotifyFollowBackend)
	if !ok {
		return notifyPage{list: list}, nil
	}
	follow, ferr := fb.NotifyFollow(ctx)
	return notifyPage{list: list, follow: follow, known: ferr == nil}, nil
}

// followShown reports whether the page tells the setting: of an instance only, once it is read.
func (m *Model) followShown() bool {
	s := m.set
	return s.page == pageNotify && s.notify.loaded && s.notify.err == nil && s.followKnown && m.instanceChosen()
}

// followLines are the line above the list that tells whether the instance follows the host.
func (m *Model) followLines(width int) []string {
	if !m.followShown() {
		return nil
	}
	if m.set.follow.FollowHost {
		return m.wrapped(2, kittui.StyleWarn, m.text.Lookup(textFollowOn), width)
	}
	return m.wrapped(2, kittui.StyleHint, m.text.Lookup(textFollowOff), width)
}

// followHints is the key that switches the setting.
func (m *Model) followHints() []kittui.Hint {
	if !m.followShown() {
		return nil
	}
	return []kittui.Hint{{Action: actFollowHost, Label: m.followLabel(), Priority: 3}}
}

func (m *Model) followLabel() kittui.TextID {
	if m.set.follow.FollowHost {
		return textKeyFollowOwn
	}
	return textKeyFollowHost
}

func (m *Model) followBar() []kittui.BarAction {
	if !m.followShown() {
		return nil
	}
	return []kittui.BarAction{barAction(actFollowHost, m.followLabel(), kittui.ButtonNormal)}
}

// askFollowSwitch asks to switch the setting to the other value.
func (m *Model) askFollowSwitch() tea.Cmd {
	if !m.followShown() {
		return nil
	}
	on := !m.set.follow.FollowHost
	question, consequence, word := textAskFollowOn, textWhatFollowOn, "on"
	if !on {
		question, consequence, word = textAskFollowOff, textWhatFollowOff, "off"
	}
	ctx := m.settingsCtx()
	m.askSetting(settingChange{title: textPageNotify, question: m.text.Lookup(question), consequence: m.text.Lookup(consequence),
		op: opNotifyFollow,
		direct: func(b Backend) (any, error) {
			fb, ok := b.(NotifyFollowBackend)
			if !ok {
				return nil, errors.New("the backend cannot switch the setting")
			}
			info, err := fb.NotifyFollowSet(ctx, on)
			return followSwitched{info}, err
		},
		args: m.settingsArgs([]string{"notify", "follow", word, "--output", "json"}),
		decode: func(r sudoRun) (any, bool) {
			var v struct {
				Follow *bool `json:"follow_host"`
			}
			if !r.decode(&v) || v.Follow == nil {
				return nil, false
			}
			return followSwitched{control.NotifyFollowInfo{FollowHost: *v.Follow}}, true
		}})
	return nil
}

// followSwitched is the setting as the service holds it after the switch.
type followSwitched struct{ control.NotifyFollowInfo }

func (f followSwitched) finish(m *Model, done func(string, ...string)) tea.Cmd {
	text := textDoneFollowOff
	if f.FollowHost {
		text = textDoneFollowOn
	}
	done(m.text.Lookup(text))
	return m.loadPage(true)
}

const (
	textKeyFollowHost kittui.TextID = "key.followhost"
	textKeyFollowOwn  kittui.TextID = "key.followown"
	textFollowOn      kittui.TextID = "follow.on"
	textFollowOff     kittui.TextID = "follow.off"
	textAskFollowOn   kittui.TextID = "ask.followon"
	textWhatFollowOn  kittui.TextID = "what.followon"
	textAskFollowOff  kittui.TextID = "ask.followoff"
	textWhatFollowOff kittui.TextID = "what.followoff"
	textDoneFollowOn  kittui.TextID = "done.followon"
	textDoneFollowOff kittui.TextID = "done.followoff"
)

func notifyFollowEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFollowHost: "follow host",
		textKeyFollowOwn:  "own channels",
		textFollowOn:      "This instance follows the channels of the host. Its own channels below rest and send nothing.",
		textFollowOff:     "This instance sends through its own channels below, not through those of the host.",
		textAskFollowOn:   "Let this instance follow the channels of the host?",
		textWhatFollowOn: "The instance hands its events to the host service, which sends them through the channels of the host. " +
			"Its own channels stay as they are and rest.",
		textAskFollowOff: "Let this instance send through its own channels?",
		textWhatFollowOff: "The instance sends its events itself through the channels below again, and no longer hands them to the " +
			"host service.",
		textDoneFollowOn:  "The instance follows the channels of the host.",
		textDoneFollowOff: "The instance sends through its own channels.",
	}
}

func notifyFollowGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyFollowHost: "Host folgen",
		textKeyFollowOwn:  "eigene Kanäle",
		textFollowOn:      "Diese Instanz folgt den Kanälen des Hosts. Ihre eigenen Kanäle unten ruhen und senden nichts.",
		textFollowOff:     "Diese Instanz sendet über ihre eigenen Kanäle unten, nicht über die des Hosts.",
		textAskFollowOn:   "Soll diese Instanz den Kanälen des Hosts folgen?",
		textWhatFollowOn: "Die Instanz übergibt ihre Ereignisse dem Host-Dienst, der sie über die Kanäle des Hosts sendet. " +
			"Ihre eigenen Kanäle bleiben, wie sie sind, und ruhen.",
		textAskFollowOff: "Soll diese Instanz über ihre eigenen Kanäle senden?",
		textWhatFollowOff: "Die Instanz sendet ihre Ereignisse wieder selbst über die Kanäle unten und übergibt sie nicht mehr dem " +
			"Host-Dienst.",
		textDoneFollowOn:  "Die Instanz folgt den Kanälen des Hosts.",
		textDoneFollowOff: "Die Instanz sendet über ihre eigenen Kanäle.",
	}
}
