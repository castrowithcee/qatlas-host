package envfile

import (
	"bytes"
	"errors"
	"fmt"
)

// SetOrAppend is Set, except that a variable that is not assigned gets a new line "name=value" at the end of
// content; appended says so. The new value is written unquoted, so it must read back as exactly value that way.
func SetOrAppend(content []byte, name, value string) (out []byte, appended bool, err error) {
	out, err = Set(content, name, value)
	if !errors.Is(err, ErrNotFound) {
		return out, false, err
	}
	// Set has checked name and value for control characters; the unquoted form must also read back as value.
	if err := checkUnquoted(value, nil, nil); err != nil {
		return nil, false, err
	}
	out = bytes.Clone(content)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return append(out, name+"="+value+"\n"...), true, nil
}

// Remove returns content without the line that assigns name, which must be assigned in exactly one line.
func Remove(content []byte, name string) ([]byte, error) {
	if !nameRe.MatchString(name) {
		return nil, fmt.Errorf("invalid variable name %q", name)
	}
	loc, err := locate(content, name)
	if err != nil {
		return nil, err
	}
	return append(bytes.Clone(content[:loc.start]), content[loc.next:]...), nil
}
