package service

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/containermetrics"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/grants"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// CheckState reads the files that hold the core state of a deploy service in stateDir and returns the first
// format number refusal or damaged file, which names the file, or the first read error, such as a missing
// permission. It uses the readers of the service and changes nothing, so it can run while the service does not. A
// new file of the core state belongs in coreRefusals, or 'qhost status' cannot name it.
func CheckState(stateDir string) error {
	if errs := coreRefusals(stateDir); len(errs) > 0 {
		return errs[0]
	}
	return nil
}

// StateRefusals is CheckState with every refusal instead of the first, in the order of the files, and with the
// grants file besides the core state. Each is a format number refusal (errors.As to *formatnum.Error), a damaged
// file (*formatnum.DamagedError) or a read error. It changes nothing.
func StateRefusals(stateDir string) []error {
	errs := coreRefusals(stateDir)
	if err := grants.CheckFormat(stateDir); err != nil {
		errs = append(errs, err)
	}
	// Not a part of the core state: a runtime database this version refuses never stops the service.
	if err := runtimedb.CheckFormat(stateDir); err != nil {
		errs = append(errs, err)
	}
	return errs
}

func coreRefusals(stateDir string) []error {
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	sources := filepath.Join(stateDir, sourcesFile)
	add(formatnum.CheckFile(sources, "version", sourcesVersion))
	add(formatnum.CheckFile(filepath.Join(stateDir, legacyFile), "version", legacyVersion))
	errs = append(errs, notifier.CheckFormats(stateDir)...)
	add(formatnum.CheckFile(filepath.Join(stateDir, stackLimitsFile), "version", stackLimitsVersion))
	add(window.CheckFormat(stateDir))
	add(containermetrics.CheckFormat(stateDir))
	data, err := os.ReadFile(sources)
	if err != nil {
		// A read error is in the list already, from the check of the number above.
		return errs
	}
	var conf sourcesConfig
	if json.Unmarshal(data, &conf) != nil {
		return errs
	}
	for _, src := range conf.Sources {
		if src.ID != sourceID(src.Path) {
			continue
		}
		add(engine.CheckFormat(filepath.Join(stateDir, sourcesDir, src.ID)))
	}
	return errs
}
