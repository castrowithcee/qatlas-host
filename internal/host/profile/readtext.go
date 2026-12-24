package profile

import (
	"errors"
	"io"
	"os"
)

// ReadText reads the text of a profile up to the size limit plus one byte, which Check refuses.
func ReadText(in io.Reader) ([]byte, error) { return io.ReadAll(io.LimitReader(in, MaxBytes+1)) }

// ReadTextFile is ReadText of a regular file. Its errors never carry the content.
func ReadTextFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return ReadText(f)
}
