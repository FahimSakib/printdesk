//go:build windows

package printer

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	coinitApartmentThreaded = 0x2
	ptJobScope              = 2 // kPTJobScope
	ptUserDefaultDevmode    = 0 // kUserDefaultDevmode
	streamSeekSet           = 0
)

var (
	modPrntvpt                    = syscall.NewLazyDLL("prntvpt.dll")
	modShlwapi                    = syscall.NewLazyDLL("shlwapi.dll")
	modOle32                      = syscall.NewLazyDLL("ole32.dll")
	modOleaut32                   = syscall.NewLazyDLL("oleaut32.dll")
	modKernel32PT                 = syscall.NewLazyDLL("kernel32.dll")
	procPTOpenProvider            = modPrntvpt.NewProc("PTOpenProvider")
	procPTCloseProvider           = modPrntvpt.NewProc("PTCloseProvider")
	procPTConvertDevModeToPT      = modPrntvpt.NewProc("PTConvertDevModeToPrintTicket")
	procPTMergeAndValidatePT      = modPrntvpt.NewProc("PTMergeAndValidatePrintTicket")
	procPTConvertPTToDevMode      = modPrntvpt.NewProc("PTConvertPrintTicketToDevMode")
	procPTReleaseMemory           = modPrntvpt.NewProc("PTReleaseMemory")
	procSHCreateMemStream         = modShlwapi.NewProc("SHCreateMemStream")
	procCoInitializeEx            = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize            = modOle32.NewProc("CoUninitialize")
	procSysFreeString             = modOleaut32.NewProc("SysFreeString")
	procRtlMoveMemoryPT           = modKernel32PT.NewProc("RtlMoveMemory")
)

func streamVtblEntry(s uintptr, idx int) uintptr {
	var vtbl uintptr
	procRtlMoveMemoryPT.Call(uintptr(unsafe.Pointer(&vtbl)), s, unsafe.Sizeof(vtbl))
	var fn uintptr
	procRtlMoveMemoryPT.Call(uintptr(unsafe.Pointer(&fn)), vtbl+uintptr(idx)*unsafe.Sizeof(fn), unsafe.Sizeof(fn))
	return fn
}

func streamRelease(s uintptr) {
	if s == 0 {
		return
	}
	syscall.SyscallN(streamVtblEntry(s, 2), s)
}

func streamSeekStart(s uintptr) {
	if s == 0 {
		return
	}
	var newPos uint64
	syscall.SyscallN(streamVtblEntry(s, 5), s, 0, streamSeekSet, uintptr(unsafe.Pointer(&newPos)))
}

func newMemStream(data []byte) uintptr {
	if len(data) == 0 {
		s, _, _ := procSHCreateMemStream.Call(0, 0)
		return s
	}
	s, _, _ := procSHCreateMemStream.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	runtime.KeepAlive(data)
	return s
}

// applyPrintTicketColor asks Windows' standardized PrintTicket API (prntvpt.dll) to merge
// psk:Monochrome or psk:Color into the printer's DEVMODE (including private dmDriverExtra bytes).
// Works generically across printer brands; returns an error if the driver/OS does not support it.
func applyPrintTicketColor(printerName string, baseDM []byte, color bool) ([]byte, error) {
	if len(baseDM) == 0 {
		return nil, fmt.Errorf("empty base DEVMODE")
	}
	if err := modPrntvpt.Load(); err != nil {
		return nil, err
	}
	if err := modShlwapi.Load(); err != nil {
		return nil, err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hrInit, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded)
	// S_OK (0) or S_FALSE (1) mean COM is initialized and we should balance with CoUninitialize.
	if hrInit == 0 || hrInit == 1 {
		defer procCoUninitialize.Call()
	}

	pName, err := syscall.UTF16PtrFromString(printerName)
	if err != nil {
		return nil, err
	}
	var hProv uintptr
	hr, _, _ := procPTOpenProvider.Call(uintptr(unsafe.Pointer(pName)), 1, uintptr(unsafe.Pointer(&hProv)))
	if int32(hr) < 0 || hProv == 0 {
		return nil, fmt.Errorf("PTOpenProvider failed (0x%08x)", uint32(hr))
	}
	defer procPTCloseProvider.Call(hProv)

	baseStream := newMemStream(nil)
	if baseStream == 0 {
		return nil, fmt.Errorf("SHCreateMemStream(base) failed")
	}
	defer streamRelease(baseStream)

	hr, _, _ = procPTConvertDevModeToPT.Call(
		hProv,
		uintptr(uint32(len(baseDM))),
		uintptr(unsafe.Pointer(&baseDM[0])),
		ptJobScope,
		baseStream,
	)
	runtime.KeepAlive(baseDM)
	if int32(hr) < 0 {
		return nil, fmt.Errorf("PTConvertDevModeToPrintTicket failed (0x%08x)", uint32(hr))
	}
	streamSeekStart(baseStream)

	optName := "psk:Monochrome"
	if color {
		optName = "psk:Color"
	}
	deltaXML := []byte(fmt.Sprintf(
		`<?xml version="1.0" encoding="UTF-8"?>`+
			`<psf:PrintTicket xmlns:psf="http://schemas.microsoft.com/windows/2003/08/printing/printschemaframework" `+
			`xmlns:psk="http://schemas.microsoft.com/windows/2003/08/printing/printschemakeywords" version="1">`+
			`<psf:Feature name="psk:PageOutputColor"><psf:Option name="%s"/></psf:Feature>`+
			`</psf:PrintTicket>`,
		optName,
	))
	deltaStream := newMemStream(deltaXML)
	if deltaStream == 0 {
		return nil, fmt.Errorf("SHCreateMemStream(delta) failed")
	}
	defer streamRelease(deltaStream)

	resultStream := newMemStream(nil)
	if resultStream == 0 {
		return nil, fmt.Errorf("SHCreateMemStream(result) failed")
	}
	defer streamRelease(resultStream)

	var errBstr uintptr
	hr, _, _ = procPTMergeAndValidatePT.Call(
		hProv,
		baseStream,
		deltaStream,
		ptJobScope,
		resultStream,
		uintptr(unsafe.Pointer(&errBstr)),
	)
	if errBstr != 0 {
		procSysFreeString.Call(errBstr)
		errBstr = 0
	}
	if int32(hr) < 0 {
		return nil, fmt.Errorf("PTMergeAndValidatePrintTicket failed (0x%08x)", uint32(hr))
	}
	streamSeekStart(resultStream)

	var cbOut uint32
	var pOut uintptr
	hr, _, _ = procPTConvertPTToDevMode.Call(
		hProv,
		resultStream,
		ptUserDefaultDevmode,
		ptJobScope,
		uintptr(unsafe.Pointer(&cbOut)),
		uintptr(unsafe.Pointer(&pOut)),
		uintptr(unsafe.Pointer(&errBstr)),
	)
	if errBstr != 0 {
		procSysFreeString.Call(errBstr)
	}
	if int32(hr) < 0 || pOut == 0 || cbOut < uint32(unsafe.Sizeof(devModeW{})) {
		if pOut != 0 {
			procPTReleaseMemory.Call(pOut)
		}
		return nil, fmt.Errorf("PTConvertPrintTicketToDevMode failed (0x%08x)", uint32(hr))
	}
	defer procPTReleaseMemory.Call(pOut)

	out := make([]byte, cbOut)
	procRtlMoveMemoryPT.Call(uintptr(unsafe.Pointer(&out[0])), pOut, uintptr(cbOut))
	return out, nil
}
