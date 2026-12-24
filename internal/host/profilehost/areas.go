package profilehost

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// Areas is how the purpose areas of the host are read.
type Areas struct {
	// File holds the choices.
	File string
	// Present says any deploy service is set up, of the system engine or of a rootless one.
	Present func() bool
	// Docker says there is a system Docker engine; nil reads the host.
	Docker func() bool
}

// readAreas reads the choices. An area is on as the interface shows it: by the stored choice, else by what is there.
func readAreas(a Areas) (profile.AreaPlanner, error) {
	choices, err := areas.Read(a.File)
	if errors.Is(err, fs.ErrPermission) {
		return nil, fmt.Errorf("run 'sudo qhost profile compare': %w", err)
	}
	if err != nil {
		return nil, err
	}
	present := a.Present != nil && a.Present()
	docker := a.Docker
	if docker == nil {
		docker = hostchange.DockerInstalled
	}
	return func(names []string) ([]profile.AreaNeed, error) {
		var out []profile.AreaNeed
		for _, name := range names {
			// A profile can name deploy only; control is never switched on from a profile.
			if name != areas.Deploy {
				return nil, fmt.Errorf("qhost cannot switch the purpose area %q on from a profile", name)
			}
			on, chosen := choices[name]
			if on || !chosen && present {
				continue
			}
			n := profile.AreaNeed{Area: name, Step: profile.Step{Action: hostchange.ActionAreaOn, Args: []string{name}}}
			switch {
			case present:
			case docker():
				n.Step.Args = append(n.Step.Args, hostchange.OptionEnableDeploy)
			default:
				n = profile.AreaNeed{Area: name, NoDocker: true}
			}
			out = append(out, n)
		}
		return out, nil
	}, nil
}
