package engine

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// shownSettings are the settings whose values a settings commit names: choices from a fixed set and numbers.
// Every other value, such as the address of a check or a backup command, may carry credentials and is only
// named as changed, because the stacks repository may live on someone else's server.
var shownSettings = map[string]bool{
	"update.mode": true, "update.ceiling": true, "update.major": true, "update.trigger": true,
	"check.containers": true, "promote.compare_images": true,
	"update.observe": true, "check.http.ready_within": true, "check.http.request_timeout": true, "update.interval": true,
	"backup.retention.keep": true, "backup.retention.max_age_days": true,
}

// maxSettingsDetail bounds the list of changes in a settings commit, which stays one line.
const maxSettingsDetail = 150

// settingsMessage is the message of the commit that gives the stack name the rules instead of the settings
// file old (nil when it has none): the changed settings in the order of the file, with the old and the new
// value for those in shownSettings. Old content that cannot be read gives the plain message.
func settingsMessage(name string, old []byte, rules *stacks.Rules) string {
	base := "qhost: settings of " + name
	var before stacks.Settings
	if old != nil {
		cur, err := stacks.ParseSettings(old)
		if err != nil {
			return base
		}
		before = cur.Settings()
	}
	changes := settingsChanges("", reflect.ValueOf(before), reflect.ValueOf(rules.Settings()))
	if len(changes) == 0 {
		return base
	}
	detail := changes[0]
	for i, c := range changes[1:] {
		if len(detail)+len(", "+c) > maxSettingsDetail {
			detail += fmt.Sprintf(" and %d more", len(changes)-1-i)
			break
		}
		detail += ", " + c
	}
	for _, c := range changes {
		if strings.HasPrefix(c, "check.http.ready_within ") {
			detail += ". ready_within is how long a run waits after the start for the stack to be ready"
			break
		}
	}
	return base + ": " + detail
}

// settingsChanges compares two values of the same settings struct field by field. A section is a pointer to a
// struct, and one that only one side has is added or removed as a whole. The version is the format, not a setting.
func settingsChanges(prefix string, a, b reflect.Value) []string {
	var out []string
	t := a.Type()
	for i := range t.NumField() {
		key, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ",")
		if prefix == "" && key == "version" {
			continue
		}
		path := prefix + key
		x, y := a.Field(i), b.Field(i)
		if x.Kind() == reflect.Pointer && x.Type().Elem().Kind() == reflect.Struct {
			switch {
			case x.IsNil() && y.IsNil():
			case x.IsNil():
				out = append(out, path+" added")
			case y.IsNil():
				out = append(out, path+" removed")
			default:
				out = append(out, settingsChanges(path+".", x.Elem(), y.Elem())...)
			}
			continue
		}
		if reflect.DeepEqual(x.Interface(), y.Interface()) {
			continue
		}
		if !shownSettings[path] {
			out = append(out, path+" changed")
			continue
		}
		out = append(out, path+" "+settingValue(x)+" -> "+settingValue(y))
	}
	return out
}

func settingValue(v reflect.Value) string {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return "unset"
		}
		v = v.Elem()
	}
	return fmt.Sprint(v.Interface())
}
