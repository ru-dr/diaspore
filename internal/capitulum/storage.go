package capitulum

// applyStore merges a reply's store into the node's saved state; a nil value deletes the key (PROTOCOL.md 5.2).
// Map order does not matter here: each key is set or deleted on its own.
func (c *Capitulum) applyStore(name string, store map[string]*string) {
	for k, v := range store {
		if v == nil {
			delete(c.stored[name], k)
		} else {
			c.stored[name][k] = *v
		}
	}
}

// Stored returns a copy of a node's saved state, the same map its next init will carry.
func (c *Capitulum) Stored(name string) map[string]string {
	return copyMap(c.stored[name])
}
