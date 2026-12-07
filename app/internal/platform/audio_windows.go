// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// GUIDs (Windows SDK headers, little-endian struct form):
//
//	CLSID_MMDeviceEnumerator  {BCDE0395-E52F-467C-8E3D-C4579291692E}  (mmdeviceapi.h)
//	IID_IMMDeviceEnumerator   {A95664D2-9614-4F35-A746-DE8DB63617E6}  (mmdeviceapi.h)
//	IID_IAudioEndpointVolume  {5CDF2C82-841E-4546-9722-0CF74078229A}  (endpointvolume.h)
type guid struct {
	d1 uint32
	d2 uint16
	d3 uint16
	d4 [8]byte
}

var (
	clsidMMDeviceEnumerator = guid{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = guid{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioEndpointVolume = guid{0x5CDF2C82, 0x841E, 0x4546, [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
)

// vtable slots (counted from IUnknown: QueryInterface=0, AddRef=1, Release=2).
const (
	vtRelease = 2
	// IMMDeviceEnumerator: EnumAudioEndpoints=3, GetDefaultAudioEndpoint=4
	vtEnumGetDefaultAudioEndpoint = 4
	// IMMDevice: Activate=3
	vtDeviceActivate = 3
	// IAudioEndpointVolume: ... GetMasterVolumeLevelScalar=9, ... SetMute=14, GetMute=15
	vtVolSetMute = 14
	vtVolGetMute = 15

	eCapture         = 1 // EDataFlow
	eConsole         = 0 // ERole
	clsctxAll        = 0x17
	coinitApartment  = 0x2
	rpcEChangedMode  = 0x80010106
	hresultNotFound  = 0x80070490 // E_NOTFOUND (HRESULT_FROM_WIN32(ERROR_NOT_FOUND))
	comWorkerTimeout = 10 * time.Second
)

var (
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
)

// comWorker serialises all COM calls on one dedicated, locked OS thread.
type comWorker struct {
	once sync.Once
	jobs chan comJob
	err  error // CoInitializeEx failure, if any
}

type comJob struct {
	fn   func() error
	done chan error
}

var audioWorker comWorker

func (c *comWorker) start() {
	c.jobs = make(chan comJob)
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread() // never unlocked: COM state stays bound to this thread
		hr, _ := call(procCoInitializeEx, 0, coinitApartment)
		if int32(hr) < 0 && uint32(hr) != rpcEChangedMode {
			c.err = hresultErr("COM-Initialisierung (CoInitializeEx)", hr)
		}
		close(ready)
		for j := range c.jobs {
			func() {
				defer func() {
					if r := recover(); r != nil {
						j.done <- fmt.Errorf("interner Fehler bei der Audio-Abfrage: %v", r)
					}
				}()
				if c.err != nil {
					j.done <- c.err
					return
				}
				j.done <- j.fn()
			}()
		}
	}()
	<-ready
}

func (c *comWorker) run(fn func() error) error {
	c.once.Do(c.start)
	job := comJob{fn: fn, done: make(chan error, 1)}
	select {
	case c.jobs <- job:
	case <-time.After(comWorkerTimeout):
		return errors.New("Audio-Dienst antwortet nicht (Zeitüberschreitung)")
	}
	select {
	case err := <-job.done:
		return err
	case <-time.After(comWorkerTimeout):
		return errors.New("Audio-Dienst antwortet nicht (Zeitüberschreitung)")
	}
}

// comObj is a raw COM interface pointer (pointer to a pointer to the vtable).
// It is kept as unsafe.Pointer so go vet's unsafeptr rules are satisfied.
type comObj struct{ p unsafe.Pointer }

// method returns the function address in the given vtable slot.
func (o comObj) method(slot int) uintptr {
	vtbl := *(*unsafe.Pointer)(o.p)
	return *(*uintptr)(unsafe.Add(vtbl, uintptr(slot)*unsafe.Sizeof(uintptr(0))))
}

// invoke calls vtable method `slot` with `this` as first argument (uintptrescapes:
// see call in dll_windows.go).
//
//go:uintptrescapes
func (o comObj) invoke(slot int, args ...uintptr) uintptr {
	all := append([]uintptr{uintptr(o.p)}, args...)
	r1, _, _ := syscall.SyscallN(o.method(slot), all...)
	runtime.KeepAlive(o)
	return r1
}

func (o comObj) release() {
	if o.p != nil {
		o.invoke(vtRelease)
	}
}

// withCaptureVolume runs fn with the IAudioEndpointVolume of the default capture device.
func withCaptureVolume(fn func(vol comObj) error) error {
	return audioWorker.run(func() error {
		enumPtr := new(unsafe.Pointer)
		hr, _ := call(procCoCreateInstance,
			uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)), 0, clsctxAll,
			uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)), uintptr(unsafe.Pointer(enumPtr)))
		if err := hresultErr("Audio-Geräteaufzählung erstellen (CoCreateInstance)", hr); err != nil {
			return err
		}
		enum := comObj{*enumPtr}
		defer enum.release()

		devPtr := new(unsafe.Pointer)
		hr = enum.invoke(vtEnumGetDefaultAudioEndpoint, eCapture, eConsole, uintptr(unsafe.Pointer(devPtr)))
		if uint32(hr) == hresultNotFound {
			return errors.New("kein Standard-Aufnahmegerät (Mikrofon) gefunden")
		}
		if err := hresultErr("Standard-Aufnahmegerät ermitteln (GetDefaultAudioEndpoint)", hr); err != nil {
			return err
		}
		dev := comObj{*devPtr}
		defer dev.release()

		volPtr := new(unsafe.Pointer)
		hr = dev.invoke(vtDeviceActivate, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(volPtr)))
		if err := hresultErr("Lautstärkeregler aktivieren (IMMDevice::Activate)", hr); err != nil {
			return err
		}
		vol := comObj{*volPtr}
		defer vol.release()
		return fn(vol)
	})
}

func (w *winPlatform) MicMuted() (bool, error) {
	var muted bool
	err := withCaptureVolume(func(vol comObj) error {
		b := new(int32)
		hr := vol.invoke(vtVolGetMute, uintptr(unsafe.Pointer(b)))
		if err := hresultErr("Stummschaltung lesen (GetMute)", hr); err != nil {
			return err
		}
		muted = *b != 0
		return nil
	})
	return muted, err
}

func (w *winPlatform) SetMicMuted(muted bool) error {
	return withCaptureVolume(func(vol comObj) error {
		var v uintptr
		if muted {
			v = 1
		}
		// second argument: LPCGUID pguidEventContext = NULL
		hr := vol.invoke(vtVolSetMute, v, 0)
		return hresultErr("Stummschaltung setzen (SetMute)", hr)
	})
}
