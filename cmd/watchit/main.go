//go:build windows || darwin

package main

import (
	"os"
	"runtime"
	"watchit/internal/app"
)

func main() {
	runtime.LockOSThread()
	a := app.NewApp()
	os.Exit(a.Run())
}
