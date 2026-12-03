package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(40, helptopics.Topic{Name: "credentials", Short: "The deploy keys and stored credentials", Text: credentialsShort, Full: credentialsTopic})
}

const credentialsTopic = `The service keeps its own secrets in a private store that only the service user can read. Listing the credentials runs without sudo for an administrator in the group qhost; setting and deleting need sudo, because they change the service.

Each deploy service, the one of the system engine and the instance of each rootless engine, keeps its own deploy keys, credentials and pinned host keys, and none receives those of another. qhost credential, qhost repo probe and qhost key without --dir take --engine system or --engine rootless:<user>; without it they mean the system engine, or, when its deploy service is not set up, the only instance, and with several instances and no deploy service of the system engine they need --engine. qhost key with --dir reaches the engine that has the folder bound; for a folder that is not bound yet it follows the same rule as without --dir, and so does qhost source compare.

Deploy keys:
- Every remote stack folder has its own key, because a git platform accepts a deploy key in one repository only. The first folder uses the key without --dir; every further one needs its own before qhost repo set binds it.
- qhost key generate [--dir <path>]: create an Ed25519 key in the service for the stack folder and print its public part and SHA256 fingerprint; the folder need not be bound yet
- qhost key generate --replace: replace an existing key; without --replace an existing key is kept and the command refuses
- qhost key set [--dir <path>] [--file <path>]: store an existing key, for example from a password manager, instead of generating one; paste it at the prompt (hidden, ends with the END line), pipe it on standard input, or name a key file. It must be an OpenSSH private key without passphrase, Ed25519 or RSA of at least 3072 bits, at most 16 KiB. It prints the public part like generate; --replace replaces an existing key.
- qhost key show [--dir <path>]: print the public part again
- Enter the public part as a deploy key in the git platform of that folder's repository. A folder whose key pushes (a version change or revert, qhost source remote) needs write access to the repository. The private key never leaves the service.

Credentials:
- qhost credential set <name>: store a registry token or notification credential; the value is read without echo at a terminal, or from standard input when piped, and never from an argument
- qhost credential list: show names and modification times, never values
- qhost credential delete <name> [--yes]: remove a credential after a question (--yes answers it; without a terminal it is required)
- A name has 1 to 64 characters: lowercase letters, digits, '.', '_' or '-', starting with a letter.
- Registry login for update checks and image pulls: name the credential "registry." plus the registry host in lowercase with ':' written as '-' (Docker Hub: registry.docker.io), with the value <user>:<token>. Without such a credential the registry is asked anonymously. The deploy service takes registry logins only from this store, through its own Docker configuration and credential helper, so a docker login made anywhere else does not apply to its stacks.
- GitHub token for changelogs: name the credential "github.com", with the token alone as value. It is sent only to the GitHub API and raises the rate limit; without it GitHub is asked anonymously.
- A stored value is not shown again and is removed from the service's log output.`
