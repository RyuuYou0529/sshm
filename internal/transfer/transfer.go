package transfer

import "sshm/internal/model"

// IPConflict pairs an incoming export host with an existing local host sharing the same IP.
type IPConflict struct {
	Existing model.Host
	Incoming model.ExportHost
}
