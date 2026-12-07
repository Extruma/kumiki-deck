// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"errors"
	"math"
	"strings"
	"unsafe"
)

// GUIDs (Windows SDK, audiopolicy.h / audioclient.h):
//
//	IID_IAudioSessionManager2  {77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}
//	IID_IAudioSessionControl2  {BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D}
//	IID_ISimpleAudioVolume     {87CE5498-68D6-44E5-9215-6F7C14E3AD6E}
var (
	iidIAudioSessionManager2 = guid{0x77AA99A0, 0x1BD6, 0x484F, [8]byte{0x8B, 0xC7, 0x2C, 0x65, 0x4C, 0x9A, 0x9B, 0x6F}}
	iidIAudioSessionControl2 = guid{0xBFB7FF88, 0x7239, 0x4FC9, [8]byte{0x8F, 0xA2, 0x07, 0xC9, 0x50, 0xBE, 0x9C, 0x6D}}
	iidISimpleAudioVolume    = guid{0x87CE5498, 0x68D6, 0x44E5, [8]byte{0x92, 0x15, 0x6F, 0x7C, 0x14, 0xE3, 0xAD, 0x6E}}
)

const (
	eRender          = 0
	vtQueryInterface = 0
	// IAudioEndpointVolume: SetMasterVolumeLevelScalar=7, GetMasterVolumeLevelScalar=9
	vtVolSetScalar = 7
	vtVolGetScalar = 9
	// IAudioSessionManager2: GetSessionEnumerator=5
	vtMgrGetSessionEnumerator = 5
	// IAudioSessionEnumerator: GetCount=3, GetSession=4
	vtEnumGetCount   = 3
	vtEnumGetSession = 4
	// IAudioSessionControl2: GetProcessId=14
	vtCtlGetProcessID = 14
	// ISimpleAudioVolume: SetMasterVolume=3, GetMasterVolume=4, SetMute=5, GetMute=6
	vtSimpleSet     = 3
	vtSimpleGet     = 4
	vtSimpleSetMute = 5
	vtSimpleGetMute = 6
)

// withRenderDevice liefert das Standard-Wiedergabegerät (IMMDevice) im COM-Thread.
func withRenderDevice(fn func(dev comObj) error) error {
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
		hr = enum.invoke(vtEnumGetDefaultAudioEndpoint, eRender, eConsole, uintptr(unsafe.Pointer(devPtr)))
		if uint32(hr) == hresultNotFound {
			return errors.New("kein Standard-Wiedergabegerät gefunden")
		}
		if err := hresultErr("Standard-Wiedergabegerät ermitteln", hr); err != nil {
			return err
		}
		dev := comObj{*devPtr}
		defer dev.release()
		return fn(dev)
	})
}

func activate(dev comObj, iid *guid, what string) (comObj, error) {
	p := new(unsafe.Pointer)
	hr := dev.invoke(vtDeviceActivate, uintptr(unsafe.Pointer(iid)), clsctxAll, 0, uintptr(unsafe.Pointer(p)))
	if err := hresultErr(what, hr); err != nil {
		return comObj{}, err
	}
	return comObj{*p}, nil
}

// appVolumes ruft fn für jede Audiositzung des Programms exe auf (ISimpleAudioVolume).
func appVolumes(dev comObj, exe string, fn func(v comObj) error) (int, error) {
	mgr, err := activate(dev, &iidIAudioSessionManager2, "Audiositzungen öffnen")
	if err != nil {
		return 0, err
	}
	defer mgr.release()
	ep := new(unsafe.Pointer)
	if err := hresultErr("Audiositzungen auflisten", mgr.invoke(vtMgrGetSessionEnumerator, uintptr(unsafe.Pointer(ep)))); err != nil {
		return 0, err
	}
	en := comObj{*ep}
	defer en.release()
	var n int32
	en.invoke(vtEnumGetCount, uintptr(unsafe.Pointer(&n)))
	found := 0
	for i := int32(0); i < n; i++ {
		cp := new(unsafe.Pointer)
		if int32(en.invoke(vtEnumGetSession, uintptr(i), uintptr(unsafe.Pointer(cp)))) < 0 {
			continue
		}
		ctl := comObj{*cp}
		c2p := new(unsafe.Pointer)
		ok := int32(ctl.invoke(vtQueryInterface, uintptr(unsafe.Pointer(&iidIAudioSessionControl2)), uintptr(unsafe.Pointer(c2p)))) >= 0
		var pid uint32
		if ok {
			c2 := comObj{*c2p}
			c2.invoke(vtCtlGetProcessID, uintptr(unsafe.Pointer(&pid)))
			c2.release()
		}
		if pid != 0 && strings.EqualFold(processName(pid), exe) {
			vp := new(unsafe.Pointer)
			if int32(ctl.invoke(vtQueryInterface, uintptr(unsafe.Pointer(&iidISimpleAudioVolume)), uintptr(unsafe.Pointer(vp)))) >= 0 {
				v := comObj{*vp}
				err = fn(v)
				v.release()
				found++
			}
		}
		ctl.release()
		if err != nil {
			return found, err
		}
	}
	return found, nil
}

func exeName(app string) string {
	app = strings.TrimSpace(app)
	if i := strings.LastIndexAny(app, `\/`); i >= 0 {
		app = app[i+1:]
	}
	if app != "" && !strings.HasSuffix(strings.ToLower(app), ".exe") {
		app += ".exe"
	}
	return app
}

func pct(f float32) int { return int(math.Round(float64(f) * 100)) }

func clampVol(v int) float32 { return float32(max(0, min(100, v))) / 100 }

// Volume liefert die Gesamt- oder Programmlautstärke in Prozent (-1 = Programm spielt nichts).
func (w *winPlatform) Volume(app string) (int, error) {
	out := -1
	err := withRenderDevice(func(dev comObj) error {
		if exe := exeName(app); exe != "" {
			_, err := appVolumes(dev, exe, func(v comObj) error {
				var f float32
				if int32(v.invoke(vtSimpleGet, uintptr(unsafe.Pointer(&f)))) >= 0 && pct(f) > out {
					out = pct(f)
				}
				return nil
			})
			return err
		}
		vol, err := activate(dev, &iidIAudioEndpointVolume, "Lautstärkeregler aktivieren")
		if err != nil {
			return err
		}
		defer vol.release()
		var f float32
		if err := hresultErr("Lautstärke lesen", vol.invoke(vtVolGetScalar, uintptr(unsafe.Pointer(&f)))); err != nil {
			return err
		}
		out = pct(f)
		return nil
	})
	return out, err
}

// SetVolume ändert Gesamt- oder Programmlautstärke (set/up/down um value %, mute = umschalten).
func (w *winPlatform) SetVolume(app, do string, value int) error {
	next := func(cur int) int {
		switch do {
		case "up":
			return cur + value
		case "down":
			return cur - value
		}
		return value
	}
	return withRenderDevice(func(dev comObj) error {
		if exe := exeName(app); exe != "" {
			n, err := appVolumes(dev, exe, func(v comObj) error {
				if do == "mute" {
					var m int32
					v.invoke(vtSimpleGetMute, uintptr(unsafe.Pointer(&m)))
					return hresultErr("Programm stumm schalten", v.invoke(vtSimpleSetMute, uintptr(b2u(m == 0)), 0))
				}
				var f float32
				v.invoke(vtSimpleGet, uintptr(unsafe.Pointer(&f)))
				return hresultErr("Programmlautstärke setzen", v.invoke(vtSimpleSet, uintptr(math.Float32bits(clampVol(next(pct(f))))), 0))
			})
			if err == nil && n == 0 {
				return errors.New(exe + " spielt gerade keinen Ton ab")
			}
			return err
		}
		vol, err := activate(dev, &iidIAudioEndpointVolume, "Lautstärkeregler aktivieren")
		if err != nil {
			return err
		}
		defer vol.release()
		if do == "mute" {
			var m int32
			vol.invoke(vtVolGetMute, uintptr(unsafe.Pointer(&m)))
			return hresultErr("Ton stumm schalten", vol.invoke(vtVolSetMute, uintptr(b2u(m == 0)), 0))
		}
		var f float32
		vol.invoke(vtVolGetScalar, uintptr(unsafe.Pointer(&f)))
		return hresultErr("Lautstärke setzen", vol.invoke(vtVolSetScalar, uintptr(math.Float32bits(clampVol(next(pct(f))))), 0))
	})
}

func b2u(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

// audioApps liefert die EXE-Namen aller Audiositzungen des Standard-Wiedergabegeräts.
func audioApps() ([]string, error) {
	var out []string
	err := withRenderDevice(func(dev comObj) error {
		mgr, err := activate(dev, &iidIAudioSessionManager2, "Audiositzungen öffnen")
		if err != nil {
			return err
		}
		defer mgr.release()
		ep := new(unsafe.Pointer)
		if err := hresultErr("Audiositzungen auflisten", mgr.invoke(vtMgrGetSessionEnumerator, uintptr(unsafe.Pointer(ep)))); err != nil {
			return err
		}
		en := comObj{*ep}
		defer en.release()
		var n int32
		en.invoke(vtEnumGetCount, uintptr(unsafe.Pointer(&n)))
		for i := int32(0); i < n; i++ {
			cp := new(unsafe.Pointer)
			if int32(en.invoke(vtEnumGetSession, uintptr(i), uintptr(unsafe.Pointer(cp)))) < 0 {
				continue
			}
			ctl := comObj{*cp}
			c2p := new(unsafe.Pointer)
			if int32(ctl.invoke(vtQueryInterface, uintptr(unsafe.Pointer(&iidIAudioSessionControl2)), uintptr(unsafe.Pointer(c2p)))) >= 0 {
				c2 := comObj{*c2p}
				var pid uint32
				c2.invoke(vtCtlGetProcessID, uintptr(unsafe.Pointer(&pid)))
				c2.release()
				if pid != 0 {
					if name := processName(pid); name != "" {
						out = append(out, name)
					}
				}
			}
			ctl.release()
		}
		return nil
	})
	return out, err
}
