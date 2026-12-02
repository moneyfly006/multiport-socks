package main

import (
	"embed"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/moneyfly006/multiport-socks/internal/version"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app, err := NewApp()
	if err != nil {
		log.Fatalf("init app: %v", err)
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		<-sigCh
		requestQuit(app)
	}()
	// 关闭窗口的行为由 Wails 的 HideWindowOnClose 决定（启动期开关）：
	//   - true ：点窗口关闭按钮只隐藏应用，端口继续在后台监听；从菜单栏托盘恢复。
	//   - false：点关闭按钮直接退出应用。
	// Cmd+Q、程序坞右键「退出」、托盘「退出」、SIGTERM 一律走正常退出流程。
	// 注意：绝不能再在 OnBeforeClose 里拦截关闭——那会把系统级退出请求一起拦掉，
	// 表现为「窗口关了、程序坞点退出也没反应」，只能从托盘退出（v0.2.0 的 bug）。
	hideOnClose := app.GetState().Settings.MinimizeToTray

	err = wails.Run(&options.App{
		Title:             "MultiPort SOCKS " + version.Display(),
		Width:             1180,
		Height:            760,
		MinWidth:          900,
		MinHeight:         560,
		DisableResize:     false,
		AssetServer:       &assetserver.Options{Assets: assets},
		OnStartup:         app.Startup,
		OnShutdown:        app.Shutdown,
		HideWindowOnClose: hideOnClose,
		// 单实例锁：再次打开 App（Finder/程序坞/命令行）只唤起已有窗口，
		// 避免出现多个进程各自占用端口、却分不清该退哪一个。
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.moneyfly006.multiportsocks",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				app.ShowMainWindow()
			},
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		log.Fatalf("run: %v", err)
	}
}
