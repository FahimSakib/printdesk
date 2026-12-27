//go:build !windows

package platform

import (
	"log"
	"os/exec"
)

// OpenAdminWindow opens the Admin dashboard URL in the default browser on Linux/macOS preview builds.
func OpenAdminWindow(url string) {
	if _, err := exec.LookPath("xdg-open"); err == nil {
		_ = exec.Command("xdg-open", url).Start()
	}
}

// Notify logs incoming upload notifications on non-Windows preview builds.
func Notify(title, message string) {
	log.Printf("[notify] %s — %s", title, message)
}
