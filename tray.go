package main

import (
	"context"
	"sync/atomic"
)

// trayController 由平台文件实现系统托盘；主业务只依赖这组小接口。
type trayController interface {
	Start(*App)
	Update(running bool)
	Stop()
}

var quitting atomic.Bool

func (a *App) BeforeClose(ctx context.Context) bool {
	if quitting.Load() {
		return false
	}
	if !a.core.State().Settings.MinimizeToTray {
		return false
	}
	// 普通关闭窗口时保留后台代理，并隐藏到系统托盘。
	trayHideWindow(ctx)
	return true
}

func requestQuit(a *App) {
	if !quitting.CompareAndSwap(false, true) {
		return
	}
	trayQuit(a.ctx)
}
