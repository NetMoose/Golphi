package backend

// WindowInput temporarily blocks user input to a form and its descendants
// during exit approval. Programmatic updates must remain available.
type WindowInput interface {
	SetInputEnabled(Peer, bool) error
}
