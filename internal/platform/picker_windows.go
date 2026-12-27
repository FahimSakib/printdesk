//go:build windows

package platform

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// PickFolder opens a native Windows folder selection dialog.
// Returns an empty path and nil error if the user cancels.
func PickFolder(initialDir string) (string, error) {
	ps := `
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$dlg = New-Object System.Windows.Forms.FolderBrowserDialog
$dlg.Description = 'Select PrintDesk upload folder'
$dlg.ShowNewFolderButton = $true
$init = $env:PD_INITIAL_DIR
if ($init -and (Test-Path -LiteralPath $init)) { $dlg.SelectedPath = $init }
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$owner.Opacity = 0
$owner.ShowInTaskbar = $false
$res = $dlg.ShowDialog($owner)
$owner.Dispose()
if ($res -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::Out.Write($dlg.SelectedPath)
}
`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", ps)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "PD_INITIAL_DIR="+initialDir)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("folder picker failed: %s", msg)
		}
		return "", fmt.Errorf("folder picker failed: %w", err)
	}
	return strings.TrimSpace(stdout.String()), nil
}
