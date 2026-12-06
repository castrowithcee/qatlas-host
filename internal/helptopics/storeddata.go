package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(175, helptopics.Topic{Name: "stored-data", Short: "The data the host service and the deploy services keep: size, oldest entry, retention and the cleanup", Text: storageShort, Full: storageTopic})
}

const storageShort = `The host service and every deploy service keep data over time: the history of the host load, action logs, service logs, proposals and more. qhost storage shows each store and cleans up what is expired.

- qhost storage show lists each store with its service (host, system or rootless:<user>), name, size, oldest entry and retention. A store with no retention shows none: nothing removes its data.
- sudo qhost storage clean applies the retention of every store at once, or of one deploy service with --engine, and shows what each store gave back.
- Cleaning deletes only what the retention would delete anyway, never more. Action logs lose only whole day files past their retention, so their hash chain stays intact. Backups follow the rules of their stack.
- Compacting the history database needs free space as large as the file. With too little, the store says so and the expired data is still deleted.
- Neither command shows or changes raw data. show needs no sudo for an administrator in the group qhost; clean needs sudo and is written to the action log.

Examples:
- qhost storage show
- sudo qhost storage clean --yes

The complete text is in the manual: man qhost.`

const storageTopic = `The host service and each deploy service (the one of the system engine and the instance of each rootless engine) keep data in stores: the history of the host load, the action log, the service log, proposals, release notes and others. Each service reports its own stores over its own channel; the host service reads no state of a deploy service. qhost storage show asks all of them and lists one line per store.

What the overview shows:
- service: host, system or rootless:<user>.
- name: the store in plain words.
- size: the space the store takes on disk. With --output json the field size_bytes holds the number of bytes, and store holds the stable key of the file or folder.
- oldest: the time of the oldest entry, empty when the store is empty or its entries have no time.
- retention: how long the store keeps its data, as a time, a number of entries or a rule in words. A store with no retention shows none; its data stays until it is removed by hand.
A service that cannot be asked, for example because it is not running, is named in a warning on standard error and the others are still shown. The command fails only when none answers.

The overview shows no raw data: no table rows, no log lines, no values. It cannot change anything, and it runs without sudo for an administrator in the group qhost.

Cleaning:
- sudo qhost storage clean applies the retention of every store of the host service and of every deploy service at once. --engine <id> limits it to the deploy service of one engine. It asks first (default no); without a terminal it refuses unless --yes is given, and with --agent --yes is always needed.
- It deletes only what the retention would delete anyway, never more. A store with no retention is not touched.
- Action logs form a hash chain. They are shortened only by whole day files that are older than their retention, never rewritten, so the chain stays verifiable (qhost audit verify).
- Backups of stacks follow the rules of each stack (qhost help backups) and are not cleaned by a rule of their own here.
- The history database of the host load is compacted after its expired values are deleted, which returns the free space to the file system. Compacting writes a copy of the file first, so the folder needs as much free space as the file is large. The command checks this before it starts; with too little space it deletes the expired values, leaves the file as it is and reports the store as not compacted.
- The result lists each store with the bytes it gave back and a note where something did not work. If a service cannot be reached, the command reports the others and ends with exit code 1.
- Every cleanup is written to the action log of the service that did it. Cleaning needs root because it deletes data.

Nothing is cleaned automatically by this command: the services apply their retention on their own, and clean only does it at once and returns the space.
`
