package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DataDir mengembalikan folder data aplikasi.
// Di mode uji (testRoot != ""), folder berada di dalam testRoot agar tidak
// menyentuh profil pengguna nyata.
func DataDir(testRoot string) string {
	if testRoot != "" {
		return filepath.Join(testRoot, "AppData", "Local", "StorageCleanerPro")
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "StorageCleanerPro")
	}
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "StorageCleanerPro")
	}
	return "StorageCleanerPro"
}

// Logger menulis log teks aksi pembersihan ke cleaner.log.
type Logger struct {
	path string
	mu   sync.Mutex
}

// NewLogger membuat logger di folder data yang diberikan.
func NewLogger(dataDir string) *Logger {
	return &Logger{path: filepath.Join(dataDir, "cleaner.log")}
}

// Path mengembalikan lokasi file log.
func (l *Logger) Path() string {
	return l.path
}

// Logf menambahkan satu baris ber-timestamp ke cleaner.log.
func (l *Logger) Logf(format string, args ...any) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	line := fmt.Sprintf("%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
	_, err = f.WriteString(line)
	return err
}
