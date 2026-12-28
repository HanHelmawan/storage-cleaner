package scanner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"storagecleaner/internal/winsys"
)

// Walker adalah traverser paralel dengan worker pool terbatas.
// Setiap direktori diproses oleh satu goroutine; jumlah goroutine aktif
// dibatasi maxWorkers (semaphore). Reparse point/symlink tidak diikuti.
type Walker struct {
	maxWorkers     int
	sem            chan struct{}
	filesChan      chan *FileEntry
	errorsChan     chan error
	wg             sync.WaitGroup
	ctx            context.Context
	cancel         context.CancelFunc
	filesProcessed int64
	bytesSeen      int64
	mu             sync.Mutex
	seenDirs       map[string]bool // Pengaman siklus
}

// NewWalker membuat walker baru dengan worker pool terbatas.
// maxWorkers <= 0 memakai max(1, NumCPU-1).
func NewWalker(ctx context.Context, maxWorkers int) *Walker {
	if maxWorkers <= 0 {
		maxWorkers = runtime.NumCPU() - 1
		if maxWorkers < 1 {
			maxWorkers = 1
		}
	}

	scanCtx, cancel := context.WithCancel(ctx)

	return &Walker{
		maxWorkers: maxWorkers,
		sem:        make(chan struct{}, maxWorkers),
		filesChan:  make(chan *FileEntry, 256),
		errorsChan: make(chan error, 64),
		ctx:        scanCtx,
		cancel:     cancel,
		seenDirs:   make(map[string]bool),
	}
}

// WalkRoots memulai traversal dari satu atau lebih root path.
// Channel filesChan ditutup setelah semua worker selesai; errorsChan juga.
func (w *Walker) WalkRoots(roots []string) (<-chan *FileEntry, <-chan error, error) {
	if len(roots) == 0 {
		return nil, nil, os.ErrInvalid
	}

	var validRoots []string
	for _, root := range roots {
		rootNorm := normalizePath(root)
		if rootNorm == "" {
			continue
		}
		info, err := os.Stat(rootNorm)
		if err != nil {
			return nil, nil, err
		}
		if !info.IsDir() {
			continue
		}
		validRoots = append(validRoots, rootNorm)
	}
	if len(validRoots) == 0 {
		return nil, nil, os.ErrNotExist
	}

	for _, root := range validRoots {
		w.spawn(root)
	}

	go func() {
		w.wg.Wait()
		close(w.filesChan)
		close(w.errorsChan)
	}()

	return w.filesChan, w.errorsChan, nil
}

// Walk memulai traversal dari satu root path.
func (w *Walker) Walk(rootPath string) (<-chan *FileEntry, <-chan error, error) {
	return w.WalkRoots([]string{rootPath})
}

// spawn menjadwalkan walkDir dalam goroutine terbatas.
// Acquire semaphore terjadi di dalam goroutine sehingga tidak memblokir pemanggil.
func (w *Walker) spawn(dirPath string) {
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()

		select {
		case w.sem <- struct{}{}:
			defer func() { <-w.sem }()
		case <-w.ctx.Done():
			return
		}

		w.walkDir(dirPath)
	}()
}

// walkDir membaca satu direktori dan mengirim file ke channel, rekursi ke subfolder.
func (w *Walker) walkDir(dirPath string) {
	// Set low priority for this OS thread to prevent UI stall
	_ = winsys.SetLowThreadPriority() // Best-effort; ignore error on non-Windows
	defer func() {
		_ = winsys.RestoreThreadPriority()
	}()

	if w.ctx.Err() != nil {
		return
	}

	cleanKey := strings.ToLower(filepath.Clean(dirPath))
	w.mu.Lock()
	if w.seenDirs[cleanKey] {
		w.mu.Unlock()
		return
	}
	w.seenDirs[cleanKey] = true
	w.mu.Unlock()

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		w.reportError(err)
		return
	}

	for _, entry := range entries {
		if w.ctx.Err() != nil {
			return
		}

		// Lewati reparse point / symlink (tidak diikuti, mencegah loop).
		if entry.Type()&fs.ModeSymlink != 0 {
			continue
		}

		fullPath := filepath.Join(dirPath, entry.Name())

		info, err := entry.Info()
		if err != nil {
			// File tanpa izin/hilang: kondisi normal, lewati.
			continue
		}

		if entry.IsDir() {
			w.spawn(fullPath)
			continue
		}

		fileEntry := &FileEntry{
			ID:          hashPath(fullPath),
			Path:        fullPath,
			Name:        entry.Name(),
			SizeBytes:   info.Size(),
			Hidden:      isHidden(entry.Name(), fullPath),
			LastModUnix: info.ModTime().Unix(),
		}

		atomic.AddInt64(&w.filesProcessed, 1)
		atomic.AddInt64(&w.bytesSeen, info.Size())

		select {
		case w.filesChan <- fileEntry:
		case <-w.ctx.Done():
			return
		}
	}
}

func (w *Walker) reportError(err error) {
	select {
	case w.errorsChan <- err:
	case <-w.ctx.Done():
	default:
		// Jangan memblokir worker bila konsumen lambat.
	}
}

// Cancel menghentikan scan; respons < 1 detik karena semua worker memeriksa ctx.
func (w *Walker) Cancel() {
	w.cancel()
}

// Stats mengembalikan statistik saat ini (aman dipanggil bersamaan).
func (w *Walker) Stats() (filesProcessed, bytesSeen int64) {
	return atomic.LoadInt64(&w.filesProcessed), atomic.LoadInt64(&w.bytesSeen)
}

func hashPath(p string) string {
	// ID stabil per sesi: hash opaque dari path ternormalisasi.
	// Tidak membocorkan path mentah ke UI (aturan #2).
	return ItemID(p)
}

// ItemID membuat ID opaque yang stabil dan unik untuk sebuah path.
// Menggunakan SHA-256 dari path ternormalisasi, dipotong 16 hex char.
func ItemID(p string) string {
	norm := filepath.Clean(strings.ToLower(p))
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:8])
}

func normalizePath(p string) string {
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	if len(p) <= 2 {
		return ""
	}
	return p
}
