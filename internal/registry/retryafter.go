package registry

import (
	"errors"
	"time"
)

// retryAfterError is the answer of a registry that limits requests, with the wait it asked for.
type retryAfterError struct {
	error
	after time.Duration
}

func (e retryAfterError) Unwrap() error { return e.error }

// RetryAfter is the wait, in whole seconds, a registry asked for with its rate-limit answer in err; zero when err
// is another failure or the answer named none.
func RetryAfter(err error) time.Duration {
	var ra retryAfterError
	if errors.As(err, &ra) {
		return ra.after
	}
	return 0
}
