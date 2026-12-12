package defaultcluster

// WithoutCountCheck turns off the applier's own check of the plan's
// cap, so that a test shows the namespace's quota refuses alone.
func (c *Contained) WithoutCountCheck() *Contained {
	c.noCountCheck = true
	return c
}
