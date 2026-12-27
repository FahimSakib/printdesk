//go:build !windows

package platform

// RunTray is a no-op on non-Windows platforms.
func RunTray(cfg TrayConfig, done <-chan struct{}) {}
