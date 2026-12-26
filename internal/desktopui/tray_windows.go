//go:build windows

package desktopui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")
	modGdi32    = windows.NewLazySystemDLL("gdi32.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW       = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW        = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW         = modUser32.NewProc("DefWindowProcW")
	procDestroyWindow          = modUser32.NewProc("DestroyWindow")
	procGetMessageW            = modUser32.NewProc("GetMessageW")
	procTranslateMessage       = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW       = modUser32.NewProc("DispatchMessageW")
	procPostMessageW           = modUser32.NewProc("PostMessageW")
	procPostQuitMessage        = modUser32.NewProc("PostQuitMessage")
	procFindWindowW            = modUser32.NewProc("FindWindowW")
	procRegisterWindowMessageW = modUser32.NewProc("RegisterWindowMessageW")
	procCreateIconIndirect     = modUser32.NewProc("CreateIconIndirect")
	procDestroyIcon            = modUser32.NewProc("DestroyIcon")
	procCreatePopupMenu        = modUser32.NewProc("CreatePopupMenu")
	procDestroyMenu            = modUser32.NewProc("DestroyMenu")
	procAppendMenuW            = modUser32.NewProc("AppendMenuW")
	procSetMenuDefaultItem     = modUser32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu         = modUser32.NewProc("TrackPopupMenu")
	procSetForegroundWindow    = modUser32.NewProc("SetForegroundWindow")
	procGetCursorPos           = modUser32.NewProc("GetCursorPos")
	procOpenClipboard          = modUser32.NewProc("OpenClipboard")
	procCloseClipboard         = modUser32.NewProc("CloseClipboard")
	procEmptyClipboard         = modUser32.NewProc("EmptyClipboard")
	procSetClipboardData       = modUser32.NewProc("SetClipboardData")

	procShellNotifyIconW = modShell32.NewProc("Shell_NotifyIconW")

	procCreateDIBSection = modGdi32.NewProc("CreateDIBSection")
	procCreateBitmap     = modGdi32.NewProc("CreateBitmap")
	procDeleteObject     = modGdi32.NewProc("DeleteObject")

	procGetModuleHandleW = modKernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc      = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock       = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock     = modKernel32.NewProc("GlobalUnlock")
	procGlobalFree       = modKernel32.NewProc("GlobalFree")
	procRtlMoveMemory    = modKernel32.NewProc("RtlMoveMemory")
)

const (
	winSingleInstanceMutex = `Local\NJUConnectDesktopTray`
	winTrayClassName       = "NJUConnectTrayWindowClass"
	winOpenPanelMsgName    = "NJUConnectDesktopOpenPanel"
	winTaskbarCreatedName  = "TaskbarCreated"

	wmNull          = 0x0000
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmCommand       = 0x0111
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B
	wmApp           = 0x8000

	wmTrayCallback     = wmApp + 1
	wmTrayStateUpdated = wmApp + 2
	wmTrayShutdown     = wmApp + 3

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfGrayed    = 0x00000001
	mfDisabled  = 0x00000002
	mfChecked   = 0x00000008
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmLeftAlign   = 0x0000

	gmemMoveable  = 0x0002
	cfUnicodeText = 13

	menuCmdOpenPanel      = 1001
	menuCmdConnectEasy    = 1002
	menuCmdConnectATrust  = 1003
	menuCmdDisconnect     = 1004
	menuCmdCopySOCKS      = 1005
	menuCmdCopyPAC        = 1006
	menuCmdDisconnectQuit = 1007
	menuCmdQuit           = 1008
)

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type pointW struct {
	X int32
	Y int32
}

type msgW struct {
	HWnd    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      pointW
}

// notifyIconDataW matches Win32 NOTIFYICONDATAW in shellapi.h.
type notifyIconDataW struct {
	CbSize           uint32
	HWnd             windows.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            windows.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     windows.Handle
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type iconInfoW struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  windows.Handle
	HbmColor windows.Handle
}

func acquirePlatformSingleInstance(stateDir string) (bool, func(), error) {
	mutexName, err := windows.UTF16PtrFromString(winSingleInstanceMutex)
	if err != nil {
		return false, nil, err
	}
	hMutex, createErr := windows.CreateMutex(nil, false, mutexName)
	if errors.Is(createErr, windows.ERROR_ALREADY_EXISTS) {
		if hMutex != 0 {
			_ = windows.CloseHandle(hMutex)
		}
		// Signal the existing hidden tray window to open its Control Panel immediately.
		msgOpen := registerWinMessage(winOpenPanelMsgName)
		if classPtr, cErr := windows.UTF16PtrFromString(winTrayClassName); cErr == nil {
			hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), 0)
			if hwnd != 0 && msgOpen != 0 {
				_, _, _ = procPostMessageW.Call(hwnd, uintptr(msgOpen), 0, 0)
				return true, func() {}, nil
			}
		}
		_ = TryOpenExistingInstance(stateDir)
		return true, func() {}, nil
	}
	if createErr != nil {
		return false, nil, createErr
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			if hMutex != 0 {
				_ = windows.CloseHandle(hMutex)
			}
			if stateDir != "" {
				_ = os.Remove(filepath.Join(stateDir, "desktop-ui.json"))
			}
		})
	}
	return false, release, nil
}

func registerWinMessage(name string) uint32 {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0
	}
	id, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(ptr)))
	return uint32(id)
}

type winTrayRuntime struct {
	mu             sync.Mutex
	opts           HostOptions
	hwnd           windows.Handle
	icons          map[IconState]windows.Handle
	snap           PanelSnapshot
	msgOpenPanel   uint32
	msgTaskbarBorn uint32
	cancelHost     context.CancelFunc
}

var activeWinTray struct {
	mu   sync.Mutex
	inst *winTrayRuntime
}

func runPlatformDesktopHost(ctx context.Context, opts HostOptions) error {
	if opts.StateDir != "" {
		_, _ = WriteInstanceRecord(opts.StateDir, InstanceRecord{
			PID:       os.Getpid(),
			BaseURL:   opts.Server.BaseURL(),
			LaunchURL: opts.Server.LaunchURL(),
		})
	}
	if opts.OpenOnStart {
		go func() {
			time.Sleep(120 * time.Millisecond)
			_ = OpenAppWindow(opts.Server.LaunchURL())
		}()
	}
	if opts.NoTray {
		<-ctx.Done()
		return nil
	}

	hostCtx, cancelHost := context.WithCancel(ctx)
	defer cancelHost()

	errCh := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		errCh <- runWin32TrayLoop(hostCtx, cancelHost, opts)
	}()

	return <-errCh
}

func runWin32TrayLoop(ctx context.Context, cancelHost context.CancelFunc, opts HostOptions) error {
	hInstRaw, _, _ := procGetModuleHandleW.Call(0)
	hInstance := windows.Handle(hInstRaw)

	className, err := windows.UTF16PtrFromString(winTrayClassName)
	if err != nil {
		return err
	}
	windowTitle, _ := windows.UTF16PtrFromString("nju-connect")

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(win32TrayWndProc),
		HInstance:     hInstance,
		LpszClassName: className,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	t := &winTrayRuntime{
		opts:           opts,
		icons:          make(map[IconState]windows.Handle, 4),
		snap:           opts.Controller.Snapshot(),
		msgOpenPanel:   registerWinMessage(winOpenPanelMsgName),
		msgTaskbarBorn: registerWinMessage(winTaskbarCreatedName),
		cancelHost:     cancelHost,
	}
	for _, st := range []IconState{IconConnected, IconInProgress, IconNeedsAttention, IconInactive} {
		hIcon, iconErr := createWin32TrayHICON(st)
		if iconErr != nil {
			t.destroyIcons()
			return iconErr
		}
		t.icons[st] = hIcon
	}
	defer t.destroyIcons()

	activeWinTray.mu.Lock()
	activeWinTray.inst = t
	activeWinTray.mu.Unlock()
	defer func() {
		activeWinTray.mu.Lock()
		if activeWinTray.inst == t {
			activeWinTray.inst = nil
		}
		activeWinTray.mu.Unlock()
	}()

	// Top-level zero-size hidden window (receives TaskbarCreated broadcasts on Explorer restart).
	hwndRaw, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowTitle)),
		0,
		0, 0, 0, 0,
		0, 0,
		uintptr(hInstance),
		0,
	)
	if hwndRaw == 0 {
		return fmt.Errorf("CreateWindowExW failed: %w", createErr)
	}
	t.hwnd = windows.Handle(hwndRaw)

	_ = t.notifyTray(nimAdd)
	defer func() {
		_ = t.notifyTray(nimDelete)
	}()

	subCh, unsub := opts.Controller.Subscribe()
	defer unsub()

	go func() {
		for {
			select {
			case <-ctx.Done():
				_, _, _ = procPostMessageW.Call(uintptr(t.hwnd), wmTrayShutdown, 0, 0)
				return
			case snap, ok := <-subCh:
				if !ok {
					return
				}
				t.mu.Lock()
				t.snap = snap
				t.mu.Unlock()
				_, _, _ = procPostMessageW.Call(uintptr(t.hwnd), wmTrayStateUpdated, 0, 0)
			}
		}
	}()

	var m msgW
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		r := int32(ret)
		if r <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	cancelHost()
	return nil
}

func win32TrayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	activeWinTray.mu.Lock()
	t := activeWinTray.inst
	activeWinTray.mu.Unlock()

	if t != nil {
		if t.msgOpenPanel != 0 && msg == t.msgOpenPanel {
			go func() { _ = OpenAppWindow(t.opts.Server.LaunchURL()) }()
			return 0
		}
		if t.msgTaskbarBorn != 0 && msg == t.msgTaskbarBorn {
			_ = t.notifyTray(nimAdd)
			return 0
		}

		switch msg {
		case wmTrayCallback:
			switch uint32(lParam) & 0xFFFF {
			case wmLButtonUp, wmLButtonDblClk:
				go func() { _ = OpenAppWindow(t.opts.Server.LaunchURL()) }()
				return 0
			case wmRButtonUp, wmContextMenu:
				t.showContextMenu(windows.Handle(hwnd))
				return 0
			}
		case wmTrayStateUpdated:
			_ = t.notifyTray(nimModify)
			return 0
		case wmCommand:
			t.handleMenuCommand(uint32(wParam & 0xFFFF))
			return 0
		case wmTrayShutdown, wmClose:
			_, _, _ = procDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			_, _, _ = procPostQuitMessage.Call(0)
			return 0
		}
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (t *winTrayRuntime) notifyTray(action uint32) error {
	t.mu.Lock()
	snap := t.snap
	hIcon := t.icons[snap.IconState]
	if hIcon == 0 {
		hIcon = t.icons[IconInactive]
	}
	hwnd := t.hwnd
	t.mu.Unlock()

	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTrayCallback
	nid.HIcon = hIcon

	tip := trayTooltipText(snap)
	utf16Tip, err := windows.UTF16FromString(tip)
	if err == nil {
		maxCopy := len(nid.SzTip) - 1
		if len(utf16Tip) < maxCopy {
			maxCopy = len(utf16Tip)
		}
		copy(nid.SzTip[:maxCopy], utf16Tip[:maxCopy])
	}

	ok, _, callErr := procShellNotifyIconW.Call(uintptr(action), uintptr(unsafe.Pointer(&nid)))
	if ok == 0 {
		return callErr
	}
	return nil
}

func trayTooltipText(snap PanelSnapshot) string {
	switch snap.Scenario {
	case ScenarioConnected:
		return fmt.Sprintf("nju-connect · %s Connected\nSOCKS5 %s", snap.Backend.Title(), snap.SOCKSListen)
	case ScenarioConnecting, ScenarioReconnecting:
		return fmt.Sprintf("nju-connect · %s Connecting…", snap.Backend.Title())
	case ScenarioWaitingMFA:
		return "nju-connect · Verification code required"
	case ScenarioWaitingOAuth:
		return "nju-connect · NJU OAuth login required"
	case ScenarioCredentialRejected:
		return "nju-connect · Authentication failed"
	case ScenarioTransportFailed:
		return "nju-connect · Disconnected unexpectedly"
	default:
		return "nju-connect · Disconnected"
	}
}

func (t *winTrayRuntime) showContextMenu(hwnd windows.Handle) {
	hMenuRaw, _, _ := procCreatePopupMenu.Call()
	if hMenuRaw == 0 {
		return
	}
	hMenu := windows.Handle(hMenuRaw)
	defer func() { _, _, _ = procDestroyMenu.Call(uintptr(hMenu)) }()

	t.mu.Lock()
	snap := t.snap
	t.mu.Unlock()

	statusText := "nju-connect · Disconnected"
	if snap.Scenario == ScenarioConnected {
		statusText = fmt.Sprintf("nju-connect · %s (%s)", snap.Backend.Title(), snap.SOCKSListen)
	} else if snap.Phase == PhaseDegraded {
		statusText = "nju-connect · Attention Required"
	} else if snap.ServiceEnabled {
		statusText = fmt.Sprintf("nju-connect · %s Connecting…", snap.Backend.Title())
	}

	appendWinMenuItem(hMenu, mfString|mfDisabled|mfGrayed, 0, statusText)
	appendWinMenuItem(hMenu, mfSeparator, 0, "")
	appendWinMenuItem(hMenu, mfString, menuCmdOpenPanel, "Open Control Panel")
	_, _, _ = procSetMenuDefaultItem.Call(uintptr(hMenu), menuCmdOpenPanel, 0)

	appendWinMenuItem(hMenu, mfSeparator, 0, "")
	easyFlags := uint32(mfString)
	if snap.ServiceEnabled && snap.Backend == BackendEasyConnect {
		easyFlags |= mfChecked
	}
	appendWinMenuItem(hMenu, easyFlags, menuCmdConnectEasy, "Connect EasyConnect")

	atrustFlags := uint32(mfString)
	if snap.ServiceEnabled && snap.Backend == BackendATrust {
		atrustFlags |= mfChecked
	}
	appendWinMenuItem(hMenu, atrustFlags, menuCmdConnectATrust, "Connect aTrust")

	discFlags := uint32(mfString)
	if !snap.ServiceEnabled {
		discFlags |= mfDisabled | mfGrayed
	}
	appendWinMenuItem(hMenu, discFlags, menuCmdDisconnect, "Disconnect")

	appendWinMenuItem(hMenu, mfSeparator, 0, "")
	appendWinMenuItem(hMenu, mfString, menuCmdCopySOCKS, fmt.Sprintf("Copy SOCKS5 (%s)", snap.SOCKSListen))
	appendWinMenuItem(hMenu, mfString, menuCmdCopyPAC, "Copy Campus Auto-PAC URL")

	appendWinMenuItem(hMenu, mfSeparator, 0, "")
	if snap.ServiceEnabled {
		appendWinMenuItem(hMenu, mfString, menuCmdDisconnectQuit, "Disconnect && Quit")
	}
	appendWinMenuItem(hMenu, mfString, menuCmdQuit, "Quit")

	var pt pointW
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(uintptr(hwnd))
	_, _, _ = procTrackPopupMenu.Call(
		uintptr(hMenu),
		tpmRightButton|tpmBottomAlign|tpmLeftAlign,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		uintptr(hwnd),
		0,
	)
	_, _, _ = procPostMessageW.Call(uintptr(hwnd), wmNull, 0, 0)
}

func appendWinMenuItem(hMenu windows.Handle, flags uint32, id uintptr, label string) {
	var ptr *uint16
	if flags&mfSeparator == 0 {
		ptr, _ = windows.UTF16PtrFromString(label)
	}
	_, _, _ = procAppendMenuW.Call(uintptr(hMenu), uintptr(flags), id, uintptr(unsafe.Pointer(ptr)))
}

func (t *winTrayRuntime) handleMenuCommand(cmdID uint32) {
	t.mu.Lock()
	snap := t.snap
	t.mu.Unlock()

	switch cmdID {
	case menuCmdOpenPanel:
		go func() { _ = OpenAppWindow(t.opts.Server.LaunchURL()) }()
	case menuCmdConnectEasy:
		go func() { _ = t.opts.Controller.ActivateBackend(context.Background(), BackendEasyConnect) }()
	case menuCmdConnectATrust:
		go func() { _ = t.opts.Controller.ActivateBackend(context.Background(), BackendATrust) }()
	case menuCmdDisconnect:
		go func() { _ = t.opts.Controller.Disconnect(context.Background()) }()
	case menuCmdCopySOCKS:
		_ = setWindowsClipboardText(t.hwnd, snap.SOCKSListen)
	case menuCmdCopyPAC:
		_ = setWindowsClipboardText(t.hwnd, t.opts.Server.PACURL())
	case menuCmdDisconnectQuit:
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = t.opts.Controller.Disconnect(ctx)
			_, _, _ = procPostMessageW.Call(uintptr(t.hwnd), wmTrayShutdown, 0, 0)
		}()
	case menuCmdQuit:
		_, _, _ = procPostMessageW.Call(uintptr(t.hwnd), wmTrayShutdown, 0, 0)
	}
}

func createWin32TrayHICON(state IconState) (windows.Handle, error) {
	const size = 32
	pixels := RenderTrayIconBGRA(state, size)

	bmi := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       size,
		BiHeight:      -size, // top-down DIB
		BiPlanes:      1,
		BiBitCount:    32,
		BiCompression: 0, // BI_RGB
	}

	var bitsPtr *byte
	hColorRaw, _, err := procCreateDIBSection.Call(
		0,
		uintptr(unsafe.Pointer(&bmi)),
		0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bitsPtr)),
		0,
		0,
	)
	if hColorRaw == 0 || bitsPtr == nil {
		return 0, fmt.Errorf("CreateDIBSection failed: %w", err)
	}
	defer func() { _, _, _ = procDeleteObject.Call(hColorRaw) }()

	dst := unsafe.Slice(bitsPtr, len(pixels))
	copy(dst, pixels)

	// 1bpp monochrome mask bitmap (32x32 = 128 bytes of zeros for full 32-bit alpha channel use).
	var maskBits [size * size / 8]byte
	hMaskRaw, _, maskErr := procCreateBitmap.Call(
		size,
		size,
		1,
		1,
		uintptr(unsafe.Pointer(&maskBits[0])),
	)
	if hMaskRaw == 0 {
		return 0, fmt.Errorf("CreateBitmap failed: %w", maskErr)
	}
	defer func() { _, _, _ = procDeleteObject.Call(hMaskRaw) }()

	ii := iconInfoW{
		FIcon:    1,
		HbmMask:  windows.Handle(hMaskRaw),
		HbmColor: windows.Handle(hColorRaw),
	}
	hIconRaw, _, iconErr := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if hIconRaw == 0 {
		return 0, fmt.Errorf("CreateIconIndirect failed: %w", iconErr)
	}
	return windows.Handle(hIconRaw), nil
}

func (t *winTrayRuntime) destroyIcons() {
	for k, h := range t.icons {
		if h != 0 {
			_, _, _ = procDestroyIcon.Call(uintptr(h))
		}
		delete(t.icons, k)
	}
}

func setWindowsClipboardText(hwnd windows.Handle, text string) error {
	utf16Data, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(utf16Data) * 2)

	opened, _, openErr := procOpenClipboard.Call(uintptr(hwnd))
	if opened == 0 {
		return openErr
	}
	defer func() { _, _, _ = procCloseClipboard.Call() }()

	_, _, _ = procEmptyClipboard.Call()

	hMem, _, allocErr := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return allocErr
	}
	lockedPtr, _, lockErr := procGlobalLock.Call(hMem)
	if lockedPtr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return lockErr
	}
	_, _, _ = procRtlMoveMemory.Call(lockedPtr, uintptr(unsafe.Pointer(&utf16Data[0])), byteLen)
	_, _, _ = procGlobalUnlock.Call(hMem)

	res, _, setErr := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return setErr
	}
	return nil
}
