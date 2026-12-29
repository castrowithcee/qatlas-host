package cli

// tuiLongOverview is the part of the long help that describes the Overview area.
const tuiLongOverview = "Overview shows the display name of the host when it has one, the load of the host, CPU, load, memory, swap and each file system, live while it is\n" +
	"open, then cards that count the stacks by state, updates, unhealthy containers and open proposals, the\n" +
	"services, the stacks that need attention and the latest runs; enter on a card or line opens its page or\n" +
	"stack, and esc leads back. A change made with host apply --revert-after that nobody confirmed yet shows\n" +
	"first, with the time left; the interface names it when it starts, and enter hands the terminal to sudo qhost host\n" +
	"confirm, which works only from a new SSH login, not from tmux, screen or the old session. Without a\n" +
	"confirmation the host takes the change back at the deadline.\n"

// tuiLongMore completes the long help of qhost tui; it sits outside newTUICommand so the function does not grow.
const tuiLongMore = "\n\n" +
	"On a computer without a service of qhost, a user who is not root gets the interface of the own control station first: it shows only\n" +
	"Control and the settings of this device, sets a station up with a passphrase and locks it with ctrl+l. 'manage this host' (H) there leads\n" +
	"to the interface described above. The station needs no root and no service, see 'qhost control hosts --help'.\n\n" +
	"In Deployment, Maintenance window shows the window of every deploy service with its origin (host or own), changes the host\n" +
	"window, sets an own window for the chosen instance or lets it follow the host again (see qhost help\n" +
	"maintenance-window). Webhooks shows the webhook receiver with its state, address and number of hooks; n sets\n" +
	"it up through sudo qhost hook-service setup and e changes its address (see qhost help hook-setup).\n" +
	"Settings > Host channels also shows the vault that encrypts the credentials of the host service: $ sets it up, opens a\n" +
	"locked one with a pasted passphrase or recovery key, and changes it (see qhost help host-vault).\n" +
	"Notifications adds, tests and removes notification channels. With several deploy services Credentials and\n" +
	"Notifications show one instance, which I chooses, and never touch another; the Maintenance window page uses\n" +
	"that choice for the own window.\n\n" +
	"Deployment > Stacks also offers start, stop and restart (a stopped stack shows as stopped) and the registry query on the\n" +
	"cursor stack or on the stacks ticked with space. With more than one Docker engine it groups the folders in a\n" +
	"section for each engine, the cursor passing from one to the next; an engine whose deploy service cannot be\n" +
	"asked appears as a note. I on a folder opens its files (see qhost help host-tui), as I in the stack detail does\n" +
	"at the folder of the stack; N opens its uncommitted changes to show, commit or discard them (see qhost help\n" +
	"sources) and h its history (commits, files, diff). In Deployment > Runs, l opens the log of the service and o chooses its\n" +
	"minimum level.\n\n" +
	"The stack detail sets and deletes the secrets of the stack (the value is hidden) and restores an older backup.\n" +
	"Its Webhooks section lists the hooks of the stack with their ids: h adds a hook through sudo qhost hook add and\n" +
	"shows its secret address once in a dialog (it is kept nowhere), j removes the hook you choose after a question\n" +
	"through sudo qhost hook remove. Its Grants section lists the grants of the stack with their state: z grants an\n" +
	"action to a user and g withdraws the grant you choose, each after a question through sudo qhost grant add or\n" +
	"remove (an action a grant covers needs no sudo). It says when the update trigger window leaves a hook without\n" +
	"effect or the receiver is not set up.\n\n" +
	"Deployment > Containers lists every container of the host by own stack, foreign project and single container with state\n" +
	"and a detail, and reads again every 5 seconds while it is shown; the stack detail lists the containers of its\n" +
	"stack. s, S and ctrl+r start, stop and restart the container on the cursor or in the detail after a question, also a\n" +
	"foreign or single one, and n on a foreign project takes it over as a stack folder or moves it into a source that\n" +
	"exists (see qhost help sources). l opens the output of the container on the cursor, or in the stack detail of\n" +
	"all containers of the stack; it follows once a second and takes a period with T and a search with /.\n\n" +
	"U on every page updates qhost itself: it checks for a newer release, asks, and installs it through sudo qhost\n" +
	"update (without sudo as root). The interface then reports the new version and offers to quit; it does not\n" +
	"restart itself, and the old version keeps running until you start it again.\n\n" +
	"The header shows the running version. The states, the messages, the load of the host and the note on a newer stable release\n" +
	"(\"Update <newer>\", which a click installs like U) stand in a status bar in the last line; Settings > Appearance can\n" +
	"put them into the header instead. qhost looks for it in the background at start and at most once a day, silently on failure and never\n" +
	"in a development build. Switch the check off under Settings > General or with QHOST_NO_UPDATE_CHECK=1, which wins."
