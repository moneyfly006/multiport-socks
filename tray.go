package main

import (
	"sync/atomic"
)

// trayController 由平台文件实现系统托盘；主业务只依赖这组小接口。
type trayController interface {
	Start(*App)
	Update(running bool)
	Stop()
}

var quitting atomic.Bool

func requestQuit(a *App) {
	if !quitting.CompareAndSwap(false, true) {
		return
	}
	trayQuit(a.ctx)
}
