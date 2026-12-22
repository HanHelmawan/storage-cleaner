package main

import (
	"embed"
	"flag"
	"log"
	"time"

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
	// Variables 'Name' and 'Description' are for application metadata.
	// 'Assets' configures the asset server with the 'FS' variable pointing to the frontend files.
	// 'Bind' is a list of Go struct instances. The frontend has access to the methods of these instances.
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
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Storage Cleaner",
		Width:  1400,
		Height: 900,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(244, 246, 245),
		URL:              "/",
	})
	
	if win != nil {
		log.Println("✅ Window created successfully")
	}

	// Keep application running for events
	go func() {
		for {
			time.Sleep(time.Second)
		}
	}()

	// Run the application. This blocks until the application has been exited.
	log.Println("🚀 Storage Cleaner starting...")
	log.Printf("Test mode: %v\n", *testRoot)
	log.Println("📋 App config created")
	log.Println("🪟 Window created")
	log.Println("▶️  Running app...")
	
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Printf("❌ Fatal error: %v\n", err)
		log.Fatal(err)
	}
}
