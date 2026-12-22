package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"storagecleaner/internal/model"
)

func main() {
	testRoot := flag.String("test-root", "", "Root folder untuk mode test")
	port := flag.String("port", "8080", "Port untuk server")
	flag.Parse()

	appService := NewAppService(*testRoot)

	log.Printf("🚀 Storage Cleaner Server Mode\n")
	log.Printf("Test mode: %v\n", *testRoot)
	log.Printf("📡 Starting HTTP server on http://localhost:%s\n", *port)

	// Serve static files
	distPath := "frontend/dist"
	if wd, err := os.Getwd(); err == nil {
		distPath = filepath.Join(wd, "frontend", "dist")
	}
	log.Printf("📁 Looking for frontend at: %s\n", distPath)
	
	if info, err := os.Stat(distPath); err == nil && info.IsDir() {
		http.Handle("/", http.FileServer(http.Dir(distPath)))
		log.Printf("✅ Frontend served from: %s\n", distPath)
	} else {
		log.Printf("⚠️  Frontend not found at: %s (err: %v)\n", distPath, err)
	}

	// API
	http.HandleFunc("/api/drives", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		drives, err := appService.ListDrives()
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(drives)
	})

	http.HandleFunc("/api/test-mode", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"testMode": appService.GetTestMode()})
	})

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "OK")
	})

	log.Printf("✅ Ready! Open: http://localhost:%s\n", *port)
	if err := http.ListenAndServe(":"+*port, nil); err != nil {
		log.Fatal(err)
	}
}

// Copy AppService dari main app
type AppService struct {
	testMode bool
	testRoot string
}

func NewAppService(testRoot string) *AppService {
	return &AppService{
		testMode: testRoot != "",
		testRoot: testRoot,
	}
}

func (a *AppService) ListDrives() ([]model.DriveInfo, error) {
	// Mock implementation untuk test
	return []model.DriveInfo{
		{
			Letter:      "C",
			Label:       "Windows",
			FileSystem:  "NTFS",
			TotalBytes:  500 * 1024 * 1024 * 1024, // 500GB
			UsedBytes:   250 * 1024 * 1024 * 1024, // 250GB
			FreeBytes:   250 * 1024 * 1024 * 1024,
			UsedPercent: 50.0,
			Status:      "ok",
		},
		{
			Letter:      "D",
			Label:       "Data",
			FileSystem:  "NTFS",
			TotalBytes:  1000 * 1024 * 1024 * 1024, // 1TB
			UsedBytes:   750 * 1024 * 1024 * 1024,  // 750GB
			FreeBytes:   250 * 1024 * 1024 * 1024,
			UsedPercent: 75.0,
			Status:      "warning",
		},
	}, nil
}

func (a *AppService) GetTestMode() bool {
	return a.testMode
}
