// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build cgo

package platform

/*
#cgo LDFLAGS: -framework AppKit -framework ApplicationServices -framework Carbon -framework CoreText
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/cgo"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

type macPlatform struct {
	*otherPlatform
	lock *os.File
}

// AppKit's event loop must run on the process's initial thread.
func init() { runtime.LockOSThread() }

func newPlatform() Platform { return &macPlatform{otherPlatform: newOtherPlatform()} }

func (p *macPlatform) SingleInstance(name string) (bool, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return false, err
	}
	dir = filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if err == syscall.EWOULDBLOCK {
			return false, nil
		}
		return false, err
	}
	p.lock = f // The operating system releases the lock when the process exits.
	return true, nil
}

func (p *macPlatform) RunTray(cb TrayCallbacks) error {
	handle := cgo.NewHandle(cb)
	defer handle.Delete()
	go func() {
		<-p.quit
		C.kd_stop_tray()
	}()
	C.kd_run_tray(C.uintptr_t(handle))
	return nil
}

//export kd_tray_action
func kd_tray_action(handle C.uintptr_t, quit C.int) {
	cb := cgo.Handle(handle).Value().(TrayCallbacks)
	if quit != 0 {
		cb.OnQuit()
	} else {
		go cb.OnOpen()
	}
}

func macString(s *C.char) string {
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}

func (p *macPlatform) Fonts() ([]string, error) {
	fonts := strings.FieldsFunc(macString(C.kd_fonts()), func(r rune) bool { return r == '\n' })
	sort.Strings(fonts)
	return fonts, nil
}

func (p *macPlatform) ForegroundProcess() (string, error) {
	name := macString(C.kd_frontmost())
	if name == "" {
		return "", fmt.Errorf("keine Vordergrund-App gefunden")
	}
	return name, nil
}

func (p *macPlatform) RunningApps() ([]string, []string, error) {
	apps := strings.FieldsFunc(macString(C.kd_running_apps()), func(r rune) bool { return r == '\n' })
	sort.Strings(apps)
	return nil, apps, nil
}

func (p *macPlatform) FocusWindow(app string) (bool, error) {
	name := C.CString(app)
	defer C.free(unsafe.Pointer(name))
	return C.kd_focus(name) != 0, nil
}

func (p *macPlatform) Apps() ([]App, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var apps []App
	for _, dir := range []string{"/Applications", "/System/Applications", "/System/Applications/Utilities", filepath.Join(home, "Applications")} {
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".app") {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			apps = append(apps, App{Name: strings.TrimSuffix(entry.Name(), ".app"), ID: path, Path: path})
		}
	}
	sort.SliceStable(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps, nil
}

func (p *macPlatform) Launch(path, args string) error {
	if strings.HasSuffix(strings.ToLower(path), ".app") {
		path, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		options := []string{"-a", path}
		if arguments := splitArgs(args); len(arguments) > 0 {
			options = append(options, "--args")
			options = append(options, arguments...)
		}
		return exec.Command("/usr/bin/open", options...).Run()
	}
	if strings.TrimSpace(args) == "" && filepath.IsAbs(path) {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.IsDir() || info.Mode().Perm()&0o111 == 0 {
			return exec.Command("/usr/bin/open", path).Run()
		}
	}
	return p.otherPlatform.Launch(path, args)
}
