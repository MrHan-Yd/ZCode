package app

func (c *PluginStoreController) fire() {
	if c == nil {
		return
	}
	c.mu.Lock()
	notify, closed := c.notify, c.closed
	c.mu.Unlock()
	if !closed && notify != nil {
		notify()
	}
}
