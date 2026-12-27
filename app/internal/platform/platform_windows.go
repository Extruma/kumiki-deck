// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	procShellExecuteW             = modShell32.NewProc("ShellExecuteW")
	procGetForegroundWindow       = modUser32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessID  = modUser32.NewProc("GetWindowThreadProcessId")
	procOpenProcess               = modKernel32.NewProc("OpenProcess")
	procQueryFullProcessImageName = modKernel32.NewProc("QueryFullProcessImageNameW")
	procCreateMutexW              = modKernel32.NewProc("CreateMutexW")
)

const (
	swShowNormal                   = 1
	processQueryLimitedInformation = 0x1000
	errorAlreadyExists             = 183
	createNoWindow                 = 0x08000000
	createNewConsole               = 0x00000010
	coinitDisableOle1DDE           = 0x4
	shellExecuteTimeout            = 20 * time.Second
)

type winPlatform struct {
	mu    sync.Mutex
	mutex syscall.Handle // single-instance mutex, held until process exit
}

func newPlatform() Platform { return &winPlatform{} }

func (w *winPlatform) Name() string { return "windows" }

func shellExecuteMessage(code uintptr) string {
	switch code {
	case 0:
		return "zu wenig Speicher"
	case 2:
		return "Datei nicht gefunden"
	case 3:
		return "Pfad nicht gefunden"
	case 5:
		return "Zugriff verweigert"
	case 26:
		return "Zugriffskonflikt"
	case 27, 28, 29:
		return "Dateizuordnung unvollständig"
	case 31:
		return "keine Anwendung für diesen Dateityp zugeordnet"
	}
	return fmt.Sprintf("Fehlercode %d", code)
}

// shellExecute runs ShellExecuteW("open") on a short-lived locked thread with COM initialised.
func shellExecute(file, params, dir string) error {
	fp, err := wstr(file)
	if err != nil {
		return err
	}
	verb, _ := wstr("open")
	var pp, dp *uint16
	if params != "" {
		if pp, err = wstr(params); err != nil {
			return err
		}
	}
	if dir != "" {
		if dp, err = wstr(dir); err != nil {
			return err
		}
	}
	type result struct {
		code uintptr
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		runtime.LockOSThread() // thread dies with the goroutine, so COM state is discarded
		hr, _ := call(procCoInitializeEx, 0, coinitApartment|coinitDisableOle1DDE)
		if int32(hr) >= 0 {
			defer func() { _, _ = call(procCoUninitialize) }()
		}
		r1, cerr := call(procShellExecuteW, 0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(fp)),
			uintptr(unsafe.Pointer(pp)), uintptr(unsafe.Pointer(dp)), swShowNormal)
		runtime.KeepAlive(verb)
		runtime.KeepAlive(fp)
		runtime.KeepAlive(pp)
		runtime.KeepAlive(dp)
		ch <- result{r1, cerr}
	}()
	select {
	case r := <-ch:
		if r.code <= 32 {
			if r.err != nil && r.code == 0 {
				return fail("Öffnen", r.err)
			}
			return fmt.Errorf("Öffnen von %q fehlgeschlagen: %s", file, shellExecuteMessage(r.code))
		}
		return nil
	case <-time.After(shellExecuteTimeout):
		return fmt.Errorf("Öffnen von %q: Zeitüberschreitung", file)
	}
}

var procCoUninitialize = modOle32.NewProc("CoUninitialize")

func (w *winPlatform) Launch(path, args string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("kein Programm angegeben")
	}
	dir := ""
	if filepath.IsAbs(path) {
		dir = filepath.Dir(path)
	}
	return shellExecute(path, args, dir)
}

func (w *winPlatform) OpenURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(u.Scheme) < 2 {
		return fmt.Errorf("ungültige URL %q (Schema wie https:// fehlt)", raw)
	}
	if strings.EqualFold(u.Scheme, "file") {
		return errors.New("file:-Adressen werden nicht geöffnet")
	}
	return shellExecute(u.String(), "", "")
}

// RunCommand starts the command via cmd /C (keep: cmd /K, window stays open) and does
// not wait for it to finish (fire and forget); the exit code is therefore not reported.
func (w *winPlatform) RunCommand(command string, o RunOpts) error {
	if strings.TrimSpace(command) == "" {
		return errors.New("kein Befehl angegeben")
	}
	c := exec.Command("cmd")
	// /S: strip exactly the outer quotes, so inner quotes survive unchanged
	// (Go's default argument escaping is not understood by cmd.exe).
	sw, hidden := "/C", o.Hidden
	if o.Keep {
		sw, hidden = "/K", false
	}
	attr := &syscall.SysProcAttr{CmdLine: `cmd.exe /S ` + sw + ` "` + command + `"`}
	if hidden {
		attr.HideWindow = true
		attr.CreationFlags = createNoWindow
	} else {
		attr.CreationFlags = createNewConsole
	}
	c.SysProcAttr = attr
	if hidden { // unsichtbar: überwachen, nicht doppelt, Höchstlaufzeit, Prozessbaum beenden
		if err := startBackground(command, c, o.Limit, killTree); err != nil {
			if errors.Is(err, errRunning) {
				return err
			}
			return fmt.Errorf("Befehl konnte nicht gestartet werden: %w", err)
		}
		return nil
	}
	if err := c.Start(); err != nil {
		return fmt.Errorf("Befehl konnte nicht gestartet werden: %w", err)
	}
	go func() { _ = c.Wait() }()
	return nil
}

func (w *winPlatform) ForegroundProcess() (string, error) {
	hwnd, _ := call(procGetForegroundWindow)
	if hwnd == 0 {
		return "", errors.New("kein Vordergrundfenster vorhanden")
	}
	pid := new(uint32)
	tid, cerr := call(procGetWindowThreadProcessID, hwnd, uintptr(unsafe.Pointer(pid)))
	if tid == 0 || *pid == 0 {
		return "", fail("Prozess des Vordergrundfensters ermitteln", cerr)
	}
	h, cerr := call(procOpenProcess, processQueryLimitedInformation, 0, uintptr(*pid))
	if h == 0 {
		return "", fail("Prozess öffnen (evtl. fehlende Rechte)", cerr)
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	buf := make([]uint16, 32768)
	size := new(uint32)
	*size = uint32(len(buf))
	r1, cerr := call(procQueryFullProcessImageName, h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(size)))
	if r1 == 0 {
		return "", fail("Programmpfad ermitteln", cerr)
	}
	return filepath.Base(syscall.UTF16ToString(buf[:*size])), nil
}

func (w *winPlatform) SingleInstance(name string) (bool, error) {
	np, err := wstr(`Local\` + strings.ReplaceAll(name, `\`, "_"))
	if err != nil {
		return false, err
	}
	if err := procCreateMutexW.Find(); err != nil {
		return false, fail("Einzelinstanz-Prüfung", err)
	}
	r1, _, e := syscall.SyscallN(procCreateMutexW.Addr(), 0, 0, uintptr(unsafe.Pointer(np)))
	runtime.KeepAlive(np)
	if r1 == 0 {
		return false, fail("Einzelinstanz-Prüfung (CreateMutex)", e)
	}
	if e == errorAlreadyExists {
		_ = syscall.CloseHandle(syscall.Handle(r1))
		return false, nil
	}
	w.mu.Lock()
	w.mutex = syscall.Handle(r1) // intentionally never closed
	w.mu.Unlock()
	return true, nil
}

// killTree beendet einen Prozess samt Kindprozessen (cmd.exe startet z. B. python.exe).
func killTree(c *exec.Cmd) {
	if c.Process == nil {
		return
	}
	k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid))
	k.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if k.Run() != nil {
		_ = c.Process.Kill()
	}
}
