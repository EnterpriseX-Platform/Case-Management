package store

// UndoTenant takes everything of an organisation away whose creation failed.
// The store in memory cannot roll back; Postgres does, and has no such thing.
func (m *Memory) UndoTenant(key string) {
	memDel(m, "platform.tenant", key)
	m.kidMu.Lock()
	delete(m.kids, key)
	m.kidMu.Unlock()
}
