package control

// The commands of the vault of the host service, which encrypts its credentials. Reading the status is for every
// administrator; every other command is root only. A passphrase or a recovery key reaches the service only in the
// arguments of a request, which the action log never records; a person types it at the terminal of the client.
const (
	VaultStatusCommand     = "vault.status"
	VaultSetupCommand      = "vault.setup"
	VaultUnlockCommand     = "vault.unlock"
	VaultModeCommand       = "vault.mode"
	VaultPassphraseCommand = "vault.passphrase"
	VaultRecoveryCommand   = "vault.recovery"
)

// The answers of the vault commands and of every function that needs the credentials of the host service.
const (
	// CodeVaultLocked answers a function that needs the credentials while the vault is locked.
	CodeVaultLocked = "vault-locked"
	// CodeNoVault answers a vault command that needs a vault the host service does not have.
	CodeNoVault = "no-vault"
	// CodeVaultExists answers VaultSetupCommand when the host service has a vault already.
	CodeVaultExists = "vault-exists"
	// CodeWrongPassphrase and CodeWrongRecoveryKey answer a passphrase or a recovery key that does not open the vault.
	CodeWrongPassphrase  = "wrong-passphrase"
	CodeWrongRecoveryKey = "wrong-recovery-key"
)

// The states of the vault in VaultStatusResult.
const (
	// VaultNone means the host service has no vault: its credentials lie unencrypted, readable by the service only.
	VaultNone   = "none"
	VaultLocked = "locked"
	VaultOpen   = "open"
)

// The reasons a vault stayed locked at the start of the host service.
const (
	// VaultReasonStrict means the vault opens only by a person.
	VaultReasonStrict = "strict"
	// VaultReasonNoMachineKey means systemd passed no machine key.
	VaultReasonNoMachineKey = "no-machine-key"
	// VaultReasonWrongMachineKey means the machine key systemd passed does not open the vault.
	VaultReasonWrongMachineKey = "wrong-machine-key"
	// VaultReasonFailed means the vault could not be read; the log of the host service tells why.
	VaultReasonFailed = "failed"
)

// VaultStatusResult answers VaultStatusCommand. Strict says the vault opens only by a person and has no machine key.
// Reason is set while the vault is locked. Plain counts the credentials that lie unencrypted: all of them without a
// vault, or what an interrupted setup left behind. RenewKeys says the move of the vault to a hybrid key is still open,
// because a key still is an X25519 key; an older service never sets it.
type VaultStatusResult struct {
	State     string `json:"state"`
	Strict    bool   `json:"strict,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Plain     int    `json:"plain,omitempty"`
	RenewKeys bool   `json:"renew_keys,omitempty"`
}

// VaultSetupArgs are the arguments of VaultSetupCommand: the passphrase of the new vault and whether it opens only
// by a person. The setup takes the credentials the service holds into the vault and then removes them unencrypted.
type VaultSetupArgs struct {
	Passphrase string `json:"passphrase"`
	Strict     bool   `json:"strict,omitempty"`
}

// VaultKeysResult answers VaultSetupCommand, VaultModeCommand and VaultRecoveryCommand with the keys they create,
// each exactly once. RecoveryKey is for a person to keep. MachineKey is an age identity file that root stores where
// systemd passes it to the host service at its start; it is empty in the strict way.
type VaultKeysResult struct {
	RecoveryKey string `json:"recovery_key,omitempty"`
	MachineKey  string `json:"machine_key,omitempty"`
}

// VaultUnlockArgs are the arguments of VaultUnlockCommand: exactly one of the passphrase and the recovery key. It
// answers with VaultStatusResult.
type VaultUnlockArgs struct {
	Passphrase  string `json:"passphrase,omitempty"`
	RecoveryKey string `json:"recovery_key,omitempty"`
}

// VaultModeArgs are the arguments of VaultModeCommand: the passphrase and the way the vault opens after a restart.
// The strict way removes the machine key from the vault, so the stored one no longer opens it; the standard way
// answers a new machine key.
type VaultModeArgs struct {
	Passphrase string `json:"passphrase"`
	Strict     bool   `json:"strict,omitempty"`
}

// VaultPassphraseArgs are the arguments of VaultPassphraseCommand: exactly one of the current passphrase and the
// recovery key, and the new passphrase. The recovery key and the machine key stay valid.
type VaultPassphraseArgs struct {
	Passphrase    string `json:"passphrase,omitempty"`
	RecoveryKey   string `json:"recovery_key,omitempty"`
	NewPassphrase string `json:"new_passphrase"`
}

// VaultRecoveryArgs are the arguments of VaultRecoveryCommand, which replaces the recovery key and answers the new
// one.
type VaultRecoveryArgs struct {
	Passphrase string `json:"passphrase"`
}
