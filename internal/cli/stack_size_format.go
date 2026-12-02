package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The text forms of a stored measurement, shared by 'stack size', 'stack check' and the results of
// 'source move' and 'source add'. JSON always carries the raw numbers of control.StackSize.

// sizeText writes a measured part; a lower bound says so.
func sizeText(p control.SizePart) string {
	if p.AtLeast {
		return "at least " + bytesText(uint64(max(p.Bytes, 0)))
	}
	return bytesText(uint64(max(p.Bytes, 0)))
}

// sumVolumes and sumImages add the parts; one lower bound makes the sum a lower bound.
func sumVolumes(list []control.VolumeSize) (sum control.SizePart) {
	for _, v := range list {
		sum.Bytes += v.Bytes
		sum.AtLeast = sum.AtLeast || v.AtLeast
	}
	return sum
}

func sumImages(list []control.ImageSize) (sum control.SizePart) {
	for _, v := range list {
		sum.Bytes += v.Bytes
		sum.AtLeast = sum.AtLeast || v.AtLeast
	}
	return sum
}

// expectedSource says where the expected size of a backup comes from.
func expectedSource(from string) string {
	switch from {
	case control.ExpectedFromBackup:
		return "last backup"
	case control.ExpectedFromSettings:
		return "backup settings"
	case control.ExpectedFromDefault:
		return "default backup"
	}
	return "no backup"
}

// sizeLow is the warning for a stack whose backup location has less space than the next backup is expected
// to need; empty otherwise.
func sizeLow(s control.StackSize) string {
	if !s.Low || s.Free == nil {
		return ""
	}
	return fmt.Sprintf("little space for the backup of %s: %s free where backups are kept, the backup is expected to need %s",
		s.Stack, bytesText(uint64(max(*s.Free, 0))), sizeText(s.Expected.SizePart))
}

// sizeSummary is one line with every part: data, volumes, images, the expected backup, the free space and the time.
func sizeSummary(s control.StackSize) string {
	var parts []string
	if s.Data != nil {
		parts = append(parts, "data "+sizeText(*s.Data))
	}
	if len(s.Volumes) > 0 {
		parts = append(parts, fmt.Sprintf("volumes %s (%d)", sizeText(sumVolumes(s.Volumes)), len(s.Volumes)))
	}
	if len(s.Images) > 0 {
		parts = append(parts, "images "+sizeText(sumImages(s.Images)))
	}
	if s.Expected.From != control.ExpectedFromNone && s.Expected.From != "" {
		parts = append(parts, "backup expected "+sizeText(s.Expected.SizePart))
	}
	if s.Free != nil {
		parts = append(parts, "free "+bytesText(uint64(max(*s.Free, 0))))
	}
	return strings.Join(append(parts, "measured "+s.Measured.UTC().Format(time.RFC3339)), ", ")
}

// sizeRows is every part of a measurement, one row each, for 'stack size'.
func sizeRows(s control.StackSize) []output.Row {
	var rows []output.Row
	add := func(item, size, note string) {
		rows = append(rows, output.Row{"stack": s.Stack, "item": item, "size": size, "note": note})
	}
	if s.Data != nil {
		add("data", sizeText(*s.Data), "")
	}
	for _, v := range s.Volumes {
		note := ""
		if v.Volume != v.Key {
			note = v.Volume
		}
		add("volume "+v.Key, sizeText(v.SizePart), note)
	}
	for _, i := range s.Images {
		add("image "+i.Image, sizeText(i.SizePart), "")
	}
	if len(s.Images) > 0 {
		add("images", sizeText(sumImages(s.Images)), "layers that images share count once per image")
	}
	if b := s.LastBackup; b != nil {
		add("last backup", bytesText(uint64(max(b.Bytes, 0))), b.ID)
	}
	add("expected backup", sizeText(s.Expected.SizePart), expectedSource(s.Expected.From))
	if s.Free != nil {
		add("free", bytesText(uint64(max(*s.Free, 0))), "where backups are kept")
	}
	if len(s.Missing) > 0 {
		add("not determined", "", strings.Join(s.Missing, ", "))
	}
	add("measured", "", s.Measured.UTC().Format(time.RFC3339))
	return rows
}

// sizeFields are the fields that a result adds for stacks just measured: the raw list for JSON and TOON, and
// per stack one summary line and, if the space is low, the warning for the text formats.
func sizeFields(format output.Format, sizes []control.StackSize) []output.Field {
	if structuredFormat(format) {
		return []output.Field{{Name: "sizes", Value: structured(format, nonNil(sizes))}}
	}
	var f []output.Field
	for _, s := range sizes {
		f = append(f, output.Field{Name: "size." + s.Stack, Value: sizeSummary(s)})
		if w := sizeLow(s); w != "" {
			f = append(f, output.Field{Name: "size_warning." + s.Stack, Value: w})
		}
	}
	return f
}
