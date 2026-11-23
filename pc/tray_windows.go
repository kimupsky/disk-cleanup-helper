//go:build windows

package main

import (
	_ "embed"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

//go:embed tray.png
var trayPNG []byte

var (
	user32                    = syscall.NewLazyDLL("user32.dll")
	pRegisterClassExW         = user32.NewProc("RegisterClassExW")
	pCreateWindowExW          = user32.NewProc("CreateWindowExW")
	pDefWindowProcW           = user32.NewProc("DefWindowProcW")
	pGetMessageW              = user32.NewProc("GetMessageW")
	pTranslateMessage         = user32.NewProc("TranslateMessage")
	pDispatchMessageW         = user32.NewProc("DispatchMessageW")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pDestroyWindow            = user32.NewProc("DestroyWindow")
	pPostQuitMessage          = user32.NewProc("PostQuitMessage")
	pCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	pAppendMenuW              = user32.NewProc("AppendMenuW")
	pTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	pDestroyMenu              = user32.NewProc("DestroyMenu")
	pGetCursorPos             = user32.NewProc("GetCursorPos")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	pCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	pDestroyIcon              = user32.NewProc("DestroyIcon")
	pShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	pGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
)

type wndClassEx struct {
	CbSize     uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	PtX     int32
	PtY     int32
	Private uint32
}

// NOTIFYICONDATAW (64비트: 976바이트)
type notifyIconData struct {
	CbSize           uint32
	Wnd              uintptr
	ID               uint32
	Flags            uint32
	CallbackMessage  uint32
	Icon             uintptr
	Tip              [128]uint16
	State            uint32
	StateMask        uint32
	Info             [256]uint16
	TimeoutOrVersion uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	GuidItem         [16]byte
	BalloonIcon      uintptr
}

const (
	wmDestroy     = 0x0002
	wmApp         = 0x8000
	wmTray        = wmApp + 1
	wmTrayQuit    = wmApp + 3
	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nifMessage    = 0x1
	nifIcon       = 0x2
	nifTip        = 0x4
	nifInfo       = 0x10
	niifInfo      = 0x1
	niifWarning   = 0x2
	ninBalloonClk = 0x405
	mfString      = 0x0
	mfSeparator   = 0x800
	tpmReturnCmd  = 0x100
	tpmRightBtn   = 0x2
	tpmBottom     = 0x20
)

var tray struct {
	sync.Mutex
	hwnd    uintptr
	icon    uintptr
	app     *App
	done    chan struct{}
	created uint32 // TaskbarCreated 메시지 (탐색기가 다시 켜지면 아이콘 다시 추가)
}

func trayAvailable() bool { return true }

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func baseNID() notifyIconData {
	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Wnd = tray.hwnd
	nid.ID = 1
	return nid
}

func addTrayIcon() {
	nid := baseNID()
	nid.Flags = nifMessage | nifIcon | nifTip
	nid.CallbackMessage = wmTray
	nid.Icon = tray.icon
	copyUTF16(nid.Tip[:], "디스크 정리 도우미")
	pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func trayWndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	switch uint32(msg) {
	case wmTray:
		switch uint32(lparam & 0xffff) {
		case 0x202, 0x203, ninBalloonClk: // 왼쪽 클릭, 더블 클릭, 알림 클릭
			if a := tray.app; a != nil {
				go a.openWindow()
			}
		case 0x205: // 오른쪽 클릭
			showTrayMenu(hwnd)
		}
		return 0
	case wmTrayQuit:
		nid := baseNID()
		pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	if tray.created != 0 && uint32(msg) == tray.created {
		addTrayIcon()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

func showTrayMenu(hwnd uintptr) {
	menu, _, _ := pCreatePopupMenu.Call()
	add := func(id uintptr, text string) {
		t, _ := syscall.UTF16PtrFromString(text)
		pAppendMenuW.Call(menu, mfString, id, uintptr(unsafe.Pointer(t)))
	}
	add(1, "디스크 정리 도우미 열기")
	add(2, "지금 디스크 상태 확인")
	pAppendMenuW.Call(menu, mfSeparator, 0, 0)
	add(3, "종료")
	var pt struct{ X, Y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightBtn|tpmBottom, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	pPostMessageW.Call(hwnd, 0, 0, 0)
	pDestroyMenu.Call(menu)
	a := tray.app
	if a == nil {
		return
	}
	switch cmd {
	case 1:
		go a.openWindow()
	case 2:
		go a.checkDisks(true)
	case 3:
		go a.shutdown()
	}
}

// startTray: 작업 표시줄 알림 영역에 아이콘을 띄움 (전용 스레드에서 메시지 루프 실행)
func (a *App) startTray() {
	tray.Lock()
	if tray.hwnd != 0 {
		tray.Unlock()
		a.trayOn.Store(true)
		return
	}
	tray.app = a
	tray.done = make(chan struct{})
	ready := make(chan bool)
	tray.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(tray.done)
		hinst, _, _ := pGetModuleHandleW.Call(0)
		cls, _ := syscall.UTF16PtrFromString("DiskCleanupHelperTray")
		wc := wndClassEx{WndProc: syscall.NewCallback(trayWndProc), Instance: hinst, ClassName: cls}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		title, _ := syscall.UTF16PtrFromString("디스크 정리 도우미")
		hwnd, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)), 0, 0, 0, 0, 0, 0, 0, hinst, 0)
		if hwnd == 0 {
			ready <- false
			return
		}
		tc, _ := syscall.UTF16PtrFromString("TaskbarCreated")
		created, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tc)))
		icon, _, _ := pCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&trayPNG[0])), uintptr(len(trayPNG)), 1, 0x00030000, 0, 0, 0)
		tray.Lock()
		tray.hwnd, tray.icon, tray.created = hwnd, icon, uint32(created)
		tray.Unlock()
		addTrayIcon()
		ready <- true
		var m winMsg
		for {
			r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
		tray.Lock()
		if tray.icon != 0 {
			pDestroyIcon.Call(tray.icon)
		}
		tray.hwnd, tray.icon = 0, 0
		tray.Unlock()
	}()
	if <-ready {
		a.trayOn.Store(true)
	}
}

func stopTray() {
	tray.Lock()
	hwnd, done := tray.hwnd, tray.done
	tray.Unlock()
	if hwnd == 0 {
		return
	}
	pPostMessageW.Call(hwnd, wmTrayQuit, 0, 0)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

func trayNotify(title, msg string) {
	tray.Lock()
	defer tray.Unlock()
	if tray.hwnd == 0 {
		return
	}
	nid := baseNID()
	nid.Flags = nifInfo
	copyUTF16(nid.InfoTitle[:], title)
	copyUTF16(nid.Info[:], msg)
	nid.InfoFlags = niifWarning
	pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

// setAutostart: 로그인할 때 트레이로 시작 (현재 사용자 '시작 프로그램')
func setAutostart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		if err := k.DeleteValue("DiskCleanupHelper"); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("DiskCleanupHelper", `"`+exe+`" --tray`)
}
