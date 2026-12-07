// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	procGetSystemTimes          = modKernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx    = modKernel32.NewProc("GlobalMemoryStatusEx")
	modPdh                      = syscall.NewLazyDLL("pdh.dll")
	procPdhOpenQueryW           = modPdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounterW   = modPdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData     = modPdh.NewProc("PdhCollectQueryData")
	procPdhGetFormattedCounterA = modPdh.NewProc("PdhGetFormattedCounterArrayW")
	procSetForegroundWindow2    = modUser32.NewProc("SetForegroundWindow")
	procShowWindow              = modUser32.NewProc("ShowWindow")
	procIsIconic                = modUser32.NewProc("IsIconic")
	procKeybdEvent              = modUser32.NewProc("keybd_event")
)

type filetime struct{ lo, hi uint32 }

func (f filetime) u64() uint64 { return uint64(f.hi)<<32 | uint64(f.lo) }

type memStatusEx struct {
	length                                  uint32
	memoryLoad                              uint32
	totalPhys, availPhys, totalPage, availP uint64
	totalVirtual, availVirtual, availExt    uint64
}

var stats struct {
	mu                sync.Mutex
	idle, kern, user  uint64
	gpuQuery, gpuCntr uintptr
	gpuInit, gpuOK    bool
}

// pdhFmtCounterValueItem entspricht PDH_FMT_COUNTERVALUE_ITEM_W (Name-Zeiger, Status, Wert).
type pdhFmtCounterValueItem struct {
	name   *uint16
	status uint32
	_      uint32
	value  float64
}

const pdhFmtDouble = 0x00000200

// gpuLoad summiert die 3D-Auslastung aller Prozesse (Leistungsindikator „GPU Engine“,
// Windows 10 1709+). -1, wenn nicht verfügbar.
func gpuLoad() int {
	if !stats.gpuInit {
		stats.gpuInit = true
		if procPdhOpenQueryW.Find() != nil {
			return -1
		}
		var q uintptr
		if r, _ := call(procPdhOpenQueryW, 0, 0, uintptr(unsafe.Pointer(&q))); r != 0 {
			return -1
		}
		path, _ := wstr(`\GPU Engine(*engtype_3D)\Utilization Percentage`)
		var c uintptr
		if r, _ := call(procPdhAddEnglishCounterW, q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&c))); r != 0 {
			return -1
		}
		stats.gpuQuery, stats.gpuCntr, stats.gpuOK = q, c, true
		call(procPdhCollectQueryData, q) // erster Messpunkt
		return -1
	}
	if !stats.gpuOK {
		return -1
	}
	if r, _ := call(procPdhCollectQueryData, stats.gpuQuery); r != 0 {
		return -1
	}
	var size, count uint32
	call(procPdhGetFormattedCounterA, stats.gpuCntr, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if size == 0 || size > 4<<20 {
		return -1
	}
	buf := make([]byte, size)
	if r, _ := call(procPdhGetFormattedCounterA, stats.gpuCntr, pdhFmtDouble, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return -1
	}
	items := unsafe.Slice((*pdhFmtCounterValueItem)(unsafe.Pointer(&buf[0])), count)
	sum := 0.0
	for _, it := range items {
		if it.status == 0 && it.value > 0 {
			sum += it.value
		}
	}
	if sum > 100 {
		sum = 100
	}
	return int(sum + 0.5)
}

// SystemStats misst CPU (seit dem letzten Aufruf), RAM und GPU.
func (w *winPlatform) SystemStats() (cpu, ram, gpu int, err error) {
	stats.mu.Lock()
	defer stats.mu.Unlock()
	var idle, kern, user filetime
	if r, e := call(procGetSystemTimes, uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user))); r == 0 {
		return 0, 0, -1, fail("CPU-Auslastung lesen", e)
	}
	di, dk, du := idle.u64()-stats.idle, kern.u64()-stats.kern, user.u64()-stats.user
	if stats.kern != 0 && dk+du > 0 { // Kernelzeit enthält die Leerlaufzeit
		cpu = int(float64(dk+du-di)*100/float64(dk+du) + 0.5)
	}
	stats.idle, stats.kern, stats.user = idle.u64(), kern.u64(), user.u64()
	ms := memStatusEx{length: uint32(unsafe.Sizeof(memStatusEx{}))}
	if r, _ := call(procGlobalMemoryStatusEx, uintptr(unsafe.Pointer(&ms))); r != 0 {
		ram = int(ms.memoryLoad)
	}
	return cpu, ram, gpuLoad(), nil
}

// FocusWindow sucht das sichtbare Hauptfenster von exe und holt es nach vorne.
func (w *winPlatform) FocusWindow(exe string) (bool, error) {
	hwnd := findWindow(exe)
	if hwnd == 0 {
		return false, nil
	}
	if r, _ := call(procIsIconic, hwnd); r != 0 {
		call(procShowWindow, hwnd, 9) // SW_RESTORE
	}
	// Windows erlaubt SetForegroundWindow nur nach einer Eingabe: kurz Alt drücken.
	call(procKeybdEvent, 0x12, 0, 0, 0)
	call(procKeybdEvent, 0x12, 0, 2, 0)
	if r, e := call(procSetForegroundWindow2, hwnd); r == 0 {
		return true, fail("Fenster in den Vordergrund holen", e)
	}
	return true, nil
}

var findState struct {
	sync.Mutex
	exe  string
	hwnd uintptr
	cb   uintptr
	once sync.Once
}

func findProc(hwnd, _ uintptr) uintptr {
	if v, _ := call(procIsWindowVisible, hwnd); v == 0 {
		return 1
	}
	if n, _ := call(procGetWindowTextLenW, hwnd); n == 0 {
		return 1
	}
	var pid uint32
	call(procGetWindowThreadProcessID, hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != 0 && strings.EqualFold(processName(pid), findState.exe) {
		findState.hwnd = hwnd
		return 0 // gefunden → Aufzählung beenden
	}
	return 1
}

func findWindow(exe string) uintptr {
	exe = strings.TrimSpace(exe)
	if i := strings.LastIndexAny(exe, `\/`); i >= 0 {
		exe = exe[i+1:]
	}
	if exe == "" {
		return 0
	}
	if !strings.HasSuffix(strings.ToLower(exe), ".exe") {
		exe += ".exe"
	}
	findState.once.Do(func() { findState.cb = syscall.NewCallback(findProc) })
	findState.Lock()
	defer findState.Unlock()
	findState.exe, findState.hwnd = exe, 0
	call(procEnumWindows, findState.cb, 0)
	return findState.hwnd
}

var listState struct {
	sync.Mutex
	names map[string]bool
	cb    uintptr
	once  sync.Once
}

func listProc(hwnd, _ uintptr) uintptr {
	if v, _ := call(procIsWindowVisible, hwnd); v == 0 {
		return 1
	}
	if n, _ := call(procGetWindowTextLenW, hwnd); n == 0 {
		return 1
	}
	var pid uint32
	call(procGetWindowThreadProcessID, hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != 0 {
		if name := processName(pid); name != "" {
			listState.names[name] = true
		}
	}
	return 1
}

// RunningApps listet Programme mit Ton (Lautstärkemixer) und mit sichtbarem Fenster.
func (w *winPlatform) RunningApps() ([]string, []string, error) {
	listState.once.Do(func() { listState.cb = syscall.NewCallback(listProc) })
	listState.Lock()
	listState.names = map[string]bool{}
	call(procEnumWindows, listState.cb, 0)
	wins := sortedKeys(listState.names)
	listState.Unlock()
	a, err := audioApps()
	seen := map[string]bool{}
	for _, n := range a {
		seen[n] = true
	}
	return sortedKeys(seen), wins, err
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		if !strings.EqualFold(k, "explorer.exe") && !strings.EqualFold(k, "ApplicationFrameHost.exe") && !strings.EqualFold(k, "TextInputHost.exe") {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}
