package control

// SoftwareSecretsSetCommand stores secret settings of a software recipe in the vault of the host service. Only
// root may run it (it is a change). It takes the secret settings of registered recipes only, never another
// credential name. The values reach the service in the arguments of a request, which the action log never
// records; nothing answers them back.
const SoftwareSecretsSetCommand = "software.secrets.set"

// SoftwareSecretsSetArgs are the arguments of SoftwareSecretsSetCommand: the recipe and the value of each secret
// setting by its key. Every key must be a secret setting of the recipe.
type SoftwareSecretsSetArgs struct {
	Recipe  string            `json:"recipe"`
	Secrets map[string]string `json:"secrets"`
}
