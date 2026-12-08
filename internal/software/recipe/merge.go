package recipe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Merge adds the JSON that its template renders to a JSON file that exists, when qhost takes over a tool that is
// there: it never replaces what is in the file. A key the file has stays as it is, only missing keys are added,
// objects are merged key by key, and the file is never made to switch off the firewall rules of Docker
// (iptables false). A fresh install writes nothing: it finds no file to merge into and the tool runs with its
// defaults. The merge itself is MergeJSON; the host change runs it on the file as it is when the change runs.
type Merge struct {
	Path     string
	Template string
}

func (m Merge) validate() error {
	if err := (File{Path: m.Path, Template: m.Template}).validate(); err != nil {
		return err
	}
	if !strings.HasSuffix(m.Path, ".json") {
		return fmt.Errorf("%s is no JSON file", m.Path)
	}
	return nil
}
func (m Merge) files() []string { return []string{m.Path} }

// render returns the patch: the template, checked to be a JSON object that is fit to merge.
func (m Merge) render(r Recipe, backend string, values map[string]string) ([]RenderedFile, error) {
	files, err := File{Path: m.Path, Template: m.Template}.render(r, backend, values)
	if err != nil {
		return nil, err
	}
	if _, err := MergeJSON(nil, files[0].Content); err != nil {
		return nil, fmt.Errorf("template %s: %w", m.Template, err)
	}
	return files, nil
}

// ErrIptablesOff says a daemon configuration turns off the firewall rules of Docker.
var ErrIptablesOff = errors.New(`"iptables" is false: Docker would not set up the firewall rules for its containers, so qhost does not lead such a Docker; remove that key first`)

// MergeJSON adds the keys of patch that existing lacks and returns the result. Existing wins on every key it has,
// except that two objects are merged key by key. Empty existing counts as {}. When nothing is added, the existing
// bytes come back unchanged, so the file is not reformatted for no reason. A result with "iptables": false is
// refused, whether it comes from the file or the patch.
func MergeJSON(existing, patch []byte) ([]byte, error) {
	base, err := parseObject(existing)
	if err != nil {
		return nil, err
	}
	add, err := parseObject(patch)
	if err != nil {
		return nil, fmt.Errorf("the settings to add: %w", err)
	}
	merged := mergeObjects(base, add)
	if v, ok := merged["iptables"].(bool); ok && !v {
		return nil, ErrIptablesOff
	}
	if reflect.DeepEqual(merged, base) && len(bytes.TrimSpace(existing)) > 0 {
		return existing, nil
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(merged); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func parseObject(data []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return nil, errors.New("is not a JSON object; fix the file first")
	}
	if dec.More() {
		return nil, errors.New("has more than one JSON value; fix the file first")
	}
	return m, nil
}

func mergeObjects(base, add map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(add))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range add {
		cur, there := out[k]
		if !there {
			out[k] = v
			continue
		}
		if a, ok := v.(map[string]any); ok {
			if b, ok := cur.(map[string]any); ok {
				out[k] = mergeObjects(b, a)
			}
		}
	}
	return out
}
