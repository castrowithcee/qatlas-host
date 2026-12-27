package tui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// No screen text joins statements with a semicolon.
func TestScreenTextHasNoSemicolon(t *testing.T) {
	for lang, texts := range buildCatalog() {
		for id, s := range texts {
			checkScreenText(t, string(id), fmt.Sprint(lang), reflect.ValueOf(s))
		}
	}
	// The texts held outside the catalog. A plain string is in lang, the keys of a map of words are English.
	for name, table := range map[string]any{
		"commandRows": commandRows, "keyNotes": keyNotes, "labelNotes": labelNotes, "overviewTexts": overviewTexts,
		"importIssueTexts": importIssueTexts, "importOutcomeTexts": importOutcomeTexts,
		"moveIssueTexts": moveIssueTexts, "moveUncheckedTexts": moveUncheckedTexts,
		"takeCodeEnglish": takeCodeEnglish, "guideStepTexts": guideStepTexts, "guidePartTexts": guidePartTexts,
		"guideKindTexts": guideKindTexts,
	} {
		lang := "de"
		if name == "takeCodeEnglish" {
			lang = "en"
		}
		checkScreenText(t, name, lang, reflect.ValueOf(table))
	}
	for name, table := range map[string]any{
		"takeCodeGerman": takeCodeGerman, "comparePartNames": comparePartNames, "compareRules": compareRules,
		"guideReasonsDE": guideReasonsDE, "guideJoinedDE": guideJoinedDE,
		"compareWords": []string{compareRulesDE, compareRulesFixedDE, compareDistroDE, compareVersionDE,
			rootlessEngineDE, rootlessAdviceDE, rootlessAccountsDE},
	} {
		checkScreenText(t, name, "de", reflect.ValueOf(table))
	}
	reg := recipes.Default()
	for _, name := range reg.Names() {
		r, _ := reg.Get(name)
		checkScreenText(t, "recipe "+name, "", reflect.ValueOf(r.Summary))
		for _, set := range r.Settings {
			checkScreenText(t, "recipe "+name+" "+set.Key, "", reflect.ValueOf([]recipe.Text{set.Label, set.Help}))
		}
	}
	// The English reasons of the comparison show as they are.
	for name, words := range map[string]map[string]string{"compareReasons": compareReasons, "compareFixedReasons": compareFixedReasons} {
		for en, de := range words {
			checkScreenText(t, name, "en", reflect.ValueOf(en))
			checkScreenText(t, name+" "+en, "de", reflect.ValueOf(de))
		}
	}
}

// checkScreenText walks a table of texts. An array holds the English texts in its first half and the German ones in
// its second, and a field that starts with en or de says its language.
func checkScreenText(t *testing.T, id, lang string, v reflect.Value) {
	t.Helper()
	switch v.Kind() {
	case reflect.String:
		if s := v.String(); strings.Contains(s, "; ") || strings.HasSuffix(strings.TrimSpace(s), ";") {
			t.Errorf("%s (%s) has a semicolon: %q", id, lang, s)
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			checkScreenText(t, fmt.Sprintf("%s %v", id, it.Key()), lang, it.Value())
		}
	case reflect.Slice:
		for i := range v.Len() {
			checkScreenText(t, fmt.Sprintf("%s %d", id, i), lang, v.Index(i))
		}
	case reflect.Array:
		for i := range v.Len() {
			half := "en"
			if i >= v.Len()/2 {
				half = "de"
			}
			checkScreenText(t, id, half, v.Index(i))
		}
	case reflect.Struct:
		for i := range v.NumField() {
			l := lang
			if name := v.Type().Field(i).Name; strings.EqualFold(name[:min(2, len(name))], "en") {
				l = "en"
			} else if strings.EqualFold(name[:min(2, len(name))], "de") {
				l = "de"
			}
			checkScreenText(t, id, l, v.Field(i))
		}
	}
}
