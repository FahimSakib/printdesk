//go:build windows

package printer

import (
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modWinspool            = syscall.NewLazyDLL("winspool.drv")
	procEnumPrintersW      = modWinspool.NewProc("EnumPrintersW")
	procGetDefaultPrinterW = modWinspool.NewProc("GetDefaultPrinterW")
	procDeviceCapabilities = modWinspool.NewProc("DeviceCapabilitiesW")
	modShell32             = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW      = modShell32.NewProc("ShellExecuteW")
)

const (
	printerEnumLocal       = 0x00000002
	printerEnumConnections = 0x00000004
	dcDuplex               = 7
	dcColorDevice          = 32
)

type printerInfo2W struct {
	pServerName         *uint16
	pPrinterName        *uint16
	pShareName          *uint16
	pPortName           *uint16
	pDriverName         *uint16
	pComment            *uint16
	pLocation           *uint16
	pDevMode            uintptr
	pSepFile            *uint16
	pPrintProcessor     *uint16
	pDatatype           *uint16
	pParameters         *uint16
	pSecurityDescriptor uintptr
	attributes          uint32
	priority            uint32
	defaultPriority     uint32
	startTime           uint32
	untilTime           uint32
	status              uint32
	cJobs               uint32
	averagePPM          uint32
}

func defaultPrinterName() string {
	var needed uint32
	procGetDefaultPrinterW.Call(0, uintptr(unsafe.Pointer(&needed)))
	if needed == 0 {
		return ""
	}
	buf := make([]uint16, needed)
	r1, _, _ := procGetDefaultPrinterW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&needed)))
	if r1 == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func probeCapability(name, port string, capability uintptr) bool {
	pName, _ := syscall.UTF16PtrFromString(name)
	pPort, _ := syscall.UTF16PtrFromString(port)
	r1, _, _ := procDeviceCapabilities.Call(
		uintptr(unsafe.Pointer(pName)),
		uintptr(unsafe.Pointer(pPort)),
		capability,
		0,
		0,
	)
	return int32(r1) > 0
}

// ListInstalled enumerates already-installed Windows printers via winspool.drv with zero external drivers.
func ListInstalled() ([]Info, error) {
	flags := uintptr(printerEnumLocal | printerEnumConnections)
	var needed, returned uint32
	procEnumPrintersW.Call(flags, 0, 2, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if needed == 0 {
		return []Info{}, nil
	}

	buf := make([]byte, needed)
	r1, _, err := procEnumPrintersW.Call(
		flags, 0, 2,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed),
		uintptr(unsafe.Pointer(&needed)),
		uintptr(unsafe.Pointer(&returned)),
	)
	if r1 == 0 {
		return nil, fmt.Errorf("EnumPrintersW failed: %w", err)
	}

	defName := defaultPrinterName()
	items := unsafe.Slice((*printerInfo2W)(unsafe.Pointer(&buf[0])), int(returned))
	out := make([]Info, 0, len(items))
	for _, it := range items {
		name := utf16PtrToString(it.pPrinterName)
		if name == "" {
			continue
		}
		port := utf16PtrToString(it.pPortName)
		driver := utf16PtrToString(it.pDriverName)
		status := "ready"
		if it.status != 0 {
			status = fmt.Sprintf("status:%d", it.status)
		}
		out = append(out, Info{
			Name:           name,
			Port:           port,
			Driver:         driver,
			Status:         status,
			IsDefault:      strings.EqualFold(name, defName),
			DetectedColor:  probeCapability(name, port, dcColorDevice),
			DetectedDuplex: probeCapability(name, port, dcDuplex),
			PaperSize:      "A4",
		})
	}
	return out, nil
}

// Print dispatches a PDF or image job directly to the selected installed Windows printer.
// PDFs use PDFium (fast vector GDI/EMF) when pdfium.dll is present, falling back cleanly to PowerShell.
// Returns the name of the engine actually used ("PDFium", "PowerShell fallback", or "PowerShell").
func Print(req Request) (string, error) {
	absPath, err := filepath.Abs(req.FilePath)
	if err != nil {
		return "", err
	}
	copies := req.Copies
	if copies < 1 {
		copies = 1
	}
	req.FilePath = absPath
	req.Copies = copies

	engine := "PowerShell"
	var script string
	switch req.FileKind {
	case "image":
		script = buildImagePrintScript(absPath, req.PrinterName, req.ColorMode == "color", req.Duplex, copies)
	case "pdf":
		if dllPath, ok := FindPDFiumDLL(); ok {
			if mode, pdfErr := printPDFWithPDFium(dllPath, req); pdfErr == nil {
				return mode, nil
			} else {
				log.Printf("[printer] PDFium failed, falling back to PowerShell: %v", pdfErr)
			}
		}
		engine = "PowerShell fallback"
		script = buildPDFPrintScript(absPath, req.PrinterName, req.ColorMode == "color", req.Duplex, copies, req.PageRange)
	default:
		return "", fmt.Errorf("file kind %q requires manual review and cannot auto-print", req.FileKind)
	}

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return engine, fmt.Errorf("windows print failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return engine, nil
}

// OpenFile opens a file in the user's default installed Windows application (used for Office review docs).
func OpenFile(path string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	target, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r1, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if r1 <= 32 {
		return fmt.Errorf("ShellExecuteW open failed (code %d)", r1)
	}
	return nil
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func buildImagePrintScript(path, printerName string, color, duplex bool, copies int) string {
	duplexVal := "Simplex"
	if duplex {
		duplexVal = "Vertical"
	}
	colorVal := "$false"
	if color {
		colorVal = "$true"
	}
	return fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$img = [System.Drawing.Image]::FromFile(%s)
$doc = New-Object System.Drawing.Printing.PrintDocument
$doc.PrinterSettings.PrinterName = %s
if (-not $doc.PrinterSettings.IsValid) { throw 'Selected printer is not valid or installed.' }
$doc.PrinterSettings.Copies = [int16]%d
$doc.PrinterSettings.Duplex = [System.Drawing.Printing.Duplex]::%s
$doc.DefaultPageSettings.Color = %s
foreach ($ps in $doc.PrinterSettings.PaperSizes) { if ($ps.Kind -eq 'A4') { $doc.DefaultPageSettings.PaperSize = $ps; break } }
$doc.add_PrintPage({
  param($sender, $e)
  $b = $e.PageSettings.PrintableArea
  $ratio = [Math]::Min($b.Width / $img.Width, $b.Height / $img.Height)
  $w = [int]($img.Width * $ratio)
  $h = [int]($img.Height * $ratio)
  $x = [int](($b.Width - $w) / 2)
  $y = [int](($b.Height - $h) / 2)
  $attr = New-Object System.Drawing.Imaging.ImageAttributes
  try {
    if (-not %s) {
      $cm = New-Object System.Drawing.Imaging.ColorMatrix
      $cm.Matrix00 = 0.3;  $cm.Matrix01 = 0.3;  $cm.Matrix02 = 0.3
      $cm.Matrix10 = 0.59; $cm.Matrix11 = 0.59; $cm.Matrix12 = 0.59
      $cm.Matrix20 = 0.11; $cm.Matrix21 = 0.11; $cm.Matrix22 = 0.11
      $attr.SetColorMatrix($cm)
    }
    $dest = New-Object System.Drawing.Rectangle $x, $y, $w, $h
    $e.Graphics.DrawImage($img, $dest, 0, 0, $img.Width, $img.Height, [System.Drawing.GraphicsUnit]::Pixel, $attr)
  } finally {
    $attr.Dispose()
  }
  $e.HasMorePages = $false
})
try {
  $doc.Print()
} finally {
  $doc.Dispose()
  $img.Dispose()
}
`, psQuote(path), psQuote(printerName), copies, duplexVal, colorVal, colorVal)
}

func buildPDFPrintScript(path, printerName string, color, duplex bool, copies int, pageRange string) string {
	duplexVal := "Simplex"
	if duplex {
		duplexVal = "Vertical"
	}
	colorVal := "$false"
	if color {
		colorVal = "$true"
	}
	return fmt.Sprintf(`
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$asTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation' + [char]96 + '1' })[0]
function Await($WinRtTask, $ResultType) {
  $asTask = $asTaskGeneric.MakeGenericMethod($ResultType)
  $netTask = $asTask.Invoke($null, @($WinRtTask))
  if (-not $netTask.Wait(60000)) { throw 'Timed out opening or reading PDF.' }
  return $netTask.Result
}
function AwaitAction($WinRtAction) {
  $m = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction' })[0]
  $netTask = $m.Invoke($null, @($WinRtAction))
  if (-not $netTask.Wait(60000)) { throw 'Timed out rendering PDF page.' }
}
[Windows.Storage.StorageFile,Windows.Storage,ContentType=WindowsRuntime] | Out-Null
[Windows.Data.Pdf.PdfDocument,Windows.Data.Pdf,ContentType=WindowsRuntime] | Out-Null
[Windows.Storage.Streams.InMemoryRandomAccessStream,Windows.Storage.Streams,ContentType=WindowsRuntime] | Out-Null
$file = Await ([Windows.Storage.StorageFile]::GetFileFromPathAsync(%s)) ([Windows.Storage.StorageFile])
$pdf = Await ([Windows.Data.Pdf.PdfDocument]::LoadFromFileAsync($file)) ([Windows.Data.Pdf.PdfDocument])
$rangeExpr = %s
$pages = New-Object System.Collections.Generic.List[int]
if ([string]::IsNullOrWhiteSpace($rangeExpr)) {
  for ($i = 1; $i -le $pdf.PageCount; $i++) { $pages.Add($i) }
} else {
  $seen = New-Object System.Collections.Generic.HashSet[int]
  foreach ($part in $rangeExpr.Split(',')) {
    $t = $part.Trim()
    if ($t -match '^(\d+)-(\d+)$') {
      for ($p = [int]$matches[1]; $p -le [int]$matches[2]; $p++) { if ($p -ge 1 -and $p -le $pdf.PageCount) { [void]$seen.Add($p) } }
    } elseif ($t -match '^\d+$') {
      $p = [int]$t; if ($p -ge 1 -and $p -le $pdf.PageCount) { [void]$seen.Add($p) }
    }
  }
  $arr = @($seen) | Sort-Object
  foreach ($p in $arr) { $pages.Add([int]$p) }
}
if ($pages.Count -eq 0) { throw 'No valid pages selected.' }
$script:idx = 0
$doc = New-Object System.Drawing.Printing.PrintDocument
$doc.PrinterSettings.PrinterName = %s
if (-not $doc.PrinterSettings.IsValid) { throw 'Selected printer is not valid or installed.' }
$doc.PrinterSettings.Copies = [int16]%d
$doc.PrinterSettings.Duplex = [System.Drawing.Printing.Duplex]::%s
$doc.DefaultPageSettings.Color = %s
foreach ($ps in $doc.PrinterSettings.PaperSizes) { if ($ps.Kind -eq 'A4') { $doc.DefaultPageSettings.PaperSize = $ps; break } }
$doc.add_PrintPage({
  param($sender, $e)
  $pageNum = $pages[$script:idx] - 1
  $pg = $pdf.GetPage([uint32]$pageNum)
  $opts = New-Object Windows.Data.Pdf.PdfPageRenderOptions
  $opts.DestinationWidth = [uint32]([Math]::Round($pg.Size.Width * 3))
  $opts.DestinationHeight = [uint32]([Math]::Round($pg.Size.Height * 3))
  $stream = New-Object Windows.Storage.Streams.InMemoryRandomAccessStream
  AwaitAction ($pg.RenderToStreamAsync($stream, $opts))
  $netStream = [System.IO.WindowsRuntimeStreamExtensions]::AsStreamForRead($stream)
  $img = [System.Drawing.Image]::FromStream($netStream)
  $attr = New-Object System.Drawing.Imaging.ImageAttributes
  try {
    $b = $e.PageSettings.PrintableArea
    $ratio = [Math]::Min($b.Width / $img.Width, $b.Height / $img.Height)
    $w = [int]($img.Width * $ratio)
    $h = [int]($img.Height * $ratio)
    $x = [int](($b.Width - $w) / 2)
    $y = [int](($b.Height - $h) / 2)
    if (-not %s) {
      $cm = New-Object System.Drawing.Imaging.ColorMatrix
      $cm.Matrix00 = 0.3;  $cm.Matrix01 = 0.3;  $cm.Matrix02 = 0.3
      $cm.Matrix10 = 0.59; $cm.Matrix11 = 0.59; $cm.Matrix12 = 0.59
      $cm.Matrix20 = 0.11; $cm.Matrix21 = 0.11; $cm.Matrix22 = 0.11
      $attr.SetColorMatrix($cm)
    }
    $dest = New-Object System.Drawing.Rectangle $x, $y, $w, $h
    $e.Graphics.DrawImage($img, $dest, 0, 0, $img.Width, $img.Height, [System.Drawing.GraphicsUnit]::Pixel, $attr)
  } finally {
    $attr.Dispose(); $img.Dispose(); $netStream.Dispose(); $stream.Dispose(); $pg.Dispose()
  }
  $script:idx++
  $e.HasMorePages = ($script:idx -lt $pages.Count)
})
try {
  $doc.Print()
} finally {
  $doc.Dispose()
}
`, psQuote(path), psQuote(pageRange), psQuote(printerName), copies, duplexVal, colorVal, colorVal)
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	return syscall.UTF16ToString((*[1 << 16]uint16)(unsafe.Pointer(p))[:])
}
