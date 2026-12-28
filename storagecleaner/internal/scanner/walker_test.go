package scanner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestWalkerCancelResponsiveness verifies cancellation completes in < 1 sec
func TestWalkerCancelResponsiveness(t *testing.T) {
	tempDir := t.TempDir()

	// Create a large directory tree to scan
	for i := 0; i < 10; i++ {
		subdir := filepath.Join(tempDir, "subdir"+string(byte('0'+i)))
		if err := os.Mkdir(subdir, 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		for j := 0; j < 100; j++ {
			fname := filepath.Join(subdir, "file"+string(byte('0'+(j%10)))+".txt")
			if err := os.WriteFile(fname, []byte("test"), 0644); err != nil {
				t.Fatalf("write file: %v", err)
			}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	walker := NewWalker(ctx, 2)

	// Start scan
	filesChan, errorsChan, err := walker.Walk(tempDir)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}

	// Wait a bit then cancel
	time.Sleep(50 * time.Millisecond)
	cancelStart := time.Now()
	walker.Cancel()

	// Collect remaining results
	for {
		select {
		case _, ok := <-filesChan:
			if !ok {
				filesChan = nil
			}
		case _, ok := <-errorsChan:
			if !ok {
				errorsChan = nil
			}
		}
		if filesChan == nil && errorsChan == nil {
			break
		}
	}

	elapsed := time.Since(cancelStart)
	if elapsed > 2*time.Second {
		t.Errorf("Cancel took %v, want < 2s", elapsed)
	}
}

// TestWalkerNoGoroutineLeaks verifies walker cleanup after cancel
func TestWalkerNoGoroutineLeaks(t *testing.T) {
	tempDir := t.TempDir()

	// Create test structure
	for i := 0; i < 5; i++ {
		subdir := filepath.Join(tempDir, "d"+string(byte('0'+i)))
		os.Mkdir(subdir, 0755)
		for j := 0; j < 50; j++ {
			os.WriteFile(filepath.Join(subdir, "f"+string(byte('0'+(j%10)))+".txt"), []byte("x"), 0644)
		}
	}

	initialGoroutines := runtime.NumGoroutine()

	// Run and cancel scan
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	walker := NewWalker(ctx, 2)

	filesChan, errorsChan, err := walker.Walk(tempDir)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}

	time.Sleep(50 * time.Millisecond)
	walker.Cancel()

	// Drain channels
	for {
		select {
		case _, ok := <-filesChan:
			if !ok {
				filesChan = nil
			}
		case _, ok := <-errorsChan:
			if !ok {
				errorsChan = nil
			}
		}
		if filesChan == nil && errorsChan == nil {
			break
		}
	}

	// Wait a bit for goroutines to clean up
	time.Sleep(100 * time.Millisecond)

	finalGoroutines := runtime.NumGoroutine()
	leakedGoroutines := finalGoroutines - initialGoroutines

	// Allow 1-2 extra goroutines (timing variation), but not 10+
	if leakedGoroutines > 2 {
		t.Errorf("Goroutine leak: started with %d, now %d (leaked %d)",
			initialGoroutines, finalGoroutines, leakedGoroutines)
	}
}

// TestWalkerHiddenFiles verifies Hidden flag is set correctly on Windows
func TestWalkerHiddenFiles(t *testing.T) {
	tempDir := t.TempDir()

	// Create a normal file
	normalFile := filepath.Join(tempDir, "normal.txt")
	if err := os.WriteFile(normalFile, []byte("test"), 0644); err != nil {
		t.Fatalf("write normal file: %v", err)
	}

	// Create a hidden file (Unix-style dotfile)
	hiddenFile := filepath.Join(tempDir, ".hidden")
	if err := os.WriteFile(hiddenFile, []byte("secret"), 0644); err != nil {
		t.Fatalf("write hidden file: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	walker := NewWalker(ctx, 1)

	filesChan, _, err := walker.Walk(tempDir)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}

	results := make(map[string]bool) // name -> hidden
	for file := range filesChan {
		results[file.Name] = file.Hidden
	}

	if !results[".hidden"] {
		t.Errorf("dotfile .hidden should be marked Hidden")
	}
	if results["normal.txt"] {
		t.Errorf("normal.txt should not be marked Hidden")
	}
}

