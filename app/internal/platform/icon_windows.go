// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	procPrivateExtractIconsW = modUser32.NewProc("PrivateExtractIconsW")
	procDrawIconEx           = modUser32.NewProc("DrawIconEx")
	procCreateCompatibleDC   = modGdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection     = modGdi32.NewProc("CreateDIBSection")
	procSelectObject         = modGdi32.NewProc("SelectObject")
	procDeleteDC             = modGdi32.NewProc("DeleteDC")
	procGetObjectW           = modGdi32.NewProc("GetObjectW")
	procGetDIBits            = modGdi32.NewProc("GetDIBits")
	procSHCreateItemFromPN   = modShell32.NewProc("SHCreateItemFromParsingName")
)

// IID_IShellItemImageFactory {BCC18B79-BA16-442F-80C4-8A59C30C463B}
var iidShellItemImageFactory = [16]byte{0x79, 0x8B, 0xC1, 0xBC, 0x16, 0xBA, 0x2F, 0x44, 0x80, 0xC4, 0x8A, 0x59, 0xC3, 0x0C, 0x46, 0x3B}

type bitmapObj struct {
	Type, Width, Height, WidthBytes int32
	Planes, BitsPixel               uint16
	Bits                            uintptr
}

// shellIcon holt das Symbol über die Shell (IShellItemImageFactory). Das klappt auch für
// Store-Apps (shell:AppsFolder\…) und Verknüpfungen. Läuft auf einem eigenen COM-Thread.
func shellIcon(src string, sz int) (*image.NRGBA, error) {
	type res struct {
		img *image.NRGBA
		err error
	}
	ch := make(chan res, 1)
	go func() {
		runtime.LockOSThread() // Thread endet mit der Goroutine, COM-Zustand verfällt
		hr, _ := call(procCoInitializeEx, 0, coinitApartment|coinitDisableOle1DDE)
		if int32(hr) >= 0 {
			defer func() { _, _ = call(procCoUninitialize) }()
		}
		img, err := shellIconCOM(src, sz)
		ch <- res{img, err}
	}()
	select {
	case r := <-ch:
		return r.img, r.err
	case <-time.After(5 * time.Second):
		return nil, errors.New("Symbol: Zeitüberschreitung")
	}
}

func shellIconCOM(src string, sz int) (*image.NRGBA, error) {
	p, err := syscall.UTF16PtrFromString(src)
	if err != nil {
		return nil, err
	}
	var f unsafe.Pointer
	hr, _ := call(procSHCreateItemFromPN, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&iidShellItemImageFactory)), uintptr(unsafe.Pointer(&f)))
	runtime.KeepAlive(p)
	if int32(hr) < 0 || f == nil {
		return nil, hresultErr("Symbol (SHCreateItemFromParsingName)", hr)
	}
	fac := comObj{f}
	defer fac.release()
	var hbm uintptr
	// GetImage(SIZE, SIIGBF_BIGGERSIZEOK|SIIGBF_ICONONLY, HBITMAP*): SIZE als 8 Byte im Register
	if hr := fac.invoke(3, uintptr(sz)|uintptr(sz)<<32, 0x1|0x4, uintptr(unsafe.Pointer(&hbm))); int32(hr) < 0 || hbm == 0 {
		return nil, hresultErr("Symbol (GetImage)", hr)
	}
	defer call(procDeleteObject, hbm)
	var bm bitmapObj
	if r, _ := call(procGetObjectW, hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 || bm.Width <= 0 || bm.Width > 256 {
		return nil, errors.New("Symbol: Bitmap nicht lesbar")
	}
	w, h := int(bm.Width), int(bm.Height)
	if h < 0 {
		h = -h
	}
	if h == 0 || h > 256 {
		return nil, errors.New("Symbol: Bitmap nicht lesbar")
	}
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, Bits: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	buf := make([]byte, w*h*4+64) // + Platz für Farbmasken hinter dem Header
	dc, _ := call(procCreateCompatibleDC, 0)
	if dc == 0 {
		return nil, errors.New("CreateCompatibleDC fehlgeschlagen")
	}
	defer call(procDeleteDC, dc)
	type bmi struct {
		H     bitmapInfoHeader
		Masks [4]uint32
	}
	info := bmi{H: bi}
	if r, _ := call(procGetDIBits, dc, hbm, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&info)), 0); r == 0 {
		return nil, errors.New("Symbol: GetDIBits fehlgeschlagen")
	}
	return toNRGBA(buf[:w*h*4], w, h), nil
}

// toNRGBA wandelt BGRA (vormultipliziert oder ohne Alpha) in ein Bild.
func toNRGBA(raw []byte, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	hasAlpha := false
	for i := 0; i < w*h; i++ {
		if raw[i*4+3] != 0 {
			hasAlpha = true
			break
		}
	}
	for i := 0; i < w*h; i++ {
		b, g, r, a := raw[i*4], raw[i*4+1], raw[i*4+2], raw[i*4+3]
		if !hasAlpha {
			a = 255
		} else if a > 0 && a < 255 {
			r, g, b = clamp8(int(r)*255/int(a)), clamp8(int(g)*255/int(a)), clamp8(int(b)*255/int(a))
		}
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = r, g, b, a
	}
	return img
}

func clamp8(v int) uint8 {
	if v > 255 {
		return 255
	}
	return uint8(v)
}

type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	SizeImage     uint32
	XPPM, YPPM    int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// IconPNG liefert das Programmsymbol (32×32) einer EXE, DLL oder ICO als PNG.
// src darf Umgebungsvariablen enthalten; index ist der Symbolindex (z. B. aus „datei.dll,3“).
func (w *winPlatform) IconPNG(src string, index int) ([]byte, error) {
	if indexByte(src, '%') >= 0 {
		src = os.ExpandEnv(expandWin(src))
	}
	if src == "" {
		return nil, errors.New("keine Symbolquelle")
	}
	const sz = 32
	if index == 0 {
		if img, err := shellIcon(src, sz); err == nil {
			return encodePNG(img)
		}
	}
	p, err := syscall.UTF16PtrFromString(src)
	if err != nil {
		return nil, err
	}
	var hicon uintptr
	var id uint32
	n, _ := call(procPrivateExtractIconsW, uintptr(unsafe.Pointer(p)), uintptr(index), sz, sz, uintptr(unsafe.Pointer(&hicon)), uintptr(unsafe.Pointer(&id)), 1, 0)
	if n == 0 || n == 0xFFFFFFFF || hicon == 0 {
		return nil, errors.New("kein Symbol gefunden")
	}
	defer call(procDestroyIcon, hicon)
	dc, _ := call(procCreateCompatibleDC, 0)
	if dc == 0 {
		return nil, errors.New("CreateCompatibleDC fehlgeschlagen")
	}
	defer call(procDeleteDC, dc)
	bi := bitmapInfoHeader{Width: sz, Height: -sz, Planes: 1, Bits: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _ := call(procCreateDIBSection, dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil, errors.New("CreateDIBSection fehlgeschlagen")
	}
	defer call(procDeleteObject, bmp)
	old, _ := call(procSelectObject, dc, bmp)
	if r, _ := call(procDrawIconEx, dc, 0, 0, hicon, sz, sz, 0, 0, 3 /* DI_NORMAL */); r == 0 {
		call(procSelectObject, dc, old)
		return nil, errors.New("DrawIconEx fehlgeschlagen")
	}
	call(procSelectObject, dc, old)
	img := toNRGBA(unsafe.Slice((*byte)(bits), sz*sz*4), sz, sz)
	return encodePNG(img)
}

func encodePNG(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// expandWin wandelt %VAR% in ${VAR} für os.ExpandEnv.
func expandWin(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '%' {
			if j := indexByte(s[i+1:], '%'); j > 0 {
				b = append(b, "${"+s[i+1:i+1+j]+"}"...)
				i += j + 1
				continue
			}
		}
		b = append(b, s[i])
	}
	return string(b)
}

func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}
