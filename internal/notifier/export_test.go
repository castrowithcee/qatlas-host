package notifier

// SetIdle sets the hook the digest goroutine calls each time it starts to wait.
func SetIdle(c *DispatchConfig, f func(collected int)) { c.idle = f }
