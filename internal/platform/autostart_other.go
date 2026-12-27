//go:build !windows

package platform

// SetAutostart is a no-op stub on non-Windows preview builds.
func SetAutostart(enabled bool) error {
	return nil
}

// IsAutostartEnabled always returns false on non-Windows preview builds.
func IsAutostartEnabled() bool {
	return false
}
