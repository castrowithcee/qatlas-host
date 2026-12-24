package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the retention of the container metrics in Platform > General.
const (
	textFieldMetrics      kittui.TextID = "field.metrics"
	textFieldMetricsOf    kittui.TextID = "field.metrics.of"
	textHintMetrics       kittui.TextID = "hint.metrics"
	textHintMetricsBroken kittui.TextID = "hint.metrics.broken"
	textTitleMetrics      kittui.TextID = "title.metrics"
	textAskMetrics        kittui.TextID = "ask.metrics"
	textWhatMetrics       kittui.TextID = "what.metrics"
	textMetricsSaved      kittui.TextID = "metrics.saved"
)

func metricsEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldMetrics:      "Keep container metrics",
		textFieldMetricsOf:    "Keep container metrics (%s)",
		textHintMetrics:       "hourly values of CPU, memory and processes per container, 7d to 1825d, such as 90d. Minute values always stay 48 hours",
		textHintMetricsBroken: "the settings file cannot be used, so the retention is not changed here",
		textTitleMetrics:      "Container metrics",
		textAskMetrics:        "Change how long the hourly container metrics are kept?",
		textWhatMetrics: "The deploy service reads the load of its containers every minute and keeps one value per hour. A shorter retention " +
			"deletes the surplus data at once and cannot be undone. Runs with sudo.",
		textMetricsSaved: "The retention of the container metrics is saved.",
	}
}

func metricsGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFieldMetrics:      "Container-Metriken behalten",
		textFieldMetricsOf:    "Container-Metriken behalten (%s)",
		textHintMetrics:       "Stundenwerte von CPU, Speicher und Prozessen je Container, 7d bis 1825d, etwa 90d. Minutenwerte bleiben immer 48 Stunden",
		textHintMetricsBroken: "die Einstellungsdatei ist nicht nutzbar, daher wird die Aufbewahrung hier nicht geändert",
		textTitleMetrics:      "Container-Metriken",
		textAskMetrics:        "Ändern, wie lange die Stundenwerte der Container-Metriken behalten werden?",
		textWhatMetrics: "Der Deploy-Dienst liest die Last seiner Container jede Minute und behält einen Wert je Stunde. Eine kürzere Aufbewahrung " +
			"löscht das Überzählige sofort, das lässt sich nicht rückgängig machen. Das läuft mit sudo.",
		textMetricsSaved: "Die Aufbewahrung der Container-Metriken ist gespeichert.",
	}
}
