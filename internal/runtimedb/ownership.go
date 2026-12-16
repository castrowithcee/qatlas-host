package runtimedb

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"io"
	"net/url"
	"os"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// applicationID is set by the first migration (see migrations/0001_runtime.sql).
const applicationID = 1363694129

const (
	headerSize  = 108
	appIDOffset = 68
	cellsOffset = 103
	sqliteMagic = "SQLite format 3\x00"
)

// checkOwn refuses an existing file that is not this store's before the kit opens it: the kit would back up
// and migrate a foreign SQLite database. It only reads. A missing or empty file passes, and so does a SQLite
// file without any table, which the kit may have left before its first migration ran.
func checkOwn(path string) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil // the kit creates a missing file and reports the permission error
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil
	}
	hdr := make([]byte, headerSize)
	n, _ := io.ReadFull(f, hdr)
	found := 0
	if n == headerSize && bytes.HasPrefix(hdr, []byte(sqliteMagic)) {
		id := binary.BigEndian.Uint32(hdr[appIDOffset:])
		if id == applicationID || binary.BigEndian.Uint16(hdr[cellsOffset:]) == 0 {
			return nil
		}
		found = int(id)
	}
	return &formatnum.Error{File: path, Field: "application_id", Found: found, Present: found != 0, Expected: applicationID}
}

// CheckFormat reports, for the doctor and a caller that may not write, whether the database in stateDir is one
// this version refuses: a link or another file that is no regular file, a foreign file or a newer format. It
// opens the file read-only and immutable, so it creates no log file in the folder of another user, and it never
// follows a link. A missing file is fine.
func CheckFormat(stateDir string) error {
	path := Path(stateDir)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return notRegular(path)
	}
	if err := checkOwn(path); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?mode=ro&immutable=1")
	if err != nil {
		return err
	}
	defer db.Close()
	var newest sql.NullInt64
	if err := db.QueryRowContext(context.Background(), "SELECT MAX(version) FROM schema_migrations").Scan(&newest); err != nil {
		return nil // no migration history yet, or a file the open reports itself
	}
	if int(newest.Int64) > schemaVersion {
		return &formatnum.Error{File: path, Field: "schema_migrations", Found: int(newest.Int64), Present: true, Expected: schemaVersion}
	}
	return nil
}
