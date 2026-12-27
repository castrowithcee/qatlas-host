package tui

import (
	"strconv"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The send-logs switch of a channel: off unless the operator turns it on, with the warning in the hint and
// again in the confirmation.
const (
	textFieldSendLogs    kittui.TextID = "field.sendlogs"
	textHintSendLogs     kittui.TextID = "hint.sendlogs"
	textWhatNotifyAddLog kittui.TextID = "what.notifyaddlogs"
)

func notifyLogsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldSendLogs: "Send logs",
		textHintSendLogs: "off by default. on adds the last 10 log lines of each container that was not ready to rolled-back and " +
			"rollback-failed, and those of the failed container with its healthcheck output to container-failed. Warning: log lines can contain secrets of the applications, and they leave this host",
		textWhatNotifyAddLog: "The service stores the secret parts and never shows them again. Warning: this channel gets container " +
			"log lines. They can contain secrets of the applications that Qatlas Host cannot replace, and they leave this host.",
	}
}

func notifyLogsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldSendLogs: "Logs mitsenden",
		textHintSendLogs: "standardmäßig aus. an fügt rolled-back und rollback-failed die letzten 10 Logzeilen jedes nicht bereiten " +
			"Containers hinzu und container-failed die des ausgefallenen Containers samt Ausgabe des Healthchecks. Warnung: Logzeilen können Secrets der Anwendungen enthalten und verlassen diesen Host",
		textWhatNotifyAddLog: "Der Dienst speichert die geheimen Teile und zeigt sie nie wieder. Warnung: Dieser Kanal erhält " +
			"Container-Logzeilen. Sie können Secrets der Anwendungen enthalten, die Qatlas Host nicht ersetzen kann, und verlassen diesen Host.",
	}
}

func notifyLogsField() kittui.FormField {
	return kittui.FormField{ID: "send_logs", Kind: kittui.FieldChoice, Label: textFieldSendLogs, Hint: textHintSendLogs,
		Choices: []kittui.Choice{choice(choiceOff, textCheckOff), choice(choiceOn, textCheckOn)},
		Value:   kittui.FormValue{Choice: choiceOff}}
}

// notifyAddConsequence is what the confirmation says the service does; with log lines it carries the warning.
func (m *Model) notifyAddConsequence(a control.NotifyAddArgs) string {
	if a.SendLogs {
		return m.text.Lookup(textWhatNotifyAddLog)
	}
	return m.text.Lookup(textWhatNotifyAdd)
}

// notifyAddCommand is `notify add` for a channel without its secret parts; they go on standard input.
func notifyAddCommand(a control.NotifyAddArgs, logoPath string) []string {
	argv := []string{"notify", "add", "--type", a.Type}
	if len(a.Events) > 0 {
		argv = append(argv, "--events", strings.Join(a.Events, ","))
	}
	for _, flag := range []struct{ name, value string }{{"--host", a.Host}, {"--security", a.Security}, {"--user", a.User},
		{"--from", a.From}, {"--to", strings.Join(a.To, ",")}, {"--chat-id", a.ChatID}, {"--base-url", a.BaseURL}} {
		if flag.value != "" {
			argv = append(argv, flag.name, flag.value)
		}
	}
	if a.SendLogs {
		argv = append(argv, "--send-logs")
	}
	if a.Report != "" {
		argv = append(argv, "--report", a.Report)
	}
	if a.Port != 0 {
		argv = append(argv, "--port", strconv.Itoa(a.Port))
	}
	argv = append(argv, addLookFlags(a, logoPath)...)
	return append(argv, "--output", "json", "--", a.Name)
}

// notifyAddInput is what `notify add` reads on standard input: the secret parts of the type, one line each, in the
// order it asks for them. An SMTP password counts only with a user.
func notifyAddInput(a control.NotifyAddArgs) string {
	switch a.Type {
	case control.NotifyWebhook:
		return a.Secret + "\n" + a.Key
	case control.NotifySlack, control.NotifyTelegram:
		return a.Secret
	case control.NotifySMTP:
		if a.User != "" {
			return a.Secret
		}
	}
	return ""
}

// decodeNotifyAdd reads what `notify add` prints: the channel with its events as one comma list.
func decodeNotifyAdd(r sudoRun) (any, bool) {
	var v struct {
		Name   string `json:"name"`
		Type   string `json:"type"`
		Events string `json:"events"`
	}
	if !r.decode(&v) || v.Name == "" {
		return nil, false
	}
	return control.NotifyChannelInfo{Name: v.Name, Type: v.Type, Events: splitList(v.Events)}, true
}

// smtpAddArgs reads the smtp fields of the detail form, with the own look, into the arguments; it returns the logo path
// for the command and what is wrong.
func (m *Model) smtpAddArgs(args *control.NotifyAddArgs, v map[kittui.FieldID]kittui.FormValue) (string, []kittui.FormProblem) {
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	var ps []kittui.FormProblem
	require := func(id string) string {
		s := text(id)
		if s == "" {
			ps = append(ps, m.bad(id, textProblemRequired))
		}
		return s
	}
	args.Host, args.From, args.User = require("host"), require("from"), text("user")
	args.Security, args.To = string(v["security"].Choice), splitList(text("to"))
	if len(args.To) == 0 {
		ps = append(ps, m.bad("to", textProblemRequired))
	}
	if p := text("port"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			ps = append(ps, m.bad("port", textProblemPort))
		}
		args.Port = n
	}
	secret := v["secret"].Text
	switch {
	case args.User != "":
		if !validCredentialValue(secret) {
			ps = append(ps, m.bad("secret", textProblemSecret))
		}
		args.Secret = secret
	case secret != "":
		ps = append(ps, m.bad("secret", textProblemPasswordNoUser))
	}
	logo, lps := m.addLook(args, text)
	return logo, append(ps, lps...)
}
