package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the idle time after which sudo forgets the password.
const (
	textFieldSudo    kittui.TextID = "field.sudo"
	textHintSudo     kittui.TextID = "hint.sudo"
	textHintSudoRoot kittui.TextID = "hint.sudo.root"
)

func sudoForgetEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldSudo:    "Forget sudo after",
		textHintSudo:     "Idle time after which Qatlas Host runs sudo -k so sudo asks for the password again. It also does so when Qatlas Host ends",
		textHintSudoRoot: "Does not apply: Qatlas Host runs as root, so sudo remembers no password here",
	}
}

func sudoForgetGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldSudo:    "sudo vergessen nach",
		textHintSudo:     "Zeit ohne Eingabe, nach der Qatlas Host sudo -k aufruft und sudo wieder nach dem Passwort fragt. Das geschieht auch beim Beenden von Qatlas Host",
		textHintSudoRoot: "Gilt nicht: Qatlas Host läuft mit root, sudo merkt sich hier kein Passwort",
	}
}
