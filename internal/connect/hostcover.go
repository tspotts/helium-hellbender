package connect

// HostCover is the names that a `Match host ... exec` line of the ssh config
// covers. Not built yet.
type HostCover struct{}

// NewHostCover reads the files of the ssh config.
func NewHostCover(files, passthrough []string) *HostCover { return nil }

// Covers reports whether name is covered.
func (c *HostCover) Covers(name string) bool { return false }
