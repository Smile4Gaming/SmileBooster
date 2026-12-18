//go:build windows

package winsys

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"unsafe"

	"gamebooster/internal/w32"
)

var (
	procPrivateExtractIcons = w32.User32.NewProc("PrivateExtractIconsW")
	procGetIconInfo         = w32.User32.NewProc("GetIconInfo")
	procDestroyIcon         = w32.User32.NewProc("DestroyIcon")
	procGetDIBits           = w32.Gdi32.NewProc("GetDIBits")
	procGetObjectW          = w32.Gdi32.NewProc("GetObjectW")
	procCreateCompatibleDC  = w32.Gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC            = w32.Gdi32.NewProc("DeleteDC")
	procDeleteObject        = w32.Gdi32.NewProc("DeleteObject")
)

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type bitmap struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

// bits reads a bitmap as top-down 32-bit BGRA rows.
func bits(dc, hbm uintptr, w, h int) []byte {
	bi := bitmapInfoHeader{biSize: uint32(unsafe.Sizeof(bitmapInfoHeader{})), biWidth: int32(w), biHeight: -int32(h), biPlanes: 1, biBitCount: 32}
	buf := make([]byte, w*h*4)
	r, _, _ := procGetDIBits.Call(dc, hbm, 0, uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0)
	if r == 0 {
		return nil
	}
	return buf
}

// IconPNG is the program's own icon as a PNG, at about size pixels (Windows
// picks the closest size the file has).
func IconPNG(exe string, size int) ([]byte, error) {
	var hicon uintptr
	r, _, _ := procPrivateExtractIcons.Call(w32.StrPtr(exe), 0, uintptr(size), uintptr(size),
		uintptr(unsafe.Pointer(&hicon)), 0, 1, 0)
	if r == 0 || r == 0xFFFFFFFF || hicon == 0 {
		return nil, errors.New("no icon")
	}
	defer procDestroyIcon.Call(hicon)
	var ii iconInfo
	if ok, _, _ := procGetIconInfo.Call(hicon, uintptr(unsafe.Pointer(&ii))); ok == 0 {
		return nil, errors.New("no icon info")
	}
	if ii.hbmColor != 0 {
		defer procDeleteObject.Call(ii.hbmColor)
	}
	if ii.hbmMask != 0 {
		defer procDeleteObject.Call(ii.hbmMask)
	}
	if ii.hbmColor == 0 {
		return nil, errors.New("black and white icon")
	}
	var bm bitmap
	procGetObjectW.Call(ii.hbmColor, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
	w, h := int(bm.bmWidth), int(bm.bmHeight)
	if w <= 0 || h <= 0 || w > 1024 || h > 1024 {
		return nil, errors.New("odd icon size")
	}
	dc, _, _ := procCreateCompatibleDC.Call(0)
	defer procDeleteDC.Call(dc)
	px := bits(dc, ii.hbmColor, w, h)
	if px == nil {
		return nil, errors.New("icon unreadable")
	}
	hasAlpha := false
	for i := 3; i < len(px); i += 4 {
		if px[i] != 0 {
			hasAlpha = true
			break
		}
	}
	var mask []byte
	if !hasAlpha && ii.hbmMask != 0 {
		mask = bits(dc, ii.hbmMask, w, h) // white = see-through, for icons without alpha
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			a := px[i+3]
			if !hasAlpha {
				a = 255
				if mask != nil && mask[i] != 0 {
					a = 0
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{R: px[i+2], G: px[i+1], B: px[i], A: a})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
