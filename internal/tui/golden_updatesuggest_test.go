package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The goldens of the proposals, the preview and the templates of the update rules form.

func TestGoldenUpdateSuggestTags(t *testing.T) {
	goldenUpdate(t, "detail.update.suggesttags", suggestedBackend, seq(toTags, keys("enter"))...)
}

func TestGoldenUpdateSuggestChangelog(t *testing.T) {
	goldenUpdate(t, "detail.update.suggestchangelog", suggestedBackend, seq(toChangelog, keys("enter"))...)
}

// goldenUpdatePaused is goldenUpdate that lets every pause of the typing run out before the screen is taken.
func goldenUpdatePaused(t *testing.T, prefix string, setup func() *fakeBackend, keys ...string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				width, rows := dim[0], dim[1]
				m := newTestModel(t, lang, setup(), width, rows)
				send(m, keys...)
				for len(timersOf[m].fns) > 0 {
					timersOf[m].fire(t, m)
				}
				screen := m.render()
				checkScreen(t, screen, width, rows)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenUpdatePreview(t *testing.T) {
	goldenUpdatePaused(t, "detail.update.preview", suggestedBackend, seq(toTags, keys("enter", "n", "down"), typed("^1"))...)
}

func TestGoldenUpdatePreviewFailed(t *testing.T) {
	goldenUpdatePaused(t, "detail.update.previewfailed", func() *fakeBackend {
		b := suggestedBackend()
		b.suggestOne["APP_VERSION"] = control.VariableSuggestion{Variable: "APP_VERSION", Error: "the registry did not answer"}
		return b
	}, seq(toTags, keys("enter", "n", "down"), typed("^1"))...)
}

func TestGoldenUpdateTemplateChoices(t *testing.T) {
	goldenUpdate(t, "detail.update.templatechoices", suggestedBackend, seq(toTags, keys("enter", "n", "down", "down", "enter"))...)
}

func TestGoldenUpdateTemplate(t *testing.T) {
	goldenUpdatePaused(t, "detail.update.template", suggestedBackend, seq(toTags, keys("enter", "n", "down", "down", "enter", "down", "enter"))...)
}
