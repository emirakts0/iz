package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"iz/internal/ipc"
	"iz/internal/session"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	sess := session.New()

	app := application.New(application.Options{
		Name:        "iz",
		Description: "Log Görüntüleyici",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.RegisterService(application.NewService(ipc.NewAPI(app, sess)))

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "iz — Log Görüntüleyici",
		Width:            1200,
		Height:           800,
		MinWidth:         600,
		MinHeight:        400,
		BackgroundColour: application.NewRGB(27, 38, 54),
		URL:              "/",
	})

	err := app.Run()
	if err != nil {
		log.Fatal(err)
	}
}
