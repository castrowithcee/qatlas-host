package backupcompare

import (
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// watchedFeatures are the CPU flags whose absence stops programs and images built for them.
var watchedFeatures = []string{"sse4_2", "avx", "avx2", "avx512f", "aes", "bmi2", "fma"}

// maxNamesShown bounds a list of names in a finding.
const maxNamesShown = 5

func major(version string) string {
	v, _, _ := strings.Cut(version, ".")
	return v
}

func nameList(names []string) string {
	if len(names) > maxNamesShown {
		return strings.Join(names[:maxNamesShown], ", ") + " and " + itoa(len(names)-maxNamesShown) + " more"
	}
	return strings.Join(names, ", ")
}

func systemRule(c *collector, old, here hostdescription.Description) {
	if old.System.Architecture != "" && here.System.Architecture != "" && old.System.Architecture != here.System.Architecture {
		c.conflict("architecture", "system", "Pull images built for "+Mask(here.System.Architecture)+" and check programs of your own.",
			"The old server ran on %s, this one runs on %s: images and programs built for one may not run on the other.",
			old.System.Architecture, here.System.Architecture)
	}
	o, h := old.System.Distribution, here.System.Distribution
	switch {
	case o == nil || h == nil:
	case o.ID != h.ID:
		c.conflict("distribution", "system", "Restore data, stacks and your own files, and set up packages and /etc by hand.",
			"The old server ran %s, this one runs %s: package names, package sources and the files of /etc differ.", o.ID, h.ID)
	case major(o.Version) != major(h.Version):
		c.conflict("distribution-version", "system", "Restore the data and your own files. Choose packages and /etc parts one by one.",
			"The old server ran %s %s, this one runs %s: packages and the files of /etc may not fit.", o.ID, o.Version, h.Version)
	default:
		c.fit("distribution: %s %s on both", h.ID, h.Version)
	}
	if old.System.SELinux != here.System.SELinux && (old.System.SELinux != "" || here.System.SELinux != "") {
		c.info("selinux", "system", "", "SELinux was %q on the old server and is %q here: labels of restored files follow this server.",
			old.System.SELinux, here.System.SELinux)
	}
	if old.System.Timezone != "" && here.System.Timezone != "" && old.System.Timezone != here.System.Timezone {
		c.info("timezone", "system", "Check the times of timers and cron jobs.",
			"The old server used the time zone %s, this one uses %s: scheduled jobs run at other clock times.",
			old.System.Timezone, here.System.Timezone)
	}
}

func cpuFeatureRule(c *collector, old, here hostdescription.Description) {
	if old.Hardware.CPU == nil || here.Hardware.CPU == nil || len(here.Hardware.CPU.Features) == 0 {
		return
	}
	var lacking []string
	for _, f := range watchedFeatures {
		if slices.Contains(old.Hardware.CPU.Features, f) && !slices.Contains(here.Hardware.CPU.Features, f) {
			lacking = append(lacking, f)
		}
	}
	if len(lacking) > 0 {
		c.conflict("cpu-features", "cpu", "Use images or builds without these instructions, or another server.",
			"The old CPU had %s and this one lacks it: programs built for it may not start.", strings.Join(lacking, ", "))
	}
}

func gpuRule(c *collector, old, here hostdescription.Description) {
	if len(old.Hardware.GPUs) > len(here.Hardware.GPUs) {
		c.conflict("gpu", "gpu", "Stacks that use a GPU need one here. Leave them out of the restore or change their setup.",
			"The old server had %d GPU and this one has %d: stacks that use one may not start.", len(old.Hardware.GPUs), len(here.Hardware.GPUs))
	}
}

func engineIn(es []hostdescription.Engine, id string) (hostdescription.Engine, bool) {
	i := slices.IndexFunc(es, func(e hostdescription.Engine) bool { return e.ID == id })
	if i < 0 {
		return hostdescription.Engine{}, false
	}
	return es[i], true
}

func dockerRule(c *collector, old, here hostdescription.Description) {
	for _, o := range old.Software.Engines {
		h, ok := engineIn(here.Software.Engines, o.ID)
		switch {
		case !ok && o.ID == "system":
			c.conflict("docker-missing", "docker", "Install Docker with the Qatlas Host recipe first, then restore the stacks.",
				"The old server had the system Docker engine and this one has none: its stacks cannot start before it is set up.")
		case !ok:
			c.info("docker-rootless", "docker", "Create the account and set up its engine before you restore its stacks.",
				"The old server had the engine %s, which this server lacks.", o.ID)
		case o.Version != "" && h.Version != "" && major(o.Version) > major(h.Version):
			c.info("docker-older", "docker", "Update Docker before the restore.",
				"The engine %s was version %s and is %s here: an older engine may not read what a newer one wrote.", o.ID, o.Version, h.Version)
		case o.DataRoot != "" && h.DataRoot != "" && o.DataRoot != h.DataRoot:
			c.info("docker-dataroot", "docker", "", "The engine %s kept its data at %s and keeps it at %s here.", o.ID, o.DataRoot, h.DataRoot)
		}
	}
}

func qhostRule(c *collector, old, here hostdescription.Description) {
	if old.Qhost.Version != "" && old.Qhost.Version != here.Qhost.Version {
		c.info("qhost-version", "qhost", "Update Qatlas Host on this server to the newer version before you restore its state.",
			"The old server ran Qatlas Host %s, this one runs %s: state files may differ in format.", old.Qhost.Version, here.Qhost.Version)
	}
	var missing []string
	for _, r := range old.Software.Recipes {
		if !slices.ContainsFunc(here.Software.Recipes, func(h hostdescription.Recipe) bool { return h.Name == r.Name }) {
			missing = append(missing, Mask(r.Name))
		}
	}
	if len(missing) > 0 {
		c.info("recipes", "qhost", "Install these tools with their recipes before you restore the stacks that use them.",
			"The old server had the recipe tools %s, which are not set up here.", nameList(missing))
	}
}

// rootless reports the engines a snapshot without description names.
func (c *collector) rootless(users []string, here hostdescription.Description) {
	var missing []string
	for _, u := range users {
		if _, ok := engineIn(here.Software.Engines, "rootless:"+u); !ok {
			missing = append(missing, Mask(u))
		}
	}
	if len(missing) > 0 {
		c.info("docker-rootless", "docker", "Create the account and set up its engine before you restore its stacks.",
			"The snapshot names rootless engines of the accounts %s, which this server lacks.", nameList(missing))
	}
}

func unavailableRule(c *collector, old, _ hostdescription.Description) {
	if len(old.Unavailable) == 0 {
		return
	}
	names := make([]string, 0, len(old.Unavailable))
	for _, u := range old.Unavailable {
		names = append(names, Mask(u.Name))
	}
	c.info("unavailable", "description", "", "The description lacks %d values (%s), so they are not compared.", len(names), nameList(names))
}
