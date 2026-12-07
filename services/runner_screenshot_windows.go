//go:build windows

package services

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	pwRenderFullContent = 0x00000002
	dibRGBColors        = 0
	biRGB               = 0
	bitsPerPixel32      = 32
	opaqueAlpha         = 0xFF
)

var (
	user32                 = syscall.NewLazyDLL("user32.dll")
	gdi32                  = syscall.NewLazyDLL("gdi32.dll")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procGetWindowDC        = user32.NewProc("GetWindowDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procPrintWindow        = user32.NewProc("PrintWindow")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procGetDIBits          = gdi32.NewProc("GetDIBits")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

// captureMainWindowPNG captures the main Clustta window contents as PNG bytes.
func captureMainWindowPNG() ([]byte, error) {
	app := application.Get()
	if app == nil {
		return nil, errors.New("application is not running")
	}

	window, found := app.Window.GetByName("main")
	if !found || window == nil {
		return nil, errors.New("main window is unavailable")
	}

	hwnd := uintptr(window.NativeWindow())
	if hwnd == 0 {
		return nil, errors.New("main window handle is unavailable")
	}

	var rect winRect
	if ok, _, callErr := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return nil, fmt.Errorf("read window bounds: %w", callErr)
	}

	width := int(rect.Right - rect.Left)
	height := int(rect.Bottom - rect.Top)
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid window bounds %dx%d", width, height)
	}

	windowDC, _, callErr := procGetWindowDC.Call(hwnd)
	if windowDC == 0 {
		return nil, fmt.Errorf("acquire window DC: %w", callErr)
	}
	defer procReleaseDC.Call(hwnd, windowDC)

	memDC, _, callErr := procCreateCompatibleDC.Call(windowDC)
	if memDC == 0 {
		return nil, fmt.Errorf("create memory DC: %w", callErr)
	}
	defer procDeleteDC.Call(memDC)

	bitmap, _, callErr := procCreateCompatBitmap.Call(windowDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, fmt.Errorf("create compatible bitmap: %w", callErr)
	}
	defer procDeleteObject.Call(bitmap)

	prevObject, _, _ := procSelectObject.Call(memDC, bitmap)
	defer procSelectObject.Call(memDC, prevObject)

	if ok, _, callErr := procPrintWindow.Call(hwnd, memDC, pwRenderFullContent); ok == 0 {
		return nil, fmt.Errorf("print window contents: %w", callErr)
	}

	header := bitmapInfoHeader{
		BiSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		BiWidth:       int32(width),
		BiHeight:      -int32(height),
		BiPlanes:      1,
		BiBitCount:    bitsPerPixel32,
		BiCompression: biRGB,
	}

	pixels := make([]byte, width*height*4)
	lines, _, callErr := procGetDIBits.Call(
		memDC,
		bitmap,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(unsafe.Pointer(&header)),
		dibRGBColors,
	)
	if lines == 0 {
		return nil, fmt.Errorf("read captured pixels: %w", callErr)
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(pixels); i += 4 {
		img.Pix[i] = pixels[i+2]
		img.Pix[i+1] = pixels[i+1]
		img.Pix[i+2] = pixels[i]
		img.Pix[i+3] = opaqueAlpha
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode screenshot PNG: %w", err)
	}
	return buf.Bytes(), nil
}
