package control

// The commands about what a coupled host lets this host, as a control station, run without an approval. They need the
// purpose area control and a pairing of StationRolePropose, as the commands about proposals, and fail with their codes
// or with one of the CodeOrder codes. Sending an order changes another host and needs ClassChange; the other two read.
const (
	// ControlPermissionsCommand asks a coupled host what it permits this station. Its arguments are
	// ControlPermissionsArgs, its answer is a StationPermissionsResult.
	ControlPermissionsCommand = "control.permissions"
	// ControlStationKeyCommand answers the fingerprint of the key of this station that a coupled host holds, which an
	// administrator there names to permit something. It asks no one, so it answers for a host that cannot be reached. Its
	// arguments are ControlPermissionsArgs, its answer is a ControlStationKeyResult.
	ControlStationKeyCommand = "control.station-key"
	// ControlOrderCommand signs one order and sends it to a coupled host, at most once. Its arguments are
	// ControlOrderArgs, its answer is a StationOrderResult that comes before the action has ended.
	ControlOrderCommand = "control.order"
	// ControlOrderStatusCommand asks a coupled host how an order of this station stands. Its arguments are
	// ControlOrderStatusArgs, its answer is a StationOrderResult.
	ControlOrderStatusCommand = "control.order-status"
	// ControlOrdersCommand asks a coupled host for the latest orders of this station. Its arguments are
	// ControlPermissionsArgs, its answer is a StationOrdersResult.
	ControlOrdersCommand = "control.orders"
)

// ControlPermissionsArgs names the coupled host, as HostEntry.Name.
type ControlPermissionsArgs struct {
	Host string `json:"host"`
}

// ControlStationKeyResult is the SHA256 fingerprint of the key the pairing with one host uses.
type ControlStationKeyResult struct {
	KeyFingerprint string `json:"key_fingerprint"`
}

// ControlOrderArgs names the coupled host, as HostEntry.Name, and exactly one change: the restart of a service, one of
// the OrderUpdates words, or a recipe, which is installed or with Configure set up again, with Settings as key=value
// and the default for every other. Number is the number of the order, 32
// random hexadecimal digits that the caller chooses, so that it can ask for the order even when the answer is lost.
type ControlOrderArgs struct {
	Host           string `json:"host"`
	RestartService string `json:"restart_service,omitempty"`
	Updates        string `json:"updates,omitempty"`
	Recipe         string `json:"recipe,omitempty"`
	// Settings and Configure go with Recipe only.
	Settings  []string `json:"settings,omitempty"`
	Configure bool     `json:"configure,omitempty"`
	Number    string   `json:"number"`
}

// What an order does with the updates of a host.
const (
	OrderUpdatesAll      = "all"
	OrderUpdatesSecurity = "security"
	// OrderUpdatesRefresh loads the list of packages and installs nothing.
	OrderUpdatesRefresh = "refresh"
)

// ControlOrderStatusArgs names the coupled host and the order.
type ControlOrderStatusArgs struct {
	Host   string `json:"host"`
	Number string `json:"number"`
}
