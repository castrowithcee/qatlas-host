package profile

import (
	_ "embed"
	"fmt"
)

//go:embed template_en.yaml
var templateEN string

//go:embed template_de.yaml
var templateDE string

// Languages are the languages of the template.
var Languages = []string{"en", "de"}

// Template returns the commented template to fill in, in the given language.
func Template(lang string) (string, error) {
	switch lang {
	case "en":
		return templateEN, nil
	case "de":
		return templateDE, nil
	}
	return "", fmt.Errorf("unknown language %q: use en or de", lang)
}
