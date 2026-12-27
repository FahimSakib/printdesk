//go:build windows

package printer

import (
	"fmt"
	"log"
	"math"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

const (
	// PDFium rendering flags (from fpdfview.h).
	fpdfGrayscale = 0x08
	fpdfPrinting  = 0x800
	fpdfAnnot     = 0x01

	// Windows DEVMODEW dmFields flags (from wingdi.h).
	dmOrientation = 0x00000001
	dmPaperSize   = 0x00000002
	dmCopies      = 0x00000100
	dmColor       = 0x00000800
	dmDuplex      = 0x00001000

	dmOrientPortrait  = 1
	dmOrientLandscape = 2
	dmPaperA4         = 9
	dmColorMonochrome = 1
	dmColorColor      = 2
	dmDupSimplex      = 1
	dmDupVertical     = 2

	dmOutBuffer = 2
	dmInBuffer  = 8

	// GetDeviceCaps indices.
	gdiHorzRes = 8
	gdiVertRes = 10

	// PDFium bitmap formats & GDI DIB constants.
	fpdfBitmapBGRx = 3
	biRGB          = 0
	dibRGBColors   = 0
	srcCopy        = 0x00CC0020
)

var (
	modGdi32                 = syscall.NewLazyDLL("gdi32.dll")
	procOpenPrinterW         = modWinspool.NewProc("OpenPrinterW")
	procClosePrinter         = modWinspool.NewProc("ClosePrinter")
	procDocumentPropertiesW  = modWinspool.NewProc("DocumentPropertiesW")
	procCreateDCW            = modGdi32.NewProc("CreateDCW")
	procDeleteDC             = modGdi32.NewProc("DeleteDC")
	procStartDocW            = modGdi32.NewProc("StartDocW")
	procEndDoc               = modGdi32.NewProc("EndDoc")
	procAbortDoc             = modGdi32.NewProc("AbortDoc")
	procStartPage            = modGdi32.NewProc("StartPage")
	procEndPage              = modGdi32.NewProc("EndPage")
	procGetDeviceCaps        = modGdi32.NewProc("GetDeviceCaps")
	procStretchDIBits        = modGdi32.NewProc("StretchDIBits")

	pdfiumMu     sync.Mutex
	pdfiumLoaded bool
	pdfiumPath   string
	pdfiumDLL    *syscall.LazyDLL
	fnInitLib    *syscall.LazyProc
	fnLoadMemDoc *syscall.LazyProc
	fnGetPageCnt *syscall.LazyProc
	fnGetPageSz  *syscall.LazyProc
	fnLoadPage   *syscall.LazyProc
	fnRenderPage *syscall.LazyProc
	fnClosePage  *syscall.LazyProc
	fnCloseDoc   *syscall.LazyProc
	fnBmpCreate  *syscall.LazyProc
	fnBmpFill    *syscall.LazyProc
	fnRenderBmp  *syscall.LazyProc
	fnBmpDestroy *syscall.LazyProc
)

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type docInfoW struct {
	cbSize       int32
	lpszDocName  *uint16
	lpszOutput   *uint16
	lpszDatatype *uint16
	fwType       uint32
}

// devModeW matches the standard Windows x64 DEVMODEW fixed header (220 bytes).
type devModeW struct {
	dmDeviceName       [32]uint16
	dmSpecVersion      uint16
	dmDriverVersion    uint16
	dmSize             uint16
	dmDriverExtra      uint16
	dmFields           uint32
	dmOrientation      int16
	dmPaperSize        int16
	dmPaperLength      int16
	dmPaperWidth       int16
	dmScale            int16
	dmCopies           int16
	dmDefaultSource    int16
	dmPrintQuality     int16
	dmColor            int16
	dmDuplex           int16
	dmYResolution      int16
	dmTTOption         int16
	dmCollate          int16
	dmFormName         [32]uint16
	dmLogPixels        uint16
	dmBitsPerPel       uint32
	dmPelsWidth        uint32
	dmPelsHeight       uint32
	dmDisplayFlags     uint32
	dmDisplayFrequency uint32
	dmICMMethod        uint32
	dmICMIntent        uint32
	dmMediaType        uint32
	dmDitherType       uint32
	dmReserved1        uint32
	dmReserved2        uint32
	dmPanningWidth     uint32
	dmPanningHeight    uint32
}

func ensurePDFiumLoaded(dllPath string) error {
	if pdfiumLoaded && pdfiumPath == dllPath {
		return nil
	}
	dll := syscall.NewLazyDLL(dllPath)
	if err := dll.Load(); err != nil {
		return fmt.Errorf("load pdfium.dll: %w", err)
	}
	initLib := dll.NewProc("FPDF_InitLibrary")
	loadMem := dll.NewProc("FPDF_LoadMemDocument")
	getCnt := dll.NewProc("FPDF_GetPageCount")
	getSz := dll.NewProc("FPDF_GetPageSizeByIndex")
	loadPg := dll.NewProc("FPDF_LoadPage")
	renderPg := dll.NewProc("FPDF_RenderPage")
	closePg := dll.NewProc("FPDF_ClosePage")
	closeDoc := dll.NewProc("FPDF_CloseDocument")
	bmpCreate := dll.NewProc("FPDFBitmap_CreateEx")
	bmpFill := dll.NewProc("FPDFBitmap_FillRect")
	renderBmp := dll.NewProc("FPDF_RenderPageBitmap")
	bmpDestroy := dll.NewProc("FPDFBitmap_Destroy")
	for _, p := range []*syscall.LazyProc{initLib, loadMem, getCnt, getSz, loadPg, renderPg, closePg, closeDoc, bmpCreate, bmpFill, renderBmp, bmpDestroy} {
		if err := p.Find(); err != nil {
			return fmt.Errorf("missing export in pdfium.dll: %w", err)
		}
	}
	initLib.Call()

	pdfiumDLL = dll
	fnInitLib = initLib
	fnLoadMemDoc = loadMem
	fnGetPageCnt = getCnt
	fnGetPageSz = getSz
	fnLoadPage = loadPg
	fnRenderPage = renderPg
	fnClosePage = closePg
	fnCloseDoc = closeDoc
	fnBmpCreate = bmpCreate
	fnBmpFill = bmpFill
	fnRenderBmp = renderBmp
	fnBmpDestroy = bmpDestroy
	pdfiumPath = dllPath
	pdfiumLoaded = true
	return nil
}

func buildPrinterDEVMODE(printerName string, color, duplex, landscape bool, copies int) ([]byte, error) {
	pName, err := syscall.UTF16PtrFromString(printerName)
	if err != nil {
		return nil, err
	}
	var hPrinter uintptr
	r1, _, callErr := procOpenPrinterW.Call(uintptr(unsafe.Pointer(pName)), uintptr(unsafe.Pointer(&hPrinter)), 0)
	if r1 == 0 || hPrinter == 0 {
		return nil, fmt.Errorf("OpenPrinterW failed for %q: %w", printerName, callErr)
	}
	defer procClosePrinter.Call(hPrinter)

	needed, _, _ := procDocumentPropertiesW.Call(0, hPrinter, uintptr(unsafe.Pointer(pName)), 0, 0, 0)
	sz := int32(needed)
	if sz < int32(unsafe.Sizeof(devModeW{})) {
		return nil, fmt.Errorf("DocumentPropertiesW returned invalid size %d", sz)
	}
	buf := make([]byte, sz)
	r2, _, _ := procDocumentPropertiesW.Call(0, hPrinter, uintptr(unsafe.Pointer(pName)), uintptr(unsafe.Pointer(&buf[0])), 0, dmOutBuffer)
	if int32(r2) < 0 {
		return nil, fmt.Errorf("DocumentPropertiesW read failed (%d)", int32(r2))
	}

	dm := (*devModeW)(unsafe.Pointer(&buf[0]))
	dm.dmFields |= dmPaperSize | dmCopies | dmColor | dmDuplex | dmOrientation
	dm.dmPaperSize = dmPaperA4
	if copies < 1 {
		copies = 1
	}
	if copies > 32767 {
		copies = 32767
	}
	dm.dmCopies = int16(copies)
	if color {
		dm.dmColor = dmColorColor
	} else {
		dm.dmColor = dmColorMonochrome
	}
	if duplex {
		dm.dmDuplex = dmDupVertical
	} else {
		dm.dmDuplex = dmDupSimplex
	}
	if landscape {
		dm.dmOrientation = dmOrientLandscape
	} else {
		dm.dmOrientation = dmOrientPortrait
	}

	_, _, _ = procDocumentPropertiesW.Call(0, hPrinter, uintptr(unsafe.Pointer(pName)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&buf[0])), dmInBuffer|dmOutBuffer)

	// Merge standardized PrintTicket psk:Monochrome / psk:Color so modern drivers update private dmDriverExtra state.
	if ptBuf, ptErr := applyPrintTicketColor(printerName, buf, color); ptErr == nil {
		ptDM := (*devModeW)(unsafe.Pointer(&ptBuf[0]))
		ptDM.dmFields |= dmPaperSize | dmCopies | dmDuplex | dmOrientation
		ptDM.dmPaperSize = dm.dmPaperSize
		ptDM.dmCopies = dm.dmCopies
		ptDM.dmDuplex = dm.dmDuplex
		ptDM.dmOrientation = dm.dmOrientation
		buf = ptBuf
	} else {
		log.Printf("[printer] PrintTicket color merge skipped for %q: %v", printerName, ptErr)
	}
	return buf, nil
}

// printPDFWithPDFium renders PDF pages directly into the Windows printer GDI/EMF DC using PDFium.
// Returns the mode used ("PDFium grayscale" or "PDFium vector") on success.
func printPDFWithPDFium(dllPath string, req Request) (string, error) {
	data, err := os.ReadFile(req.FilePath)
	if err != nil {
		return "", fmt.Errorf("read pdf: %w", err)
	}
	if len(data) == 0 {
		return "", fmt.Errorf("pdf file is empty")
	}

	pdfiumMu.Lock()
	defer pdfiumMu.Unlock()

	if err := ensurePDFiumLoaded(dllPath); err != nil {
		return "", err
	}

	doc, _, _ := fnLoadMemDoc.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(int32(len(data))), 0)
	if doc == 0 {
		runtime.KeepAlive(data)
		return "", fmt.Errorf("PDFium could not open PDF document")
	}
	defer func() {
		fnCloseDoc.Call(doc)
		runtime.KeepAlive(data)
	}()

	cntPtr, _, _ := fnGetPageCnt.Call(doc)
	pageCount := int(int32(cntPtr))
	pages := parsePDFPageRange(req.PageRange, pageCount)
	if len(pages) == 0 {
		return "", fmt.Errorf("no valid pages selected (page_count=%d)", pageCount)
	}

	// Match orientation to the first selected page.
	var firstW, firstH float64
	landscape := false
	if r, _, _ := fnGetPageSz.Call(doc, uintptr(int32(pages[0]-1)), uintptr(unsafe.Pointer(&firstW)), uintptr(unsafe.Pointer(&firstH))); r != 0 {
		landscape = firstW > firstH
	}

	devModeBuf, err := buildPrinterDEVMODE(req.PrinterName, req.ColorMode == "color", req.Duplex, landscape, req.Copies)
	if err != nil {
		return "", err
	}
	driverPtr, _ := syscall.UTF16PtrFromString("WINSPOOL")
	printerPtr, _ := syscall.UTF16PtrFromString(req.PrinterName)
	hdc, _, dcErr := procCreateDCW.Call(
		uintptr(unsafe.Pointer(driverPtr)),
		uintptr(unsafe.Pointer(printerPtr)),
		0,
		uintptr(unsafe.Pointer(&devModeBuf[0])),
	)
	if hdc == 0 {
		return "", fmt.Errorf("CreateDCW failed for %q: %w", req.PrinterName, dcErr)
	}
	defer procDeleteDC.Call(hdc)

	docTitle, _ := syscall.UTF16PtrFromString("PrintDesk Job")
	di := docInfoW{
		cbSize:      int32(unsafe.Sizeof(docInfoW{})),
		lpszDocName: docTitle,
	}
	jobID, _, startErr := procStartDocW.Call(hdc, uintptr(unsafe.Pointer(&di)))
	if int32(jobID) <= 0 {
		return "", fmt.Errorf("StartDocW failed: %w", startErr)
	}

	aborted := true
	defer func() {
		if aborted {
			procAbortDoc.Call(hdc)
		}
	}()

	horzPtr, _, _ := procGetDeviceCaps.Call(hdc, gdiHorzRes)
	vertPtr, _, _ := procGetDeviceCaps.Call(hdc, gdiVertRes)
	devW := float64(int32(horzPtr))
	devH := float64(int32(vertPtr))
	if devW <= 0 || devH <= 0 {
		return "", fmt.Errorf("printer returned invalid printable area %gx%g", devW, devH)
	}

	flags := uintptr(fpdfPrinting | fpdfAnnot)
	// On color-capable printers, many consumer drivers ignore dmColor=MONOCHROME and PDFium's
	// FPDF_GRAYSCALE flag does not convert vector GDI calls. Keep mono-only printers on fast
	// vector PDFium, and force pure R==G==B bitmap grayscale only on color-capable printers.
	forceGrayBitmap := req.ColorMode != "color" && req.PrinterSupportsColor
	modeLabel := "PDFium vector"
	if forceGrayBitmap {
		modeLabel = "PDFium grayscale"
	}

	for _, pNum := range pages {
		idx := int32(pNum - 1)
		pg, _, _ := fnLoadPage.Call(doc, uintptr(idx))
		if pg == 0 {
			return "", fmt.Errorf("PDFium failed to load page %d", pNum)
		}

		var pw, ph float64
		if r, _, _ := fnGetPageSz.Call(doc, uintptr(idx), uintptr(unsafe.Pointer(&pw)), uintptr(unsafe.Pointer(&ph))); r == 0 || pw <= 0 || ph <= 0 {
			fnClosePage.Call(pg)
			return "", fmt.Errorf("PDFium failed to read size of page %d", pNum)
		}

		scale := math.Min(devW/pw, devH/ph)
		drawW := int32(math.Round(pw * scale))
		drawH := int32(math.Round(ph * scale))
		startX := int32(math.Round((devW - float64(drawW)) / 2.0))
		startY := int32(math.Round((devH - float64(drawH)) / 2.0))

		if sp, _, spErr := procStartPage.Call(hdc); int32(sp) <= 0 {
			fnClosePage.Call(pg)
			return "", fmt.Errorf("StartPage failed on page %d: %w", pNum, spErr)
		}
		if forceGrayBitmap {
			if bErr := renderPageGrayscaleBitmap(hdc, pg, pw, ph, startX, startY, drawW, drawH); bErr != nil {
				fnClosePage.Call(pg)
				return "", bErr
			}
		} else {
			fnRenderPage.Call(hdc, pg, uintptr(startX), uintptr(startY), uintptr(drawW), uintptr(drawH), 0, flags)
		}
		fnClosePage.Call(pg)
		if ep, _, epErr := procEndPage.Call(hdc); int32(ep) <= 0 {
			return "", fmt.Errorf("EndPage failed on page %d: %w", pNum, epErr)
		}
	}

	if ed, _, edErr := procEndDoc.Call(hdc); int32(ed) <= 0 {
		return "", fmt.Errorf("EndDoc failed: %w", edErr)
	}
	aborted = false
	runtime.KeepAlive(devModeBuf)
	return modeLabel, nil
}

func renderPageGrayscaleBitmap(hdc, pg uintptr, pw, ph float64, startX, startY, drawW, drawH int32) error {
	// Target 300 DPI (PDF points are 1/72 inch), capped at 16M pixels (~64 MB) for huge posters.
	dpi := 300.0
	bmpW := int(math.Round(pw * dpi / 72.0))
	bmpH := int(math.Round(ph * dpi / 72.0))
	if bmpW < 1 {
		bmpW = 1
	}
	if bmpH < 1 {
		bmpH = 1
	}
	const maxPixels = 16_000_000
	if bmpW*bmpH > maxPixels {
		shrink := math.Sqrt(float64(maxPixels) / float64(bmpW*bmpH))
		bmpW = int(math.Max(1, math.Floor(float64(bmpW)*shrink)))
		bmpH = int(math.Max(1, math.Floor(float64(bmpH)*shrink)))
	}

	stride := bmpW * 4
	pixels := make([]byte, stride*bmpH)
	bmp, _, _ := fnBmpCreate.Call(
		uintptr(bmpW),
		uintptr(bmpH),
		fpdfBitmapBGRx,
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(stride),
	)
	if bmp == 0 {
		return fmt.Errorf("FPDFBitmap_CreateEx failed for %dx%d", bmpW, bmpH)
	}
	fnBmpFill.Call(bmp, 0, 0, uintptr(bmpW), uintptr(bmpH), 0xFFFFFFFF)
	fnRenderBmp.Call(bmp, pg, 0, 0, uintptr(bmpW), uintptr(bmpH), 0, fpdfPrinting|fpdfAnnot|fpdfGrayscale)
	fnBmpDestroy.Call(bmp)

	// Enforce exact neutral grayscale (R == G == B) so color drivers never mix color ink.
	for i := 0; i < len(pixels); i += 4 {
		b := uint32(pixels[i])
		g := uint32(pixels[i+1])
		r := uint32(pixels[i+2])
		y := byte((77*r + 150*g + 29*b) >> 8)
		pixels[i] = y
		pixels[i+1] = y
		pixels[i+2] = y
		pixels[i+3] = 0xFF
	}

	bih := bitmapInfoHeader{
		biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		biWidth:       int32(bmpW),
		biHeight:      -int32(bmpH), // negative = top-down DIB
		biPlanes:      1,
		biBitCount:    32,
		biCompression: biRGB,
		biSizeImage:   uint32(len(pixels)),
	}
	res, _, callErr := procStretchDIBits.Call(
		hdc,
		uintptr(startX),
		uintptr(startY),
		uintptr(drawW),
		uintptr(drawH),
		0,
		0,
		uintptr(bmpW),
		uintptr(bmpH),
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(unsafe.Pointer(&bih)),
		dibRGBColors,
		srcCopy,
	)
	runtime.KeepAlive(pixels)
	runtime.KeepAlive(bih)
	if int32(res) <= 0 {
		return fmt.Errorf("StretchDIBits failed: %w", callErr)
	}
	return nil
}
