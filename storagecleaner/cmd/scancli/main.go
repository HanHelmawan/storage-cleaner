package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"time"

	"storagecleaner/internal/rules"
	"storagecleaner/internal/safety"
	"storagecleaner/internal/scanner"
)

func main() {
	testRoot := flag.String("test-root", "", "Root folder untuk mode test (semua path di luar sini ditolak)")
	maxWorkers := flag.Int("workers", 0, "Max worker (0 = auto)")
	_ = flag.Int("top-n", 500, "Jumlah file terbesar")
	flag.Parse()

	if flag.NArg() < 1 {
		fmt.Fprintf(os.Stderr, "Usage: scancli [-test-root <dir>] [-workers N] [-top-n N] <scan-path>\n")
		os.Exit(1)
	}

	scanPath := flag.Arg(0)

	// Setup guard & rules
	var guard *safety.Guard
	var rulesLoader *rules.Loader

	if *testRoot != "" {
		fmt.Printf("🧪 MODE TEST: test-root=%s\n\n", *testRoot)
		guard = safety.NewGuardWithTestRoot(*testRoot)
		rulesLoader = rules.NewLoaderWithTestRoot(*testRoot)
	} else {
		guard = safety.NewGuard()
		rulesLoader = rules.NewLoader()
	}

	// Validate scan path
	if err := guard.Check(scanPath); err != nil {
		log.Fatalf("❌ Path tidak aman: %v", err)
	}

	// Load rules
	targets, err := rulesLoader.Load()
	if err != nil {
		log.Fatalf("❌ Error load rules: %v", err)
	}
	fmt.Printf("📋 Loaded %d targets dari rules.json\n", len(targets))

	// Create walker
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	walker := scanner.NewWalker(ctx, *maxWorkers)

	// Start scan
	fmt.Printf("\n🔍 Scanning: %s\n", scanPath)
	startTime := time.Now()

	filesChan, errorsChan, err := walker.Walk(scanPath)
	if err != nil {
		log.Fatalf("❌ Error start walk: %v", err)
	}

	// Collect results
	var allFiles []scanner.FileEntry
	var scanErrors []error

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	filesProcessed, bytesSeen := walker.Stats()

scanLoop:
	for {
		select {
		case file, ok := <-filesChan:
			if !ok {
				filesChan = nil
				break
			}
			if file != nil {
				allFiles = append(allFiles, *file)
			}

		case err, ok := <-errorsChan:
			if !ok {
				errorsChan = nil
				break
			}
			if err != nil {
				scanErrors = append(scanErrors, err)
			}

		case <-ticker.C:
			fp, bs := walker.Stats()
			fmt.Printf("\r📊 Files: %d | Bytes: %.2f GB | Errors: %d", fp, float64(bs)/1e9, len(scanErrors))
		}
		if filesChan == nil && errorsChan == nil {
			break scanLoop
		}
	}

	elapsed := time.Since(startTime)
	filesProcessed, bytesSeen = walker.Stats()

	// Print results
	fmt.Printf("\n\n✅ Scan selesai dalam %.2f detik\n", elapsed.Seconds())
	fmt.Printf("📈 Total files: %d | Bytes: %.2f GB\n", filesProcessed, float64(bytesSeen)/1e9)
	fmt.Printf("⚠️  Errors: %d\n", len(scanErrors))

	if len(scanErrors) > 0 {
		fmt.Println("\nError log (pertama 10):")
		for i, e := range scanErrors {
			if i >= 10 {
				break
			}
			fmt.Printf("  - %v\n", e)
		}
	}

	// Top-N analysis
	fmt.Println("\n📁 Top 10 files terbesar:")
	sort.Slice(allFiles, func(i, j int) bool {
		return allFiles[i].SizeBytes > allFiles[j].SizeBytes
	})

	for i, f := range allFiles {
		if i >= 10 {
			break
		}
		fmt.Printf("  %d. %s (%.2f MB)\n", i+1, f.Name, float64(f.SizeBytes)/1e6)
	}

	fmt.Println("\n✨ Scan berhasil")
}
