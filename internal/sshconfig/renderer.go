package sshconfig

// RenderMode selects whether rendered output targets ~/.ssh/config.d/sshm.conf
// or a standalone flattened ~/.ssh/config during rollback.
type RenderMode int

const (
	RenderManaged RenderMode = iota
	RenderFlattened
)
