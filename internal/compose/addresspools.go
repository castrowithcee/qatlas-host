package compose

import (
	"errors"
	"strings"
)

// poolsUsedUp are the ways Docker says that it has no address range left for one more network, matched on the lowercase
// output. The second is that of newer versions.
var poolsUsedUp = []string{"predefined address pools have been fully subscribed", "non-overlapping ipv4 address pool", "non-overlapping ipv6 address pool"}

// addressPoolError is the cause of a network Docker could not make, with the way out.
type addressPoolError struct{ err error }

func (e *addressPoolError) Error() string {
	return "Docker has no free address range left for another network. Remove networks that no container uses (docker network prune), " +
		"or add ranges to default-address-pools in the daemon.json of Docker and restart Docker"
}
func (e *addressPoolError) Unwrap() error { return e.err }

// explainAddressPools returns err unchanged unless the failed call ended with a non-zero exit and its output shows that
// the address ranges of Docker are used up. The output is only matched; nothing of it is taken over.
func explainAddressPools(output string, err error) error {
	var exit *ExitError
	if !errors.As(err, &exit) {
		return err
	}
	low := strings.ToLower(output)
	for _, m := range poolsUsedUp {
		if strings.Contains(low, m) {
			return &addressPoolError{err}
		}
	}
	return err
}
