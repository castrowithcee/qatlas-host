package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(110, helptopics.Topic{Name: "data-directories", Short: "Missing data directories of a stack: the data-dir-missing finding and how to resolve it", Text: dataDirectoriesShort, Full: dataDirectoriesTopic})
}

const dataDirectoriesTopic = `A data directory is a bind mount source inside the stack folder that git does not track, for example ./data/db. If it is missing when a container starts, Docker creates it owned by root, and an image that runs as another user then cannot write to it.

The finding data-dir-missing:
- Before a run touches the stack, the service reads the bind mount sources inside the stack folder from the rendered Compose configuration and finds the user each image runs as. A missing, unversioned directory of a service that does not run as root stops the run with this finding, which lists the paths relative to the stack folder, the user the container runs as (UID:GID) and the owner (UID:GID) the image user suggests, when it is known.
- Owner in a rootless engine: the container user is not a host user. The service converts the suggested owner through the ID mapping of the running engine (the user namespace its containers run in), so container user 1234 becomes the host UID that stands for it, and UID and GID are converted separately. The finding and the commands show both the container user and the host owner. Container UID 0 is the user of the instance. When a UID or GID lies outside the mapped range, or the mapping cannot be read, no owner is suggested and the finding says why; it does not block, give --owner yourself.
- The finding clears and the same commit runs by itself as soon as all listed directories exist. A manual run (qhost stack deploy) checks again. Nothing is created without you.
- Directories of services that run as root, named volumes, files and tracked paths are not part of the finding.

Resolving it (run with sudo):
- In the terminal interface, open the stack detail, check the owner and mode, and confirm the creation. Without sudo the question shows the command sudo qhost stack datadir with that owner and mode and runs it through sudo after y; sudo asks for the password.
- qhost stack datadir <stack> [--owner UID:GID] [--mode 0750] --yes creates the listed directories and then starts a run of the stack. Without --yes it asks at a terminal and otherwise only prints what it would create. The owner comes from --owner or from the finding; the mode is 0750 unless given.
- Existing directories are never changed and nothing outside the stack folder is touched. A symlink on the way refuses the creation. Only a listed directory gets the owner; a missing parent gets the owner of the nearest existing parent and a mode of at least 0750, in every engine, so the deploy service of the engine can still search the path.
- A bind mount source that cannot be examined, for example because a parent is not accessible, is not skipped: the run fails and names the path and the error.
- If you create the directories yourself, set the owner the container user needs; the service takes them as they are.`
