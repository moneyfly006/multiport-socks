//go:build darwin

package main

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
void mps_tray_start(void *data, int length);
void mps_tray_update(int running);
void mps_tray_stop(void);
*/
import "C"

import (
	"context"
	_ "embed"
	"unsafe"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed assets/icons/tray-icon-template.png
var darwinTrayIcon []byte

var darwinTrayApp *App

type darwinTray struct{}

func newTrayController() trayController { return &darwinTray{} }

func (t *darwinTray) Start(a *App) {
	darwinTrayApp = a
	if len(darwinTrayIcon) == 0 {
		return
	}
	C.mps_tray_start(unsafe.Pointer(&darwinTrayIcon[0]), C.int(len(darwinTrayIcon)))
	t.Update(a.GetState().Running)
}

func (t *darwinTray) Update(running bool) {
	v := 0
	if running {
		v = 1
	}
	C.mps_tray_update(C.int(v))
}

func (t *darwinTray) Stop() { C.mps_tray_stop() }

func trayHideWindow(ctx context.Context) { wailsruntime.WindowHide(ctx) }
func trayQuit(ctx context.Context)       { wailsruntime.Quit(ctx) }

//export mpsTrayShow
func mpsTrayShow() {
	if darwinTrayApp == nil {
		return
	}
	wailsruntime.WindowShow(darwinTrayApp.ctx)
	wailsruntime.WindowUnminimise(darwinTrayApp.ctx)
}

//export mpsTrayToggle
func mpsTrayToggle() {
	if darwinTrayApp == nil {
		return
	}
	if darwinTrayApp.GetState().Running {
		_ = darwinTrayApp.Stop()
	} else {
		_ = darwinTrayApp.Start()
	}
}

//export mpsTrayQuit
func mpsTrayQuit() {
	if darwinTrayApp != nil {
		requestQuit(darwinTrayApp)
	}
}
