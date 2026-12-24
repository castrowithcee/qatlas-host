package movepreview

import "github.com/castrowithcee/qatlas-host/internal/control"

// What a finding rests on.
var (
	basisEngineSilent  = text("engine-silent", "the target did not answer for the engine")
	basisEngines       = text("engines", "the engines that answer this station on the target")
	basisStacks        = text("stacks", "the stacks the target lists")
	basisStacksPartly  = text("stacks-partly", "the target did not list its stacks in full")
	basisNoHistory     = text("no-history", "the source has no history of the load of these stacks")
	basisNoMemory      = text("no-memory", "the target did not give its memory")
	basisNoCores       = text("no-cores", "the target did not give its cores")
	basisNoSizes       = text("no-sizes", "the source has no measurement of these stacks")
	basisSizesPartly   = text("sizes-partly", "the source could not measure these stacks in full")
	basisSizes         = text("sizes", "the data folders, volumes and images as the source last measured them; images that share layers count more than once")
	basisNoFileSystem  = text("no-file-system", "the target could not read the file system")
	basisPorts         = text("ports", "the published ports of the compose files and the sockets that listen on the target")
	basisPortsDeclared = text("ports-declared", "the published ports of the compose files")
	basisPortsPartly   = text("ports-partly", "a compose file could not be read in full or the source did not answer")
	basisNoPorts       = text("no-ports", "the target did not give its ports in full")
)

func basisPeaks(days int) control.MoveText {
	return text("peaks", "the peak of each stack over up to %d days, added up; they do not all peak at once, so the sum is high", days)
}
