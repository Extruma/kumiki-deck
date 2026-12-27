// Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.

//go:build windows

package platform

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"syscall"
	"unsafe"
)

var (
	procPrivateExtractIconsW = modUser32.NewProc("PrivateExtractIconsW")
	procDrawIconEx           = modUser32.NewProc("DrawIconEx")
	procCreateCompatibleDC   = modGdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection     = modGdi32.NewProc("CreateDIBSection")
	procSelectObject         = modGdi32.NewProc("SelectObject")
	procDeleteDC             = modGdi32.NewProc("DeleteDC")
)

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
	raw := unsafe.Slice((*byte)(bits), sz*sz*4)
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	hasAlpha := false
	for i := 0; i < sz*sz; i++ {
		if raw[i*4+3] != 0 {
			hasAlpha = true
			break
		}
	}
	for i := 0; i < sz*sz; i++ {
		b, g, r, a := raw[i*4], raw[i*4+1], raw[i*4+2], raw[i*4+3]
		if !hasAlpha { // alte Symbole ohne Alphakanal
			a = 255
		} else if a > 0 && a < 255 { // vormultipliziert → gerade Farben
			r, g, b = uint8(int(r)*255/int(a)), uint8(int(g)*255/int(a)), uint8(int(b)*255/int(a))
		}
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = r, g, b, a
	}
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
