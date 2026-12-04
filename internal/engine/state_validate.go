package engine

import (
	"errors"
	"path"
	"strings"
)

func validateDataDirs(w DataDirWait) error {
	if !commitRe.MatchString(w.Commit) || len(w.Dirs) == 0 || len(w.Dirs) > maxDataDirs {
		return errors.New("invalid data directory wait")
	}
	for _, d := range w.Dirs {
		if !ValidDirPath(d.Path) || !ownerRe.MatchString(d.Owner) {
			return errors.New("invalid data directory")
		}
	}
	return nil
}

// ValidDirPath accepts only a clean, slash-separated path below the stack folder.
func ValidDirPath(p string) bool {
	return p != "" && p != "." && len(p) <= 1024 && !strings.ContainsAny(p, "\\\x00\n") && path.Clean(p) == p &&
		!path.IsAbs(p) && p != ".." && !strings.HasPrefix(p, "../")
}

func validateUpdates(u UpdateCheck) error {
	if u.Checked.IsZero() || len(u.Items) > MaxUpdateItems || len(u.Patches) > MaxUpdateItems {
		return errors.New("invalid update check")
	}
	for _, it := range u.Items {
		switch it.Status {
		case UpdateCurrent, UpdateAvailable, UpdateNotComparable, UpdateError:
		default:
			return errors.New("invalid update status")
		}
		if it.Variable == "" || it.Image == "" {
			return errors.New("invalid update item")
		}
		for _, t := range []string{it.Variable, it.Image, it.Current, it.Selected, it.Next, it.MajorAvailable, it.Error} {
			if len(t) > MaxUpdateText {
				return errors.New("update text too long")
			}
		}
	}
	return validatePatches(u.Patches)
}

func validatePatches(list []PatchNote) error {
	for _, p := range list {
		if p.Service == "" || p.Image == "" || p.Current == "" || p.Available == "" {
			return errors.New("invalid patch note")
		}
		for _, t := range []string{p.Service, p.Image, p.Current, p.Available} {
			if len(t) > MaxUpdateText {
				return errors.New("update text too long")
			}
		}
	}
	return nil
}
