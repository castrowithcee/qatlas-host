package cli

// storageShortHelp is the short form of the commands about the data the services keep.
var storageShortHelp = map[string]string{
	"storage": `storage shows the data that the host service and every deploy service keep, and cleans up what is expired.

- show lists each store with its size, its oldest entry and how long it keeps its data; a store with no retention shows none.
- clean applies the retention of every store at once and gives the free space back. It deletes only what the retention would delete anyway.
- Neither shows or changes raw data. show needs no sudo for an administrator in the group qhost; clean needs sudo. See 'qhost help stored-data'.

Example:
  qhost storage show`,

	"storage show": `show prints one line per store of the host service and of every deploy service: the service, the name, the size, the oldest entry and the retention.

- A store with no retention shows none.
- A service that cannot be asked is named in a warning and the others are still shown.
- --output json also gives size_bytes.

Example:
  qhost storage show`,

	"storage clean": `clean applies the retention of the stores of the host service and of every deploy service at once and shows what each store gave back.

- It deletes only what the retention would delete anyway, never more. Action logs lose only whole day files past their retention.
- The history database is compacted, which needs free space as large as its file; with too little, the store says so and expired data is still deleted.
- It asks first; without a terminal it needs --yes. --engine cleans one deploy service only.
- It needs sudo and is written to the action log.

Example:
  sudo qhost storage clean --yes`,
}
