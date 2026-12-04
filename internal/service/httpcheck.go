package service

import "github.com/castrowithcee/qatlas-host/internal/control"

// rootlessEngine tells whether the engine id of Config.Engine names a rootless engine.
func rootlessEngine(id string) bool { return id != "" && id != control.EngineSystem }
