//go:build !windows

package printer

import (
	"fmt"
	"log"
	"os/exec"
	"strings"
	"time"
)

// ListInstalled detects CUPS printers on Linux if available, and provides the shop's
// reference Epson L3110 & Toshiba 2323AM as preview entries when no printers are installed.
func ListInstalled() ([]Info, error) {
	var list []Info
	if out, err := exec.Command("lpstat", "-p").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[0] == "printer" {
				name := fields[1]
				status := "ready"
				if strings.Contains(line, "disabled") {
					status = "offline"
				}
				list = append(list, Info{
					Name:           name,
					Port:           "CUPS",
					Driver:         "system",
					Status:         status,
					DetectedColor:  true,
					DetectedDuplex: false,
					PaperSize:      "A4",
				})
			}
		}
	}

	if len(list) == 0 {
		list = []Info{
			{
				Name:             "TOSHIBA e-STUDIO2323AM",
				Port:             "USB001 (Preview)",
				Driver:           "TOSHIBA e-STUDIO Universal",
				Status:           "ready",
				IsDefault:        true,
				IsVirtualPreview: true,
				DetectedColor:    false,
				DetectedDuplex:   true,
				PaperSize:        "A4",
			},
			{
				Name:             "EPSON L3110 Series",
				Port:             "USB002 (Preview)",
				Driver:           "EPSON L3110 Series",
				Status:           "ready",
				IsVirtualPreview: true,
				DetectedColor:    true,
				DetectedDuplex:   false,
				PaperSize:        "A4",
			},
		}
	}
	return list, nil
}

// Print simulates spooling on non-Windows review builds so the Admin queue & workflow can be previewed cleanly.
func Print(req Request) (string, error) {
	log.Printf("[preview-print] printer=%q color=%s duplex=%v copies=%d range=%q file=%q",
		req.PrinterName, req.ColorMode, req.Duplex, req.Copies, req.PageRange, req.FilePath)
	time.Sleep(450 * time.Millisecond)
	return "Preview", nil
}

// OpenFile opens a file with xdg-open on Linux for manual review preview.
func OpenFile(path string) error {
	if _, err := exec.LookPath("xdg-open"); err != nil {
		return fmt.Errorf("xdg-open not found on this system: %s", path)
	}
	return exec.Command("xdg-open", path).Start()
}
