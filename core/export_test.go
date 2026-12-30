package core

import "time"

// SetNow lets a test go on in time.
func (c *Core) SetNow(now func() time.Time) { c.now = now }
