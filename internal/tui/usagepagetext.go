package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the page Usage of Monitoring.
const (
	textPageUsage           kittui.TextID = "page.usage"
	textUsagePeriodLive     kittui.TextID = "usage.live"
	textUsagePeriodHour     kittui.TextID = "usage.hour"
	textUsagePeriodDay      kittui.TextID = "usage.day"
	textUsagePeriodWeek     kittui.TextID = "usage.week"
	textUsageDisk           kittui.TextID = "usage.disk"
	textUsageGPU            kittui.TextID = "usage.gpu"
	textUsageNetwork        kittui.TextID = "usage.network"
	textUsageReceived       kittui.TextID = "usage.received"
	textUsageSent           kittui.TextID = "usage.sent"
	textUsageLiveOnly       kittui.TextID = "usage.liveonly"
	textUsageHistoryOff     kittui.TextID = "usage.historyoff"
	textUsageHistoryUnread  kittui.TextID = "usage.historyunread"
	textUsageHistoryReading kittui.TextID = "usage.historyreading"
	textUsageNoValues       kittui.TextID = "usage.novalues"
	textUsageNoSwap         kittui.TextID = "usage.noswap"
	textUsageNoGPU          kittui.TextID = "usage.nogpu"
	textUsageNow            kittui.TextID = "usage.now"
	textUsagePeak           kittui.TextID = "usage.peak"
	textKeyPrevValue        kittui.TextID = "key.prevvalue"
	textKeyNextValue        kittui.TextID = "key.nextvalue"
	textKeyHistorySetting   kittui.TextID = "key.historysetting"
)

func usagePageEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageUsage:           "Usage",
		textUsagePeriodLive:     "Live",
		textUsagePeriodHour:     "1 hour",
		textUsagePeriodDay:      "24 hours",
		textUsagePeriodWeek:     "7 days",
		textUsageDisk:           "Disk",
		textUsageGPU:            "GPU",
		textUsageNetwork:        "Network",
		textUsageReceived:       "Received",
		textUsageSent:           "Sent",
		textUsageLiveOnly:       "Live only. This value is not stored.",
		textUsageHistoryOff:     "History is off or unreadable. Open its setting.",
		textUsageHistoryUnread:  "History cannot be read. Showing live values.",
		textUsageHistoryReading: "Reading the history...",
		textUsageNoValues:       "No values yet.",
		textUsageNoSwap:         "No swap.",
		textUsageNoGPU:          "No GPU measured.",
		textUsageNow:            "now",
		textUsagePeak:           "peak %s",
		textKeyPrevValue:        "previous value",
		textKeyNextValue:        "next value",
		textKeyHistorySetting:   "history setting",
	}
}

func usagePageGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageUsage:           "Auslastung",
		textUsagePeriodLive:     "Live",
		textUsagePeriodHour:     "1 Stunde",
		textUsagePeriodDay:      "24 Stunden",
		textUsagePeriodWeek:     "7 Tage",
		textUsageDisk:           "Platte",
		textUsageGPU:            "GPU",
		textUsageNetwork:        "Netz",
		textUsageReceived:       "Empfangen",
		textUsageSent:           "Gesendet",
		textUsageLiveOnly:       "Nur live. Dieser Wert wird nicht gespeichert.",
		textUsageHistoryOff:     "Verlauf aus oder nicht lesbar. Zur Einstellung.",
		textUsageHistoryUnread:  "Verlauf nicht lesbar. Gezeigt werden die Live-Werte.",
		textUsageHistoryReading: "Verlauf wird gelesen...",
		textUsageNoValues:       "Noch keine Werte.",
		textUsageNoSwap:         "Kein Swap.",
		textUsageNoGPU:          "Keine GPU gemessen.",
		textUsageNow:            "jetzt",
		textUsagePeak:           "Spitze %s",
		textKeyPrevValue:        "voriger Wert",
		textKeyNextValue:        "nächster Wert",
		textKeyHistorySetting:   "Verlauf einstellen",
	}
}
