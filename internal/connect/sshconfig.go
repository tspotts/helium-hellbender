package connect

// SSHConfigFiles returns the files ssh reads for its configuration.
func SSHConfigFiles() []string { return nil }

// NoNameBlocks reports whether no block of the ssh config files can be
// specific to one host name, so that the per-name ssh config probe would find
// nothing. It is false whenever it cannot be sure.
func NoNameBlocks(files, passthrough []string) bool { return false }
