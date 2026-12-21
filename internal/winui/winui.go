//go:build windows || darwin

package winui

/*
#cgo windows CXXFLAGS: -std=c++17 -O2 -DUNICODE -D_UNICODE
#cgo windows LDFLAGS: -static -static-libgcc -static-libstdc++ -ld2d1 -ldwrite -ldwmapi -lwindowscodecs -lole32 -lwinmm -lgdi32 -luser32 -luuid
#cgo darwin CXXFLAGS: -x objective-c++ -std=c++17 -O2 -fobjc-arc
#cgo darwin LDFLAGS: -lobjc -framework Cocoa -framework QuartzCore -framework CoreGraphics -framework CoreText -framework ImageIO -framework Foundation
#include <stdlib.h>
#include "renderer.h"
*/
import "C"
import (
	"hash/fnv"
	"unsafe"
)

// Common Windows Virtual-Key constants.
const (
	VKBack   = 0x08
	VKTab    = 0x09
	VKReturn = 0x0D
	VKEscape = 0x1B
	VKSpace  = 0x20
	VKPrior  = 0x21
	VKNext   = 0x22
	VKEnd    = 0x23
	VKHome   = 0x24
	VKLeft   = 0x25
	VKUp     = 0x26
	VKRight  = 0x27
	VKDown   = 0x28
	VKDelete = 0x2E
	VKF5     = 0x74
	VKF11    = 0x7A
)

// Text alignment constants.
const (
	AlignLeading  = 0
	AlignCenter   = 1
	AlignTrailing = 2

	VAlignTop    = 0
	VAlignCenter = 1
	VAlignBottom = 2
)

// Vector icon constants rendered directly by Direct2D geometry.
const (
	IconPlay           = 0
	IconPause          = 1
	IconVolume         = 2
	IconVolumeMute     = 3
	IconTracks         = 4
	IconFullscreen     = 5
	IconExitFullscreen = 6
	IconClose          = 7
	IconSearch         = 8
	IconBack           = 9
	IconChevronLeft    = 10
	IconChevronRight   = 11
	IconChevronDown    = 12
	IconRefresh        = 13
	IconSliders        = 14
	IconSkipBack       = 15
	IconSkipFwd        = 16
	IconCopy           = 17
	IconCheck          = 18
	IconGear           = 19
)

// Color represents normalized RGBA [0..1].
type Color struct {
	R, G, B, A float32
}

// RGBA builds a Color from 0..255 RGB and 0..1 Alpha.
func RGBA(r, g, b uint8, a float32) Color {
	return Color{
		R: float32(r) / 255.0,
		G: float32(g) / 255.0,
		B: float32(b) / 255.0,
		A: a,
	}
}

// WithAlpha returns a copy with updated alpha.
func (c Color) WithAlpha(a float32) Color {
	c.A = a
	return c
}

// Rect represents a 2D UI rectangle in pixels.
type Rect struct {
	X, Y, W, H float32
}

// Contains reports whether (px, py) lies inside the rectangle.
func (r Rect) Contains(px, py float32) bool {
	return px >= r.X && px <= r.X+r.W && py >= r.Y && py <= r.Y+r.H
}

// Handler receives window and rendering events on the Win32 UI thread.
type Handler interface {
	OnRender(width, height int, dpiScale float32)
	OnMouseMove(x, y float32)
	OnMouseButton(button int, down bool, x, y float32)
	OnMouseWheel(delta, x, y float32, shift bool)
	OnKeyDown(vk int, ctrl, shift, alt bool)
	OnChar(r rune)
	OnResize(width, height int, dpiScale float32)
	OnClose()
}

// Run creates the native Win32/Direct2D window and runs the message loop until closed.
func Run(title string, width, height int, h Handler) int {
	activeHandler = h
	if paths := preparePersianFonts(); len(paths) > 0 {
		cPaths := make([]*C.char, len(paths))
		for i, p := range paths {
			cPaths[i] = C.CString(p)
		}
		C.wi_load_persian_fonts(&cPaths[0], C.int(len(cPaths)))
		for _, cp := range cPaths {
			C.free(unsafe.Pointer(cp))
		}
	}
	ctitle := C.CString(title)
	defer C.free(unsafe.Pointer(ctitle))
	return int(C.wi_init_and_run(ctitle, C.int(width), C.int(height)))
}

// RequestRedraw schedules an immediate repaint on the UI thread.
func RequestRedraw() {
	C.wi_request_redraw()
}

// PostWake safely wakes the UI thread from any background goroutine.
func PostWake() {
	C.wi_post_wake()
}

// SetAnimTimer enables or disables the 60fps animation timer.
func SetAnimTimer(enable bool) {
	if enable {
		C.wi_set_anim_timer(1)
	} else {
		C.wi_set_anim_timer(0)
	}
}

// ToggleFullscreen toggles borderless fullscreen mode.
func ToggleFullscreen() {
	C.wi_toggle_fullscreen()
}

// IsFullscreen reports whether the window is currently fullscreen.
func IsFullscreen() bool {
	return C.wi_is_fullscreen() != 0
}

// SetCursorHand toggles between pointer arrow and hand cursor.
func SetCursorHand(hand bool) {
	if hand {
		C.wi_set_cursor_hand(1)
	} else {
		C.wi_set_cursor_hand(0)
	}
}

// SetCursorHidden hides or shows the OS mouse cursor inside the window client area.
func SetCursorHidden(hidden bool) {
	if hidden {
		C.wi_set_cursor_hidden(1)
	} else {
		C.wi_set_cursor_hidden(0)
	}
}

// Quit closes the window cleanly.
func Quit() {
	C.wi_quit()
}

// GetClipboard returns current clipboard UTF-8 text.
func GetClipboard() string {
	cs := C.wi_get_clipboard()
	if cs == nil {
		return ""
	}
	defer C.wi_free(unsafe.Pointer(cs))
	return C.GoString(cs)
}

// SetClipboard copies UTF-8 text to the Windows clipboard.
func SetClipboard(text string) {
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	C.wi_set_clipboard(cs)
}

// Drawing primitives

func Clear(c Color) {
	C.wi_clear(C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A))
}

func FillRect(r Rect, c Color) {
	C.wi_fill_rect(C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A))
}

func FillRoundedRect(r Rect, radius float32, c Color) {
	C.wi_fill_rounded_rect(C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius), C.float(radius), C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A))
}

func StrokeRoundedRect(r Rect, radius, strokeW float32, c Color) {
	C.wi_stroke_rounded_rect(C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius), C.float(radius), C.float(strokeW), C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A))
}

func FillLinearGradRect(r Rect, radius float32, vertical bool, c0, c1 Color) {
	v := 0
	if vertical {
		v = 1
	}
	C.wi_fill_linear_grad_rect(
		C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius),
		C.int(v),
		C.float(c0.R), C.float(c0.G), C.float(c0.B), C.float(c0.A),
		C.float(c1.R), C.float(c1.G), C.float(c1.B), C.float(c1.A),
	)
}

func FillDiagGradRect(r Rect, radius float32, c0, c1 Color) {
	C.wi_fill_diag_grad_rect(
		C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius),
		C.float(c0.R), C.float(c0.G), C.float(c0.B), C.float(c0.A),
		C.float(c1.R), C.float(c1.G), C.float(c1.B), C.float(c1.A),
	)
}

func FillAngleGradRect(r Rect, radius, angleDeg, stop1Pos float32, c0, c1 Color) {
	C.wi_fill_angle_grad_rect(
		C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius),
		C.float(angleDeg), C.float(stop1Pos),
		C.float(c0.R), C.float(c0.G), C.float(c0.B), C.float(c0.A),
		C.float(c1.R), C.float(c1.G), C.float(c1.B), C.float(c1.A),
	)
}

func FillGrad4Rect(r Rect, radius float32, vertical bool, p1, p2 float32, c0, c1, c2, c3 Color) {
	v := 0
	if vertical {
		v = 1
	}
	C.wi_fill_grad4_rect(
		C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius),
		C.int(v), C.float(p1), C.float(p2),
		C.float(c0.R), C.float(c0.G), C.float(c0.B), C.float(c0.A),
		C.float(c1.R), C.float(c1.G), C.float(c1.B), C.float(c1.A),
		C.float(c2.R), C.float(c2.G), C.float(c2.B), C.float(c2.A),
		C.float(c3.R), C.float(c3.G), C.float(c3.B), C.float(c3.A),
	)
}

func FillCircle(cx, cy, radius float32, c Color) {
	C.wi_fill_circle(C.float(cx), C.float(cy), C.float(radius), C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A))
}

func DrawIcon(kind int, cx, cy, size, strokeW float32, c Color) {
	C.wi_draw_vector_icon(C.int(kind), C.float(cx), C.float(cy), C.float(size), C.float(strokeW), C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A))
}

func DrawRadialGlow(cx, cy, rx, ry float32, c Color, innerAlpha float32) {
	C.wi_draw_radial_glow(C.float(cx), C.float(cy), C.float(rx), C.float(ry), C.float(c.R), C.float(c.G), C.float(c.B), C.float(innerAlpha))
}

func DrawSpinner(cx, cy, radius, strokeW, angleRad float32, c Color) {
	C.wi_draw_arc_spinner(C.float(cx), C.float(cy), C.float(radius), C.float(strokeW), C.float(angleRad), C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A))
}

func PushRectClip(r Rect) {
	C.wi_push_rect_clip(C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H))
}

func PopRectClip() {
	C.wi_pop_rect_clip()
}

func PushRoundedClip(r Rect, radius float32) {
	C.wi_push_rounded_clip(C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius))
}

func PopRoundedClip() {
	C.wi_pop_rounded_clip()
}

func DrawText(text string, r Rect, fontSize float32, weight int, c Color, align, vAlign int, wrap, autoRTL bool) {
	if text == "" {
		return
	}
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	wInt, rtlInt := 0, 0
	if wrap {
		wInt = 1
	}
	if autoRTL {
		rtlInt = 1
	}
	C.wi_draw_text(cs, C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H),
		C.float(fontSize), C.int(weight),
		C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A),
		C.int(align), C.int(vAlign), C.int(wInt), C.int(rtlInt))
}

func DrawBrandText(text string, r Rect, fontSize, letterSpacing float32, c Color) {
	if text == "" {
		return
	}
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	C.wi_draw_brand_text(cs, C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H),
		C.float(fontSize), C.float(letterSpacing),
		C.float(c.R), C.float(c.G), C.float(c.B), C.float(c.A))
}

func MeasureTextHeight(text string, maxW, fontSize float32, weight int, autoRTL bool) float32 {
	if text == "" {
		return 0
	}
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	rtlInt := 0
	if autoRTL {
		rtlInt = 1
	}
	return float32(C.wi_measure_text_height(cs, C.float(maxW), C.float(fontSize), C.int(weight), C.int(rtlInt)))
}

func MeasureTextWidth(text string, fontSize float32, weight int) float32 {
	if text == "" {
		return 0
	}
	cs := C.CString(text)
	defer C.free(unsafe.Pointer(cs))
	return float32(C.wi_measure_text_width(cs, C.float(fontSize), C.int(weight)))
}

// ImageID returns a stable 64-bit GPU cache key for a URL.
func ImageID(url string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(url))
	return h.Sum64()
}

func HasImage(id uint64) bool {
	return C.wi_has_image(C.uint64_t(id)) != 0
}

func UploadImage(id uint64, data []byte) bool {
	if len(data) == 0 {
		return false
	}
	return C.wi_upload_image(C.uint64_t(id), unsafe.Pointer(&data[0]), C.int(len(data))) != 0
}

func DrawImage(id uint64, r Rect, radius float32, coverMode bool, opacity float32) {
	cm := 0
	if coverMode {
		cm = 1
	}
	C.wi_draw_image(C.uint64_t(id), C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius), C.int(cm), C.float(opacity))
}

func DrawImageAligned(id uint64, r Rect, radius float32, coverMode bool, alignY, opacity float32) {
	cm := 0
	if coverMode {
		cm = 1
	}
	C.wi_draw_image_aligned(C.uint64_t(id), C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H), C.float(radius), C.int(cm), C.float(alignY), C.float(opacity))
}

func EvictImages(maxCount int) {
	C.wi_evict_images(C.int(maxCount))
}

func UpdateVideoFrame(bgra []byte, w, h int) {
	if len(bgra) < w*h*4 || w <= 0 || h <= 0 {
		return
	}
	C.wi_update_video_frame(unsafe.Pointer(&bgra[0]), C.int(w), C.int(h))
}

func DrawVideoFrame(r Rect) {
	C.wi_draw_video_frame(C.float(r.X), C.float(r.Y), C.float(r.W), C.float(r.H))
}
