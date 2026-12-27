//go:build windows

package platform

import (
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	modUser32                = syscall.NewLazyDLL("user32.dll")
	modKernel32              = syscall.NewLazyDLL("kernel32.dll")
	modShell32Tray           = syscall.NewLazyDLL("shell32.dll")
	modGdi32                 = syscall.NewLazyDLL("gdi32.dll")
	procGetModuleHandleW     = modKernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc          = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock           = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock         = modKernel32.NewProc("GlobalUnlock")
	procGlobalFree           = modKernel32.NewProc("GlobalFree")
	procRtlMoveMemory        = modKernel32.NewProc("RtlMoveMemory")
	procRegisterClassExW     = modUser32.NewProc("RegisterClassExW")
	procRegisterWindowMsgW   = modUser32.NewProc("RegisterWindowMessageW")
	procCreateWindowExW      = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow        = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW       = modUser32.NewProc("DefWindowProcW")
	procGetMessageW          = modUser32.NewProc("GetMessageW")
	procTranslateMessage     = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW     = modUser32.NewProc("DispatchMessageW")
	procPostMessageW         = modUser32.NewProc("PostMessageW")
	procPostQuitMessage      = modUser32.NewProc("PostQuitMessage")
	procLoadIconW            = modUser32.NewProc("LoadIconW")
	procCreatePopupMenu      = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW          = modUser32.NewProc("AppendMenuW")
	procSetMenuDefaultItem   = modUser32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu       = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu          = modUser32.NewProc("DestroyMenu")
	procGetCursorPos         = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow  = modUser32.NewProc("SetForegroundWindow")
	procOpenClipboard        = modUser32.NewProc("OpenClipboard")
	procEmptyClipboard       = modUser32.NewProc("EmptyClipboard")
	procSetClipboardData     = modUser32.NewProc("SetClipboardData")
	procCloseClipboard       = modUser32.NewProc("CloseClipboard")
	procCreateIconIndirect   = modUser32.NewProc("CreateIconIndirect")
	procDestroyIcon          = modUser32.NewProc("DestroyIcon")
	procCreateBitmap         = modGdi32.NewProc("CreateBitmap")
	procDeleteObject         = modGdi32.NewProc("DeleteObject")
	procShellNotifyIconW     = modShell32Tray.NewProc("Shell_NotifyIconW")
)

const (
	wmNull           = 0x0000
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmCommand        = 0x0111
	wmContextMenu    = 0x007B
	wmLButtonUp      = 0x0202
	wmLButtonDblClk  = 0x0203
	wmRButtonUp      = 0x0205
	wmTrayCallback   = 0x8000 + 42 // WM_APP + 42

	nimAdd           = 0x00000000
	nimModify        = 0x00000001
	nimDelete        = 0x00000002
	nifMessage       = 0x00000001
	nifIcon          = 0x00000002
	nifTip           = 0x00000004

	mfString         = 0x00000000
	mfSeparator      = 0x00000800
	tpmRightButton   = 0x0002
	tpmReturnCmd     = 0x0100
	tpmNonotify      = 0x0080

	idiApplication   = 32512
	gmemMoveable     = 0x0002
	cfUnicodeText    = 13

	cmdOpenAdmin     = 1001
	cmdTogglePause   = 1002
	cmdCopyLink      = 1003
	cmdExit          = 1004
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type notifyIconDataW struct {
	cbSize            uint32
	hWnd              uintptr
	uID               uint32
	uFlags            uint32
	uCallbackMessage  uint32
	hIcon             uintptr
	szTip             [128]uint16
	dwState           uint32
	dwStateMask       uint32
	szInfo            [256]uint16
	uTimeoutOrVersion uint32
	szInfoTitle       [64]uint16
	dwInfoFlags       uint32
	guidItem          [16]byte
	hBalloonIcon      uintptr
}

type point struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

var (
	trayCfg        TrayConfig
	trayHwnd       atomic.Uintptr
	trayIconHandle uintptr
	customIcon     bool
	msgTaskbar     uint32
)

func copyUTF16(dst []uint16, s string) {
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	n := copy(dst, u16)
	if n == len(dst) {
		dst[len(dst)-1] = 0
	}
}

func makeTrayIcon() (uintptr, bool) {
	// 16x16 B2 duplex fold-back sheet mark matching assets/printdesk.ico.
	const size = 16
	const bg = uint32(0xFF1E1D1B)    // warm charcoal tile
	const paper = uint32(0xFFF4EFE6) // ivory sheet
	const blue = uint32(0xFF2D5CE6)  // cobalt duplex fold
	const clear = uint32(0x00000000)

	pixels := make([]uint32, size*size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Clip outer 4 single corner pixels for subtle rounded tile silhouette.
			if (x == 0 || x == size-1) && (y == 0 || y == size-1) {
				pixels[y*size+x] = clear
				continue
			}
			pixels[y*size+x] = bg
		}
	}
	// Vertical ivory sheet (x=4..11, y=3..12) with folded bottom-right corner.
	for y := 3; y <= 12; y++ {
		for x := 4; x <= 11; x++ {
			if x >= 8 && y >= 9 {
				if (x-8)+(y-9) <= 3 {
					pixels[y*size+x] = blue
				}
				continue
			}
			pixels[y*size+x] = paper
		}
	}
	// Two crisp horizontal ink lines on the ivory face.
	for x := 6; x <= 9; x++ {
		pixels[5*size+x] = bg
	}
	for x := 6; x <= 8; x++ {
		pixels[7*size+x] = bg
	}

	mask := make([]byte, size*2) // 16 rows * 2 bytes/row
	hColor, _, _ := procCreateBitmap.Call(size, size, 1, 32, uintptr(unsafe.Pointer(&pixels[0])))
	if hColor == 0 {
		return 0, false
	}
	defer procDeleteObject.Call(hColor)

	hMask, _, _ := procCreateBitmap.Call(size, size, 1, 1, uintptr(unsafe.Pointer(&mask[0])))
	if hMask == 0 {
		return 0, false
	}
	defer procDeleteObject.Call(hMask)

	ii := iconInfo{
		fIcon:    1,
		hbmMask:  hMask,
		hbmColor: hColor,
	}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if hIcon == 0 {
		return 0, false
	}
	return hIcon, true
}

func trayTooltip() string {
	base := trayCfg.Tooltip
	if base == "" {
		base = "PrintDesk"
	}
	if trayCfg.IsPaused != nil && trayCfg.IsPaused() {
		return base + " — Uploads paused"
	}
	return base + " — Ready"
}

func updateTrayIcon(action uintptr, hwnd uintptr) {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = trayIconHandle
	copyUTF16(nid.szTip[:], trayTooltip())
	procShellNotifyIconW.Call(action, uintptr(unsafe.Pointer(&nid)))
}

func removeTrayIcon(hwnd uintptr) {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func copyToClipboard(text string) error {
	u16, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return syscall.EINVAL
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()

	byteSize := uintptr(len(u16) * 2)
	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteSize)
	if hMem == 0 {
		return syscall.ENOMEM
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return syscall.ENOMEM
	}
	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), byteSize)
	procGlobalUnlock.Call(hMem)

	res, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		procGlobalFree.Call(hMem)
		return syscall.EINVAL
	}
	return nil
}

func handleTrayCommand(hwnd uintptr, cmd uintptr) {
	switch cmd {
	case cmdOpenAdmin:
		if trayCfg.OnOpenAdmin != nil {
			go trayCfg.OnOpenAdmin()
		}
	case cmdTogglePause:
		if trayCfg.OnTogglePause != nil {
			trayCfg.OnTogglePause()
			updateTrayIcon(nimModify, hwnd)
		}
	case cmdCopyLink:
		if trayCfg.GetPublicURL != nil {
			url := trayCfg.GetPublicURL()
			if url != "" {
				if err := copyToClipboard(url); err == nil {
					Notify("PrintDesk", "Public link copied: "+url)
				}
			}
		}
	case cmdExit:
		removeTrayIcon(hwnd)
		procDestroyWindow.Call(hwnd)
		if trayCfg.OnExit != nil {
			trayCfg.OnExit()
		}
	}
}

func showTrayMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	openLbl, _ := syscall.UTF16PtrFromString("Open Admin Desk")
	pauseStr := "Pause uploads"
	if trayCfg.IsPaused != nil && trayCfg.IsPaused() {
		pauseStr = "Resume uploads"
	}
	pauseLbl, _ := syscall.UTF16PtrFromString(pauseStr)
	copyLbl, _ := syscall.UTF16PtrFromString("Copy public link")
	exitLbl, _ := syscall.UTF16PtrFromString("Exit PrintDesk")

	procAppendMenuW.Call(menu, mfString, cmdOpenAdmin, uintptr(unsafe.Pointer(openLbl)))
	procSetMenuDefaultItem.Call(menu, cmdOpenAdmin, 0)
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	procAppendMenuW.Call(menu, mfString, cmdTogglePause, uintptr(unsafe.Pointer(pauseLbl)))
	procAppendMenuW.Call(menu, mfString, cmdCopyLink, uintptr(unsafe.Pointer(copyLbl)))
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	procAppendMenuW.Call(menu, mfString, cmdExit, uintptr(unsafe.Pointer(exitLbl)))

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Required by Win32 so clicking outside the popup closes it cleanly.
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd|tpmNonotify, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
	if cmd != 0 {
		handleTrayCommand(hwnd, cmd)
	}
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if msgTaskbar != 0 && msg == msgTaskbar {
		updateTrayIcon(nimAdd, hwnd)
		return 0
	}
	switch msg {
	case wmTrayCallback:
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDblClk:
			handleTrayCommand(hwnd, cmdOpenAdmin)
			return 0
		case wmRButtonUp, wmContextMenu:
			showTrayMenu(hwnd)
			return 0
		}
	case wmCommand:
		handleTrayCommand(hwnd, wParam&0xFFFF)
		return 0
	case wmClose:
		removeTrayIcon(hwnd)
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		removeTrayIcon(hwnd)
		if customIcon && trayIconHandle != 0 {
			procDestroyIcon.Call(trayIconHandle)
			trayIconHandle = 0
		}
		trayHwnd.Store(0)
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

// RunTray runs a blocking Win32 notification-area tray icon loop until done closes or Exit is chosen.
func RunTray(cfg TrayConfig, done <-chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	trayCfg = cfg
	hInstance, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("PrintDeskTrayClass")
	tbMsg, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	rMsg, _, _ := procRegisterWindowMsgW.Call(uintptr(unsafe.Pointer(tbMsg)))
	msgTaskbar = uint32(rMsg)

	hIcon, ok := makeTrayIcon()
	if ok {
		trayIconHandle = hIcon
		customIcon = true
	} else {
		fallback, _, _ := procLoadIconW.Call(0, idiApplication)
		trayIconHandle = fallback
		customIcon = false
	}

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInstance,
		hIcon:         trayIconHandle,
		hIconSm:       trayIconHandle,
		lpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	winTitle, _ := syscall.UTF16PtrFromString("PrintDesk")
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(winTitle)),
		0,
		0, 0, 0, 0,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return
	}
	trayHwnd.Store(hwnd)
	updateTrayIcon(nimAdd, hwnd)

	// Close the tray window cleanly if shutdown arrives from an OS signal.
	go func() {
		<-done
		if h := trayHwnd.Load(); h != 0 {
			procPostMessageW.Call(h, wmClose, 0, 0)
		}
	}()

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
