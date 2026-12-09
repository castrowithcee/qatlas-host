package control

// SoftwareSecretsSetCommand stores secrets of a software recipe in the vault of the host service: its secret
// settings and the secrets its steps make on the host, such as a key that a tool prints. Only root may run it (it
// is a change). It never takes another credential name. The values reach the service in the arguments of a
// request, which the action log never records; nothing answers them back.
const SoftwareSecretsSetCommand = "software.secrets.set"

// SoftwareSecretsDeleteCommand removes secrets of a software recipe from the vault, by the same keys as
// SoftwareSecretsSetCommand. Only root may run it. A secret that is not there counts as removed.
const SoftwareSecretsDeleteCommand = "software.secrets.delete"

// SoftwareSecretsSetArgs are the arguments of SoftwareSecretsSetCommand: the recipe and the value of each secret
// by its key. Every key must be a secret setting of the recipe or a secret one of its steps makes.
type SoftwareSecretsSetArgs struct {
	Recipe  string            `json:"recipe"`
	Secrets map[string]string `json:"secrets"`
}

// SoftwareSecretsDeleteArgs are the arguments of SoftwareSecretsDeleteCommand: the recipe and the keys.
type SoftwareSecretsDeleteArgs struct {
	Recipe string   `json:"recipe"`
	Keys   []string `json:"keys"`
}
