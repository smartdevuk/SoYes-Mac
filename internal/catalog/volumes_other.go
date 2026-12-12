//go:build !darwin

package catalog

// Development harnesses on other Unix hosts use explicit mappings.
func volumes() []volume { return nil }
