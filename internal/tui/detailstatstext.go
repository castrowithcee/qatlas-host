package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Resource use section of the stack detail and the container detail.
const (
	textKeyStatsPeriod kittui.TextID = "key.statsperiod"
	textDetailStats    kittui.TextID = "detail.stats"
	textStatsP24h      kittui.TextID = "stats.p24h"
	textStatsP7d       kittui.TextID = "stats.p7d"
	textStatsP30d      kittui.TextID = "stats.p30d"
	textStatsP90d      kittui.TextID = "stats.p90d"
	textStatsEmpty     kittui.TextID = "stats.empty"
	textStatsNoMetrics kittui.TextID = "stats.nometrics"
	textStatsSince     kittui.TextID = "stats.since"
	textStatsCPUNote   kittui.TextID = "stats.cpunote"
	textStatsUpper     kittui.TextID = "stats.upper"
	textStatsTotal     kittui.TextID = "stats.total"
	textStatsMemory    kittui.TextID = "stats.memory"
	textStatsCPU       kittui.TextID = "stats.cpu"
	textStatsPids      kittui.TextID = "stats.pids"
	textStatsValue     kittui.TextID = "stats.value"
	textStatsLimit     kittui.TextID = "stats.limit"
	textStatsNoLimit   kittui.TextID = "stats.nolimit"
	textStatsReached   kittui.TextID = "stats.reached"
	textStatsOOM       kittui.TextID = "stats.oom"
	textStatsRefused   kittui.TextID = "stats.refused"
	textStatsThrottled kittui.TextID = "stats.throttled"
)

var detailStatsTexts = map[kittui.TextID][2]string{
	textKeyStatsPeriod: {"period", "Zeitraum"},
	textDetailStats:    {"Resource use, last %s", "Auslastung, letzte %s"},
	textStatsP24h:      {"24 hours", "24 Stunden"},
	textStatsP7d:       {"7 days", "7 Tage"},
	textStatsP30d:      {"30 days", "30 Tage"},
	textStatsP90d:      {"90 days", "90 Tage"},
	textStatsEmpty: {
		"No values yet. The deploy service reads the containers every minute, so they show a few minutes after the containers start.",
		"Noch keine Werte. Der Deploy-Dienst liest die Container jede Minute, sie erscheinen wenige Minuten nach dem Start der Container.",
	},
	textStatsNoMetrics: {
		"The history of the containers cannot be kept on this host. Open the Doctor to see why.",
		"Der Verlauf der Container kann auf diesem Host nicht geführt werden. Der Doctor zeigt, woran es liegt.",
	},
	textStatsSince: {"Values since %s: the history does not reach back further.", "Werte seit %s: Der Verlauf reicht nicht weiter zurück."},
	textStatsCPUNote: {
		"Peak is the highest value, usually at most is the value that stayed below in 95 of 100 readings. CPU: 100% is one core.",
		"Spitze ist der höchste Wert, meist höchstens ist der Wert, unter dem 95 von 100 Messungen blieben. CPU: 100 % ist ein Kern.",
	},
	textStatsUpper: {
		"The values of the whole stack are an upper limit: the hourly values add the highest value of each container, which may not have happened at the same time.",
		"Die Werte des ganzen Stacks sind eine Obergrenze: Die Stundenwerte addieren den höchsten Wert jedes Containers, der nicht gleichzeitig aufgetreten sein muss.",
	},
	textStatsTotal:     {"Whole stack", "Ganzer Stack"},
	textStatsMemory:    {"Memory", "Speicher"},
	textStatsCPU:       {"CPU", "CPU"},
	textStatsPids:      {"Processes", "Prozesse"},
	textStatsValue:     {"%s  peak %s, usually at most %s", "%s  Spitze %s, meist höchstens %s"},
	textStatsLimit:     {", limit %s, %.0f%% used", ", Limit %s, %.0f %% genutzt"},
	textStatsNoLimit:   {", no limit", ", kein Limit"},
	textStatsReached:   {"A limit was reached: %s", "Ein Limit wurde erreicht: %s"},
	textStatsOOM:       {"memory limit %d times (%d processes ended)", "Speicherlimit %d-mal (%d Prozesse beendet)"},
	textStatsRefused:   {"%d new processes refused", "%d neue Prozesse abgelehnt"},
	textStatsThrottled: {"CPU held back in %.0f%% of the time", "CPU in %.0f %% der Zeit gebremst"},
}

func detailStatsEnglish() map[kittui.TextID]string { return pickTexts(detailStatsTexts, 0) }
func detailStatsGerman() map[kittui.TextID]string  { return pickTexts(detailStatsTexts, 1) }
