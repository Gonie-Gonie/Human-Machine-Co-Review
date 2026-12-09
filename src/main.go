package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"sync"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed frontend
var frontend embed.FS

const mainWindowClass = "HumanMachineCoReviewWindow"

func main() {
	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatal(err)
	}

	app := &App{}
	var windowReady sync.Once
	defer releaseWindowIcons()
	err = wails.Run(&options.App{
		Title:       "Manuscript Review",
		Width:       1450,
		Height:      820,
		MinWidth:    540,
		MinHeight:   420,
		StartHidden: true,
		Windows:     &windows.Options{Theme: windows.Dark, WindowClassName: mainWindowClass},
		AssetServer: &assetserver.Options{Assets: assets, Handler: &app.preview},
		OnStartup:   app.startup,
		OnDomReady:  func(ctx context.Context) { windowReady.Do(func() { initializeWindow(ctx) }) },
		Bind:        []any{app},
	})
	if err != nil {
		log.Fatal(err)
	}
}
