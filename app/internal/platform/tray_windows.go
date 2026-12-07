// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	procRegisterClassExW       = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW        = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW         = modUser32.NewProc("DefWindowProcW")
	procDestroyWindow          = modUser32.NewProc("DestroyWindow")
	procGetMessageW            = modUser32.NewProc("GetMessageW")
	procTranslateMessage       = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW       = modUser32.NewProc("DispatchMessageW")
	procPostMessageW           = modUser32.NewProc("PostMessageW")
	procPostQuitMessage        = modUser32.NewProc("PostQuitMessage")
	procSetTimer               = modUser32.NewProc("SetTimer")
	procKillTimer              = modUser32.NewProc("KillTimer")
	procRegisterWindowMessageW = modUser32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu        = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW            = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu         = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu            = modUser32.NewProc("DestroyMenu")
	procGetCursorPos           = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow    = modUser32.NewProc("SetForegroundWindow")
	procGetDoubleClickTime     = modUser32.NewProc("GetDoubleClickTime")
	procLoadIconW              = modUser32.NewProc("LoadIconW")
	procLoadImageW             = modUser32.NewProc("LoadImageW")
	procGetSystemMetrics       = modUser32.NewProc("GetSystemMetrics")
	procCreateIconIndirect     = modUser32.NewProc("CreateIconIndirect")
	procDestroyIcon            = modUser32.NewProc("DestroyIcon")
	procGetModuleHandleW       = modKernel32.NewProc("GetModuleHandleW")
	procShellNotifyIconW       = modShell32.NewProc("Shell_NotifyIconW")
	procCreateBitmap           = modGdi32.NewProc("CreateBitmap")
	procDeleteObject           = modGdi32.NewProc("DeleteObject")
)

const (
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmNull          = 0x0000
	wmContextMenu   = 0x007B
	wmCommand       = 0x0111
	wmTimer         = 0x0113
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmApp           = 0x8000
	wmTrayIcon      = wmApp + 1
	wmQuitTray      = wmApp + 2

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2

	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4
	nifInfo    = 0x10
	niifInfo   = 0x1

	mfString    = 0x0
	mfChecked   = 0x8
	mfSeparator = 0x800

	tpmRightButton = 0x2
	tpmBottomAlign = 0x20
	tpmReturnCmd   = 0x100
	idiApplication = 32512
	timerTip       = 1
	timerMenu      = 2
	tipIntervalMs  = 5000
	trayIconID     = 1
	menuOpen       = 1
	menuAutostart  = 2
	menuQuit       = 3
	trayClassName  = "KumikiDeckTrayWindow"
	errClassExists = 1410
	iconSize       = 32
)

// wndClassEx mirrors WNDCLASSEXW (winuser.h); natural Go alignment matches the C layout.
type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

// notifyIconData mirrors NOTIFYICONDATAW (shellapi.h, Vista+ layout incl. guidItem and
// hBalloonIcon). Sizes with natural alignment: 976 bytes (64-bit), 956 bytes (32-bit).
type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeout         uint32 // union with uVersion
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         guid
	hBalloonIcon     uintptr
}

// msg mirrors MSG (winuser.h): 48 bytes on 64-bit, 28 on 32-bit.
type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

// iconInfo mirrors ICONINFO (winuser.h).
type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type point struct{ x, y int32 }

// tray holds the process-wide tray state (there is only one tray window).
type tray struct {
	mu          sync.Mutex
	hwnd        uintptr
	pendingQuit bool
	added       atomic.Bool // read by Notify from other goroutines
	icon        uintptr
	cb          TrayCallbacks
	taskbarMsg  uint32
}

var (
	theTray     = &tray{}
	wndProcOnce sync.Once
	wndProcAddr uintptr
)

func copyU16(dst []uint16, s string) {
	enc := utf16.Encode([]rune(s))
	max := len(dst) - 1
	if len(enc) > max {
		enc = enc[:max]
		if n := len(enc); n > 0 && enc[n-1] >= 0xD800 && enc[n-1] < 0xDC00 {
			enc = enc[:n-1] // do not cut a surrogate pair in half
		}
	}
	copy(dst, enc)
}

func (t *tray) nid(flags uint32) *notifyIconData {
	d := new(notifyIconData)
	d.cbSize = uint32(unsafe.Sizeof(*d))
	d.hWnd = t.hwnd
	d.uID = trayIconID
	d.uFlags = flags
	return d
}

func shellNotify(op uint32, d *notifyIconData) bool {
	r1, _ := call(procShellNotifyIconW, uintptr(op), uintptr(unsafe.Pointer(d)))
	runtime.KeepAlive(d)
	return r1 != 0
}

func (t *tray) tooltip() string {
	if t.cb.Tooltip != nil {
		if s := t.cb.Tooltip(); s != "" {
			return s
		}
	}
	return "Kumiki Deck"
}

// add (re-)adds the icon; called at start, from the timer if it failed, and on TaskbarCreated.
func (t *tray) add() {
	d := t.nid(nifMessage | nifIcon | nifTip)
	d.uCallbackMessage = wmTrayIcon
	d.hIcon = t.icon
	copyU16(d.szTip[:], t.tooltip())
	t.added.Store(shellNotify(nimAdd, d))
}

func (t *tray) refresh() {
	if !t.added.Load() {
		t.add()
		return
	}
	d := t.nid(nifTip)
	copyU16(d.szTip[:], t.tooltip())
	shellNotify(nimModify, d)
}

func (t *tray) shutdown() {
	call(procKillTimer, t.hwnd, timerTip)
	call(procKillTimer, t.hwnd, timerMenu)
	if t.added.Load() {
		shellNotify(nimDelete, t.nid(0))
		t.added.Store(false)
	}
	call(procDestroyWindow, t.hwnd)
}

func safely(f func()) {
	defer func() { _ = recover() }()
	if f != nil {
		f()
	}
}

func (t *tray) showMenu() {
	menu, _ := call(procCreatePopupMenu)
	if menu == 0 {
		return
	}
	defer call(procDestroyMenu, menu)
	add := func(flags, id uintptr, text string) {
		var p *uint16
		if text != "" {
			p, _ = wstr(text)
		}
		call(procAppendMenuW, menu, flags, id, uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
	add(mfString, menuOpen, "Einstellungen öffnen")
	flags := uintptr(mfString)
	if t.cb.Autostart != nil && t.cb.Autostart() {
		flags |= mfChecked
	}
	add(flags, menuAutostart, "Mit Windows starten")
	add(mfSeparator, 0, "")
	add(mfString, menuQuit, "Beenden")

	pt := new(point)
	call(procGetCursorPos, uintptr(unsafe.Pointer(pt)))
	// Workaround (KB 135788): without foreground the menu would not close on outside clicks.
	call(procSetForegroundWindow, t.hwnd)
	cmd, _ := call(procTrackPopupMenu, menu, tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(uint32(pt.x)), uintptr(uint32(pt.y)), 0, t.hwnd, 0)
	call(procPostMessageW, t.hwnd, wmNull, 0, 0)
	switch cmd {
	case menuOpen:
		go safely(t.cb.OnOpen)
	case menuAutostart:
		cur := t.cb.Autostart != nil && t.cb.Autostart()
		if t.cb.OnAutostart != nil {
			go safely(func() { t.cb.OnAutostart(!cur) })
		}
	case menuQuit:
		go safely(t.cb.OnQuit)
	}
}

func defWindowProc(hwnd, m, wp, lp uintptr) uintptr {
	r, _ := call(procDefWindowProcW, hwnd, m, wp, lp)
	return r
}

func trayWndProc(hwnd, m, wp, lp uintptr) (ret uintptr) {
	defer func() {
		if recover() != nil {
			ret = defWindowProc(hwnd, m, wp, lp)
		}
	}()
	t := theTray
	if t.taskbarMsg != 0 && uint32(m) == t.taskbarMsg {
		t.add() // Explorer restarted: the icon is gone
		return 0
	}
	switch uint32(m) {
	case wmTrayIcon:
		switch uint32(lp) { // legacy callback: lParam = mouse message
		case wmLButtonUp:
			// Delay the menu by the double-click time so a double click can open the settings instead.
			dct, _ := call(procGetDoubleClickTime)
			call(procSetTimer, hwnd, timerMenu, dct, 0)
		case wmLButtonDblClk:
			call(procKillTimer, hwnd, timerMenu)
			go safely(t.cb.OnOpen)
		case wmRButtonUp, wmContextMenu:
			t.showMenu()
		}
		return 0
	case wmTimer:
		switch wp {
		case timerTip:
			t.refresh()
		case timerMenu:
			call(procKillTimer, hwnd, timerMenu)
			t.showMenu()
		}
		return 0
	case wmQuitTray, wmClose:
		t.shutdown()
		return 0
	case wmDestroy:
		call(procPostQuitMessage, 0)
		return 0
	}
	return defWindowProc(hwnd, m, wp, lp)
}

func (w *winPlatform) RunTray(cb TrayCallbacks) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t := theTray

	t.mu.Lock()
	if t.hwnd != 0 {
		t.mu.Unlock()
		return errors.New("das Tray-Symbol läuft bereits")
	}
	t.cb = cb
	t.mu.Unlock()

	wndProcOnce.Do(func() { wndProcAddr = syscall.NewCallback(trayWndProc) })

	own := true
	icon, err := loadResIcon()
	if err != nil {
		icon, err = createAppIcon()
	}
	if err != nil {
		own = false
		icon, _ = call(procLoadIconW, 0, idiApplication) // fallback: standard application icon
	}
	t.icon = icon
	defer func() {
		if own && icon != 0 {
			call(procDestroyIcon, icon)
		}
	}()

	inst, _ := call(procGetModuleHandleW, 0)
	cn, err := wstr(trayClassName)
	if err != nil {
		return err
	}
	wc := new(wndClassEx)
	wc.size = uint32(unsafe.Sizeof(*wc))
	wc.wndProc = wndProcAddr
	wc.instance = inst
	wc.className = cn
	atom, cerr := call(procRegisterClassExW, uintptr(unsafe.Pointer(wc)))
	if atom == 0 && cerr != syscall.Errno(errClassExists) {
		return fail("Registrierung der Fensterklasse für das Tray-Symbol", cerr)
	}
	// A normal (hidden) top-level window: message-only windows do not receive TaskbarCreated.
	hwnd, cerr := call(procCreateWindowExW, 0, uintptr(unsafe.Pointer(cn)), uintptr(unsafe.Pointer(cn)),
		0, 0, 0, 0, 0, 0, 0, inst, 0)
	runtime.KeepAlive(wc)
	runtime.KeepAlive(cn)
	if hwnd == 0 {
		return fail("Erstellen des Tray-Fensters", cerr)
	}
	tm, _ := wstr("TaskbarCreated")
	id, _ := call(procRegisterWindowMessageW, uintptr(unsafe.Pointer(tm)))
	runtime.KeepAlive(tm)

	t.mu.Lock()
	t.hwnd = hwnd
	t.taskbarMsg = uint32(id)
	quitNow := t.pendingQuit
	t.pendingQuit = false
	t.mu.Unlock()

	if quitNow {
		call(procPostMessageW, hwnd, wmQuitTray, 0, 0)
	} else {
		t.add()
		call(procSetTimer, hwnd, timerTip, tipIntervalMs, 0)
	}

	var runErr error
	m := new(msg)
	for {
		r, _ := call(procGetMessageW, uintptr(unsafe.Pointer(m)), 0, 0, 0)
		if int32(r) == 0 {
			break // WM_QUIT
		}
		if int32(r) < 0 {
			runErr = errors.New("Fehler in der Nachrichtenschleife des Tray-Symbols (GetMessage)")
			t.shutdown()
			break
		}
		call(procTranslateMessage, uintptr(unsafe.Pointer(m)))
		call(procDispatchMessageW, uintptr(unsafe.Pointer(m)))
	}
	runtime.KeepAlive(m)

	t.mu.Lock()
	t.hwnd = 0
	t.added.Store(false)
	t.mu.Unlock()
	return runErr
}

func (w *winPlatform) Quit() {
	t := theTray
	t.mu.Lock()
	h := t.hwnd
	if h == 0 {
		t.pendingQuit = true // RunTray has not started yet: stop as soon as it does
	}
	t.mu.Unlock()
	if h != 0 {
		call(procPostMessageW, h, wmQuitTray, 0, 0)
	}
}

// Notify shows a balloon tip via the tray icon; without a running tray it does nothing.
func (w *winPlatform) Notify(title, message string) {
	t := theTray
	t.mu.Lock()
	h := t.hwnd
	added := t.added.Load()
	t.mu.Unlock()
	if h == 0 || !added {
		return
	}
	d := &notifyIconData{cbSize: uint32(unsafe.Sizeof(notifyIconData{})), hWnd: h, uID: trayIconID, uFlags: nifInfo, dwInfoFlags: niifInfo}
	copyU16(d.szInfoTitle[:], title)
	copyU16(d.szInfo[:], message)
	shellNotify(nimModify, d)
}

// loadResIcon lädt das App-Symbol (Ressource 1 aus rsrc_windows_*.syso) in der
// Größe kleiner Symbole (Infobereich, DPI-abhängig 16–32 px).
func loadResIcon() (uintptr, error) {
	const imageIcon, smCxSmIcon, smCySmIcon = 1, 49, 50
	inst, _ := call(procGetModuleHandleW, 0)
	cx, _ := call(procGetSystemMetrics, smCxSmIcon)
	cy, _ := call(procGetSystemMetrics, smCySmIcon)
	h, cerr := call(procLoadImageW, inst, 1, imageIcon, cx, cy, 0)
	if h == 0 {
		return 0, fail("Laden des App-Symbols", cerr)
	}
	return h, nil
}

// createAppIcon (Ersatz, falls die Ressource fehlt) renders a 32x32 icon: orange rounded square with a white "K".
func createAppIcon() (uintptr, error) {
	const n = iconSize
	px := make([]byte, n*n*4) // BGRA, straight alpha, top-down
	const ss = 4
	inRound := func(x, y float64) bool {
		const lo, hi, r = 1.0, 31.0, 7.0
		if x < lo || x > hi || y < lo || y > hi {
			return false
		}
		cx := math.Min(math.Max(x, lo+r), hi-r)
		cy := math.Min(math.Max(y, lo+r), hi-r)
		return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
	}
	seg := func(x, y, ax, ay, bx, by, hw float64) bool {
		dx, dy := bx-ax, by-ay
		t := ((x-ax)*dx + (y-ay)*dy) / (dx*dx + dy*dy)
		t = math.Min(math.Max(t, 0), 1)
		px, py := ax+t*dx-x, ay+t*dy-y
		return px*px+py*py <= hw*hw
	}
	inK := func(x, y float64) bool {
		return seg(x, y, 10.5, 7, 10.5, 25, 2.2) ||
			seg(x, y, 12, 16.5, 22, 7.5, 2.2) ||
			seg(x, y, 13.5, 15.5, 22.5, 25, 2.2)
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			shape, k := 0, 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := float64(x) + (float64(sx)+0.5)/ss
					fy := float64(y) + (float64(sy)+0.5)/ss
					if inRound(fx, fy) {
						shape++
						if inK(fx, fy) {
							k++
						}
					}
				}
			}
			if shape == 0 {
				continue
			}
			w := float64(k) / float64(shape) // white share
			b := byte(math.Round(0x28 + w*(255-0x28)))
			g := byte(math.Round(0x8C + w*(255-0x8C)))
			r := byte(math.Round(0xF2 + w*(255-0xF2)))
			o := (y*n + x) * 4
			px[o], px[o+1], px[o+2] = b, g, r
			px[o+3] = byte(shape * 255 / (ss * ss))
		}
	}
	color, cerr := call(procCreateBitmap, n, n, 1, 32, uintptr(unsafe.Pointer(&px[0])))
	runtime.KeepAlive(px)
	if color == 0 {
		return 0, fail("Erzeugen des Symbol-Bitmaps", cerr)
	}
	defer call(procDeleteObject, color)
	maskBits := make([]byte, n*n/8) // 1 bpp, rows are 32 bit = 4 bytes wide
	mask, cerr := call(procCreateBitmap, n, n, 1, 1, uintptr(unsafe.Pointer(&maskBits[0])))
	runtime.KeepAlive(maskBits)
	if mask == 0 {
		return 0, fail("Erzeugen der Symbol-Maske", cerr)
	}
	defer call(procDeleteObject, mask)
	ii := &iconInfo{fIcon: 1, hbmMask: mask, hbmColor: color}
	h, cerr := call(procCreateIconIndirect, uintptr(unsafe.Pointer(ii)))
	runtime.KeepAlive(ii)
	if h == 0 {
		return 0, fail("Erzeugen des Symbols (CreateIconIndirect)", cerr)
	}
	return h, nil
}

var _ = fmt.Sprint
