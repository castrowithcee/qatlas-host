package servicetest

import "context"

// SetDeployedRef accepts every ref; the fake keeps none.
func (c *copyOf) SetDeployedRef(context.Context, string, string) error { return nil }
