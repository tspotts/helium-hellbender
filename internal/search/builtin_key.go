package search

// IsBuiltinKey reports whether key, already folded, is the name or an alias of
// a Built-in key.
func IsBuiltinKey(key string) bool { return isBuiltin(key) }
