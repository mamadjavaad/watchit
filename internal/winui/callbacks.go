//go:build windows || darwin

package winui

import "C"

var activeHandler Handler

//export goOnRender
func goOnRender(width, height C.int, dpiScale C.float) {
	if activeHandler != nil {
		activeHandler.OnRender(int(width), int(height), float32(dpiScale))
	}
}

//export goOnMouseMove
func goOnMouseMove(x, y C.float) {
	if activeHandler != nil {
		activeHandler.OnMouseMove(float32(x), float32(y))
	}
}

//export goOnMouseButton
func goOnMouseButton(button, down C.int, x, y C.float) {
	if activeHandler != nil {
		activeHandler.OnMouseButton(int(button), down != 0, float32(x), float32(y))
	}
}

//export goOnMouseWheel
func goOnMouseWheel(delta, x, y C.float, shift C.int) {
	if activeHandler != nil {
		activeHandler.OnMouseWheel(float32(delta), float32(x), float32(y), shift != 0)
	}
}

//export goOnKeyDown
func goOnKeyDown(vk, ctrl, shift, alt C.int) {
	if activeHandler != nil {
		activeHandler.OnKeyDown(int(vk), ctrl != 0, shift != 0, alt != 0)
	}
}

//export goOnChar
func goOnChar(runeVal C.uint) {
	if activeHandler != nil {
		activeHandler.OnChar(rune(runeVal))
	}
}

//export goOnResize
func goOnResize(width, height C.int, dpiScale C.float) {
	if activeHandler != nil {
		activeHandler.OnResize(int(width), int(height), float32(dpiScale))
	}
}

//export goOnClose
func goOnClose() {
	if activeHandler != nil {
		activeHandler.OnClose()
	}
}
