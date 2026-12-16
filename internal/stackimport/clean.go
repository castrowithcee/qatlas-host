package stackimport

import (
	"reflect"
	"strconv"
	"strings"
	"unicode"
)

// clean makes every text of the preview printable and every missing list an empty one: the texts come from an archive
// anyone can make, and a character that hides or moves others must be seen.
func (p Preview) clean() Preview {
	cleanValue(reflect.ValueOf(&p).Elem())
	return p
}

// cleanValue changes v in place. Lists are copied first, as they may be shared with the manifest or an older preview.
func cleanValue(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		v.SetString(visible(v.String()))
	case reflect.Slice:
		list := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		reflect.Copy(list, v)
		for i := range list.Len() {
			cleanValue(list.Index(i))
		}
		v.Set(list)
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Field(i); f.CanSet() {
				cleanValue(f)
			}
		}
	}
}

// visible writes every character that is not printable as its escape.
func visible(s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
			continue
		}
		q := strconv.QuoteRuneToASCII(r)
		b.WriteString(q[1 : len(q)-1])
	}
	return b.String()
}
