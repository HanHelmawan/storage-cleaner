package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func main() {
	outputDir := flag.String("out", "./testdata", "Output directory")
	fileCount := flag.Int("files", 1000, "Jumlah file kecil")
	flag.Parse()

	if err := generateTestData(*outputDir, *fileCount); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✅ Test data generated di: %s\n", *outputDir)
}

func generateTestData(outDir string, fileCount int) error {
	// Buat struktur direktori
	dirs := []string{
		filepath.Join(outDir, "Temp"),
		filepath.Join(outDir, "AppData", "Local", "npm-cache"),
		filepath.Join(outDir, "AppData", "Local", "Cache"),
		filepath.Join(outDir, "AppData", "Roaming", "Code", "Cache"),
		filepath.Join(outDir, "Videos"),
		filepath.Join(outDir, "LargeFiles"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}

	// Generate file kecil di Temp (simulasi ribuan file cache)
	tempDir := filepath.Join(outDir, "Temp")
	for i := 0; i < fileCount/2; i++ {
		filename := filepath.Join(tempDir, fmt.Sprintf("temp_%d.tmp", i))
		if err := writeFile(filename, 1024); err != nil {
			return err
		}
	}

	// Generate file kecil di cache
	cacheDir := filepath.Join(outDir, "AppData", "Local", "Cache")
	for i := 0; i < fileCount/4; i++ {
		filename := filepath.Join(cacheDir, fmt.Sprintf("cache_%d.db", i))
		if err := writeFile(filename, 2048); err != nil {
			return err
		}
	}

	// Generate file besar (simulasi)
	largeDir := filepath.Join(outDir, "LargeFiles")
	largeFiles := []struct {
		name string
		size int64
	}{
		{"movie1.mp4", 500 * 1024 * 1024},
		{"movie2.mkv", 1024 * 1024 * 1024},
		{"archive.zip", 300 * 1024 * 1024},
		{"image_collection.iso", 2 * 1024 * 1024 * 1024},
	}

	for _, f := range largeFiles {
		path := filepath.Join(largeDir, f.name)
		if err := writeFile(path, f.size); err != nil {
			return err
		}
	}

	// Generate file tersembunyi (Unix style)
	hiddenFiles := []string{
		filepath.Join(outDir, ".ssh", "id_rsa"),
		filepath.Join(outDir, ".ssh", "id_rsa.pub"),
		filepath.Join(outDir, ".vscode", "settings.json"),
	}

	for _, f := range hiddenFiles {
		dir := filepath.Dir(f)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		if err := writeFile(f, 1024); err != nil {
			return err
		}
	}

	return nil
}

func writeFile(path string, size int64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	// Cap size jika terlalu besar (actual size kecil, sparse file)
	if size > 10*1024*1024 {
		// Sparse file: tulis header + trailer saja
		_, err := io.WriteString(f, fmt.Sprintf("SPARSE_FILE_PLACEHOLDER_%d_BYTES", size))
		return err
	}

	// Tulis data random
	buf := make([]byte, 4096)
	for i := range buf {
		buf[i] = byte((i + int(size)) % 256)
	}

	written := int64(0)
	for written < size {
		toWrite := size - written
		if toWrite > int64(len(buf)) {
			toWrite = int64(len(buf))
		}
		n, err := f.Write(buf[:toWrite])
		if err != nil {
			return err
		}
		written += int64(n)
	}

	return nil
}
