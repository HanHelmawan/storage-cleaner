package scanner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// Walker adalah traverser paralel dengan worker pool.
type Walker struct {
	maxWorkers     int
	workerPool     chan struct{}
	filesChan      chan *FileEntry
	errorsChan     chan error
	wg             sync.WaitGroup
	ctx            context.Context
	cancel         context.CancelFunc
	filesProcessed int64
	bytesSeen      int64
	mu             sync.Mutex
	seenPaths      map[string]bool // Avoid cycles (symlink junctions)
}

// NewWalker membuat walker baru dengan worker pool terbatas.
func NewWalker(ctx context.Context, maxWorkers int) *Walker {
	if maxWorkers <= 0 {
		maxWorkers = runtime.NumCPU()
	}

	scanCtx, cancel := context.WithCancel(ctx)

	return &Walker{
		maxWorkers: maxWorkers,
		workerPool: make(chan struct{}, maxWorkers),
		filesChan:  make(chan *FileEntry, 100),
		errorsChan: make(chan error, 10),
		ctx:        scanCtx,
		cancel:     cancel,
		seenPaths:  make(map[string]bool),
	}
}

// Walk memulai traversal dari root path dan kirim entries ke channel.
// Returns channel untuk menerima entries dan error channel.
func (w *Walker) Walk(rootPath string) (<-chan *FileEntry, <-chan error, error) {
	// Normalize root path
	rootNorm := normalizePath(rootPath)
	if rootNorm == "" {
		return nil, nil, os.ErrNotExist
	}

	// Check root exists
	if _, err := os.Stat(rootNorm); err != nil {
		return nil, nil, err
	}

	// Start worker
	w.wg.Add(1)
	go w.walkDir(rootNorm)

	// Start closer goroutine
	go func() {
		w.wg.Wait()
		close(w.filesChan)
		close(w.errorsChan)
	}()

	return w.filesChan, w.errorsChan, nil
}

// walkDir adalah recursive traversal worker
func (w *Walker) walkDir(dirPath string) {
	defer func() {
		w.wg.Done()
		// Release worker slot
		<-w.workerPool
	}()

	// Acquire worker slot
	select {
	case w.workerPool <- struct{}{}:
	case <-w.ctx.Done():
		return
	}

	// Check cycle (untuk symlink/junction)
	w.mu.Lock()
	cleanPath := filepath.Clean(strings.ToLower(dirPath))
	if w.seenPaths[cleanPath] {
		w.mu.Unlock()
		return
	}
	w.seenPaths[cleanPath] = true
	w.mu.Unlock()

	// Read directory
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		select {
		case w.errorsChan <- err:
		case <-w.ctx.Done():
		}
		return
	}

	for _, entry := range entries {
		select {
		case <-w.ctx.Done():
			return
		default:
		}

		fullPath := filepath.Join(dirPath, entry.Name())

		// Get info (follows symlinks untuk size, tapi entry.IsDir() memberitahu jika dir)
		info, err := entry.Info()
		if err != nil {
			// Skip inaccessible files
			continue
		}

		isDir := entry.IsDir()
		isHidden := isHiddenFile(entry.Name())

		if !isDir {
			// File entry
			fileEntry := &FileEntry{
				Path:        fullPath,
				Name:        entry.Name(),
				SizeBytes:   info.Size(),
				Hidden:      isHidden,
				LastModUnix: info.ModTime().Unix(),
			}

			// ID stabil per sesi (path)
			fileEntry.ID = hashPath(fullPath)

			atomic.AddInt64(&w.filesProcessed, 1)
			atomic.AddInt64(&w.bytesSeen, info.Size())

			select {
			case w.filesChan <- fileEntry:
			case <-w.ctx.Done():
				return
			}
		} else {
			// Directory: spawn worker jika bisa
			w.wg.Add(1)
			go w.walkDir(fullPath)
		}
	}
}

// Cancel menghentikan scan
func (w *Walker) Cancel() {
	w.cancel()
}

// Stats mengembalikan statistik saat ini
func (w *Walker) Stats() (filesProcessed, bytesSeen int64) {
	return atomic.LoadInt64(&w.filesProcessed), atomic.LoadInt64(&w.bytesSeen)
}

// Helpers

func isHiddenFile(name string) bool {
	return strings.HasPrefix(name, ".")
}

func hashPath(p string) string {
	// Stabil per sesi, bisa ganti dengan hash jika diperlukan
	return filepath.Clean(strings.ToLower(p))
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
