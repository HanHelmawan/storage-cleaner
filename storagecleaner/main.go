package main

import (
	"embed"
	"flag"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
// See https://pkg.go.dev/embed for more information.

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Register custom events for strong typing
	application.RegisterEvent[ScanProgressEvent]("scan:progress")
	application.RegisterEvent[ScanDoneEvent]("scan:done")
	application.RegisterEvent[ScanItemsEvent]("scan:items")
	application.RegisterEvent[CleanProgressEvent]("clean:progress")
	application.RegisterEvent[CleanDoneEvent]("clean:done")
}

// main function serves as the application's entry point. It initializes the application, creates a window,
// and starts the Wails event system.
func main() {
	// Parse flags
	testRoot := flag.String("test-root", "", "Root folder untuk mode test")
	flag.Parse()

	// Create AppService
	appService := NewAppService(*testRoot)

	// Create a new Wails application by providing the necessary options.
	app := application.New(application.Options{
		Name:        "Storage Cleaner",
		Description: "Pembersih disk aman untuk Windows",
		Services: []application.Service{
			application.NewService(appService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// Create a new window
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Storage Cleaner",
		Width:            1400,
		Height:           900,
		BackgroundColour: application.NewRGB(244, 246, 245),
		URL:              "/",
	})

	if *testRoot != "" {
		log.Printf("MODE UJI aktif: %s", *testRoot)
	}

	// Run the application. This blocks until the application has been exited.
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
