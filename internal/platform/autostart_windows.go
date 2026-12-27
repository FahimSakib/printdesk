//go:build windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
const appRegName = "PrintDesk"

// SetAutostart registers or removes PrintDesk from the current user's Windows Startup registry key (no admin rights needed).
func SetAutostart(enabled bool) error {
	if !enabled {
		cmd := exec.Command("reg", "delete", runKey, "/v", appRegName, "/f")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Run()
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	val := fmt.Sprintf(`"%s" --background`, exe)
	cmd := exec.Command("reg", "add", runKey, "/v", appRegName, "/t", "REG_SZ", "/d", val, "/f")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to enable Windows startup: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// IsAutostartEnabled reports whether the registry startup entry currently exists.
func IsAutostartEnabled() bool {
	cmd := exec.Command("reg", "query", runKey, "/v", appRegName)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run() == nil
}
