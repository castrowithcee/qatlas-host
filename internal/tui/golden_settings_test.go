package tui

import "testing"

// The goldens of the Settings area fix its pages, its forms and its questions byte for byte. The masked fields
// of the forms hold typed values; the goldens show them hidden, and goldenScreens fails if one shows.

const settingsRows = 24

func TestGoldenSettingsFocusedSubtabLine(t *testing.T) {
	goldenScreens(t, "settings.subtabs", settingsRows, settingsBackend, seq(toSubtabs, keys("right"))...)
}

func TestGoldenSettingsGeneralDiscardQuestion(t *testing.T) {
	goldenScreens(t, "settings.general.discard", settingsRows, settingsBackend, seq(toGeneral, keys("right", "up"))...)
}

func TestGoldenSettingsGeneralForm(t *testing.T) {
	goldenScreens(t, "settings.general", settingsRows, settingsBackend, toGeneral...)
}

func TestGoldenSettingsCredentials(t *testing.T) {
	goldenScreens(t, "settings.creds", settingsRows, settingsBackend, toCreds...)
}

func TestGoldenSettingsCredentialsEmpty(t *testing.T) {
	goldenScreens(t, "settings.creds.empty", settingsRows, func() *fakeBackend {
		b := settingsBackend()
		b.creds = nil
		return b
	}, toCreds...)
}

func registryFormKeys() []string {
	return seq(toCreds, keys("n", "down"), typed("Registry.Example.test:5000"), keys("down"), typed("alice"), keys("down"), typed(hiddenA))
}

func TestGoldenSettingsCredentialForm(t *testing.T) {
	goldenScreens(t, "settings.creds.form", settingsRows, settingsBackend, registryFormKeys()...)
}

func TestGoldenSettingsCredentialFormProblem(t *testing.T) {
	goldenScreens(t, "settings.creds.problem", settingsRows+6, settingsBackend, seq(toCreds, keys("n", "f2"))...)
}

func TestGoldenSettingsCredentialQuestion(t *testing.T) {
	goldenScreens(t, "settings.creds.confirm", settingsRows, settingsBackend, seq(registryFormKeys(), keys("f2"))...)
}

func TestGoldenSettingsCredentialDeleteQuestion(t *testing.T) {
	goldenScreens(t, "settings.creds.delete", settingsRows, settingsBackend, seq(toCreds, keys("d"))...)
}

func TestGoldenSettingsWindow(t *testing.T) {
	goldenScreens(t, "settings.window", settingsRows, settingsBackend, toWindow[:4]...)
}

func TestGoldenSettingsWindowForm(t *testing.T) {
	goldenScreens(t, "settings.window.form", settingsRows, settingsBackend, toWindow...)
}

func TestGoldenSettingsWindowQuestion(t *testing.T) {
	goldenScreens(t, "settings.window.confirm", settingsRows, settingsBackend,
		seq(toWindow, keys("tab", "backspace", "backspace", "backspace", "backspace", "backspace"), typed("04:30"), keys("f2"))...)
}

func TestGoldenSettingsNotifications(t *testing.T) {
	goldenScreens(t, "settings.notify", settingsRows, settingsBackend, toNotify...)
}

func TestGoldenSettingsNotificationsEmpty(t *testing.T) {
	goldenScreens(t, "settings.notify.empty", settingsRows, func() *fakeBackend {
		b := settingsBackend()
		b.notify = nil
		return b
	}, toNotify...)
}

func TestGoldenSettingsNotifyForm(t *testing.T) {
	goldenScreens(t, "settings.notify.form", settingsRows, settingsBackend, seq(toNotify, keys("n"), typed("deploy-hook"), keys("down", "down", "space"))...)
}

func webhookFormKeys() []string {
	return seq(toNotify, keys("n"), typed("deploy-hook"), keys("f2"), typed(hiddenA), keys("down"), typed(hiddenB))
}

func TestGoldenSettingsNotifyWebhookForm(t *testing.T) {
	goldenScreens(t, "settings.notify.webhook", settingsRows, settingsBackend, webhookFormKeys()...)
}

func TestGoldenSettingsNotifySMTPForm(t *testing.T) {
	goldenScreens(t, "settings.notify.smtp", settingsRows+8, settingsBackend,
		seq(toNotify, keys("n"), typed("alerts"), keys("down", "right", "right", "right", "f2"), typed("mail.example.test"),
			keys("down", "down", "down", "down"), typed(hiddenA))...)
}

func TestGoldenSettingsNotifyQuestion(t *testing.T) {
	goldenScreens(t, "settings.notify.confirm", settingsRows, settingsBackend, seq(webhookFormKeys(), keys("f2"))...)
}

func TestGoldenSettingsNotifyTestQuestion(t *testing.T) {
	goldenScreens(t, "settings.notify.test", settingsRows, settingsBackend, seq(toNotify, keys("s"))...)
}

func TestGoldenSettingsNotifyRemoveQuestion(t *testing.T) {
	goldenScreens(t, "settings.notify.remove", settingsRows, settingsBackend, seq(toNotify, keys("down", "d"))...)
}

func TestGoldenDetailDiscardQuestion(t *testing.T) {
	goldenScreens(t, "detail.discard", detailRows, settingsBackend, seq(toSecretForm, typed("SERVICE_TOKEN"), keys("down"), typed(hiddenA), keys("esc"))...)
}

func TestGoldenSettingsHostChannels(t *testing.T) {
	goldenScreens(t, "settings.hostnotify", settingsRows, hostChannelBackend, toHostNotify...)
}

func TestGoldenSettingsHostChannelsEmpty(t *testing.T) {
	goldenScreens(t, "settings.hostnotify.empty", settingsRows, func() *fakeBackend {
		b := settingsBackend()
		b.notify = nil
		return b
	}, toHostNotify...)
}

func TestGoldenSettingsHostChannelTestQuestion(t *testing.T) {
	goldenScreens(t, "settings.hostnotify.test", settingsRows, hostChannelBackend, seq(toHostNotify, keys("s"))...)
}
