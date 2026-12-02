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
	err = wails.Run(&options.App{
		Title:         "MultiPort SOCKS " + version.Display(),
		Width:         1180,
		Height:        760,
		MinWidth:      900,
		MinHeight:     560,
		DisableResize: false,
		AssetServer:   &assetserver.Options{Assets: assets},
		OnStartup:     app.Startup,
		OnShutdown:    app.Shutdown,
		OnBeforeClose: app.BeforeClose,
		Bind:          []interface{}{app},
	})
	if err != nil {
		log.Fatalf("run: %v", err)
	}
}
