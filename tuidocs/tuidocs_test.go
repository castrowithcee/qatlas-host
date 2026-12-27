package tuidocs_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/helppages"
	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/tuidocs"
)

// codeInSpan finds code inside a bold run or the text of a link, which helppages keeps raw.
var codeInSpan = regexp.MustCompile("`[^`]*`")

// The pages call the product Qatlas Host. qhost is the command, an account, a unit or a path and stands in code.
func TestPagesNameQhostOnlyInCode(t *testing.T) {
	set, err := helppages.Load(tuidocs.FS, helppages.Options{Placeholder: func(string) bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	for _, topic := range set.Topics {
		for _, page := range append([]*helppages.Page{topic.Index}, topic.Pages...) {
			for _, lang := range []i18n.Lang{i18n.English, i18n.German} {
				content := page.In(lang)
				texts := []string{content.Title}
				for _, block := range helppages.Blocks(content.Text) {
					var prose strings.Builder
					for _, span := range block.Spans {
						if span.Kind != helppages.Code {
							prose.WriteString(codeInSpan.ReplaceAllString(span.Text, ""))
						}
					}
					texts = append(texts, prose.String())
				}
				for _, text := range texts {
					if strings.Contains(text, "qhost") {
						t.Errorf("%s/%s (%v) names qhost outside code: %q", topic.ID, page.Name, lang, text)
					}
				}
			}
		}
	}
}
