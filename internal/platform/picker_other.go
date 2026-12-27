//go:build !windows

package platform

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
)

// PickFolder opens a native folder selection dialog via zenity or kdialog when available.
// Returns an empty path and nil error if the user cancels.
func PickFolder(initialDir string) (string, error) {
	if p, err := exec.LookPath("zenity"); err == nil {
		args := []string{"--file-selection", "--directory", "--title=Select PrintDesk upload folder"}
		if initialDir != "" {
			args = append(args, "--filename="+strings.TrimRight(initialDir, "/")+"/")
		}
		cmd := exec.Command(p, args...)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		err := cmd.Run()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
				return "", nil // user cancelled
			}
			return "", err
		}
		return strings.TrimSpace(stdout.String()), nil
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		args := []string{"--getexistingdirectory", initialDir}
		if initialDir == "" {
			args[1] = "."
		}
		cmd := exec.Command(p, args...)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		err := cmd.Run()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
				return "", nil // user cancelled
			}
			return "", err
		}
		return strings.TrimSpace(stdout.String()), nil
	}
	return "", errors.New("native folder picker unavailable on this OS — type the folder path manually")
}
