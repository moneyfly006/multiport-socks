//go:build !darwin && !windows

package main

import (
	"context"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type noopTray struct{}

func newTrayController() trayController  { return &noopTray{} }
func (t *noopTray) Start(*App)           {}
func (t *noopTray) Update(bool)          {}
func (t *noopTray) Stop()                {}
func trayHideWindow(ctx context.Context) { wailsruntime.WindowHide(ctx) }
func trayQuit(ctx context.Context)       { wailsruntime.Quit(ctx) }
