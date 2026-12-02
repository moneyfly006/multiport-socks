//go:build windows

package main

import (
	"context"
	_ "embed"
	"sync"

	"github.com/getlantern/systray"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed assets/icons/tray-icon.ico
var windowsTrayIcon []byte

type windowsTray struct {
	once   sync.Once
	app    *App
	toggle *systray.MenuItem
}

func newTrayController() trayController { return &windowsTray{} }

func (t *windowsTray) Start(a *App) {
	t.app = a
	t.once.Do(func() {
		go systray.Run(func() {
			systray.SetIcon(windowsTrayIcon)
			systray.SetTitle("MultiPort SOCKS")
			systray.SetTooltip("MultiPort SOCKS - 每个节点一个固定端口")
			show := systray.AddMenuItem("显示 MultiPort SOCKS", "打开主窗口")
			systray.AddSeparator()
			t.toggle = systray.AddMenuItem("启动代理", "启动或停止全部本地端口")
			systray.AddSeparator()
			quit := systray.AddMenuItem("退出", "停止代理并退出应用")
			t.Update(a.GetState().Running)
			go func() {
				for {
					select {
					case <-show.ClickedCh:
						wailsruntime.WindowShow(a.ctx)
						wailsruntime.WindowUnminimise(a.ctx)
					case <-t.toggle.ClickedCh:
						if a.GetState().Running {
							_ = a.Stop()
						} else {
							_ = a.Start()
						}
					case <-quit.ClickedCh:
						requestQuit(a)
						return
					}
				}
			}()
		}, func() {})
	})
}

func (t *windowsTray) Update(running bool) {
	if t.toggle == nil {
		return
	}
	if running {
		t.toggle.SetTitle("停止代理")
	} else {
		t.toggle.SetTitle("启动代理")
	}
}

func (t *windowsTray) Stop() { systray.Quit() }

func trayHideWindow(ctx context.Context) { wailsruntime.WindowHide(ctx) }
func trayQuit(ctx context.Context)       { wailsruntime.Quit(ctx) }
