package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"storagecleaner/internal/model"
	"storagecleaner/internal/rules"
	"storagecleaner/internal/safety"
	"storagecleaner/internal/scanner"
	"storagecleaner/internal/winsys"
)

// AppService adalah service utama yang diekpos ke frontend
type AppService struct {
	mu              sync.Mutex
	ctx             context.Context
	cancel          context.CancelFunc
	walker          *scanner.Walker
	currentResults  map[string]*model.Item // ID -> Item
	guard           *safety.Guard
	rulesLoader     *rules.Loader
	testMode        bool
	testRoot        string
	lastProgressEmit time.Time
}

// NewAppService membuat service baru
func NewAppService(testRoot string) *AppService {
	var guard *safety.Guard
	var rulesLoader *rules.Loader

	if testRoot != "" {
		guard = safety.NewGuardWithTestRoot(testRoot)
		rulesLoader = rules.NewLoaderWithTestRoot(testRoot)
	} else {
		guard = safety.NewGuard()
		rulesLoader = rules.NewLoader()
	}

	return &AppService{
		ctx:            context.Background(),
		currentResults: make(map[string]*model.Item),
		guard:          guard,
		rulesLoader:    rulesLoader,
		testMode:       testRoot != "",
		testRoot:       testRoot,
	}
}

// ListDrives mengembalikan daftar drive fixed
func (a *AppService) ListDrives() ([]model.DriveInfo, error) {
	return winsys.GetDrives()
}

// StartScanOptions adalah opsi untuk StartScan
type StartScanOptions struct {
	Drive       string // "C", "D", dll.
	PhaseQuick  bool   // Jalankan fase quick
	PhaseDeep   bool   // Jalankan fase deep
	TopNCount   int    // Default 500
	MinFileSize int64  // Default 100MB
}

// ScanProgressEvent adalah event progres scan
type ScanProgressEvent struct {
	Phase        string
	FilesScanned int64
	BytesSeen    int64
	CurrentDir   string
	Percentage   int
}

// ScanDoneEvent adalah event scan selesai
type ScanDoneEvent struct {
	Cancelled bool
	Error     string
	ItemCount int
	TotalSize int64
}

// ScanItemsEvent adalah batch item baru
type ScanItemsEvent struct {
	Items []*model.Item
}

// StartScan memulai scan asinkron
func (a *AppService) StartScan(opts StartScanOptions) error {
	a.mu.Lock()
	if a.walker != nil {
		a.mu.Unlock()
		return fmt.Errorf("scan sudah berjalan")
	}
	a.mu.Unlock()

	if opts.TopNCount == 0 {
		opts.TopNCount = 500
	}
	if opts.MinFileSize == 0 {
		opts.MinFileSize = 100 * 1024 * 1024 // 100MB
	}

	// Setup context untuk cancel
	a.mu.Lock()
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.walker = scanner.NewWalker(a.ctx, 0) // 0 = auto (NumCPU-1)
	a.currentResults = make(map[string]*model.Item)
	a.mu.Unlock()

	// Jalankan scan di goroutine
	go a.runScan(opts)

	return nil
}

// runScan adalah internal function yang menjalankan scan
func (a *AppService) runScan(opts StartScanOptions) {
	defer func() {
		a.mu.Lock()
		a.walker = nil
		a.mu.Unlock()
	}()

	if opts.Drive == "" {
		opts.Drive = "C"
	}

	rootPath := opts.Drive + ":\\"

	// Validasi path
	if err := a.guard.Check(rootPath); err != nil {
		application.Get().Event.Emit("scan:done", ScanDoneEvent{
			Error: fmt.Sprintf("Path tidak aman: %v", err),
		})
		return
	}

	// Mulai scan
	filesChan, errorsChan, err := a.walker.Walk(rootPath)
	if err != nil {
		application.Get().Event.Emit("scan:done", ScanDoneEvent{
			Error: fmt.Sprintf("Scan error: %v", err),
		})
		return
	}

	// Collect results dan emit progress
	topN := scanner.NewTopN(opts.TopNCount)
	categorizer := scanner.NewCategorizer()
	categoryStats := scanner.NewCategoryStats()
	a.lastProgressEmit = time.Now()
	progressTicker := time.NewTicker(100 * time.Millisecond) // ~10x/detik
	defer progressTicker.Stop()

	var batchItems []*model.Item
	batchSize := 20

scanLoop:
	for {
		select {
		case file, ok := <-filesChan:
			if !ok {
				filesChan = nil
				break
			}
			if file == nil {
				continue
			}

			// Add ke top-N
			topN.Add(file.Path, file.Name, file.SizeBytes, file.Hidden, file.LastModUnix)

			// Categorize
			category := categorizer.Categorize(file.Path, file.Name, file.SizeBytes)
			categoryStats.Add(category, file.SizeBytes)

			// Create item
			item := &model.Item{
				ID:          file.ID,
				Name:        file.Name,
				Path:        file.Path,
				Kind:        "file",
				SizeBytes:   file.SizeBytes,
				Risk:        model.RiskReview,
				Category:    category,
				Hidden:      file.Hidden,
				LastModUnix: file.LastModUnix,
			}

			a.mu.Lock()
			a.currentResults[item.ID] = item
			a.mu.Unlock()

			batchItems = append(batchItems, item)
			if len(batchItems) >= batchSize {
				application.Get().Event.Emit("scan:items", ScanItemsEvent{Items: batchItems})
				batchItems = nil
			}

		case _, ok := <-errorsChan:
			if !ok {
				errorsChan = nil
			}

		case <-progressTicker.C:
			files, bytes := a.walker.Stats()
			percentage := 0
			if files > 1000 {
				percentage = 10 + int(files%90)
			}
			application.Get().Event.Emit("scan:progress", ScanProgressEvent{
				Phase:        "deep",
				FilesScanned: files,
				BytesSeen:    bytes,
				Percentage:   percentage,
			})

		case <-a.ctx.Done():
			application.Get().Event.Emit("scan:done", ScanDoneEvent{Cancelled: true})
			return
		}

		if filesChan == nil && errorsChan == nil {
			break scanLoop
		}
	}

	// Emit remaining batch
	if len(batchItems) > 0 {
		application.Get().Event.Emit("scan:items", ScanItemsEvent{Items: batchItems})
	}

	// Emit final stats
	_, bytes := a.walker.Stats()
	application.Get().Event.Emit("scan:done", ScanDoneEvent{
		ItemCount: len(a.currentResults),
		TotalSize: bytes,
	})
}

// CancelScan membatalkan scan yang sedang berjalan
func (a *AppService) CancelScan() error {
	a.mu.Lock()
	if a.cancel == nil {
		a.mu.Unlock()
		return fmt.Errorf("tidak ada scan yang sedang berjalan")
	}
	a.cancel()
	a.mu.Unlock()
	return nil
}

// GetResults mengembalikan hasil scan dengan opsional filter
type GetResultsOptions struct {
	Category string // Filter by category: "video", "app", "doc", "cache", "other"
	SortBy   string // "size", "name", "date"
	Limit    int    // Default 100
}

// GetResults mengembalikan items hasil scan
func (a *AppService) GetResults(opts GetResultsOptions) []*model.Item {
	a.mu.Lock()
	defer a.mu.Unlock()

	var results []*model.Item
	for _, item := range a.currentResults {
		if opts.Category != "" && item.Category != opts.Category {
			continue
		}
		results = append(results, item)
	}

	// Sort
	if opts.SortBy == "size" {
		for i := 0; i < len(results); i++ {
			for j := i + 1; j < len(results); j++ {
				if results[j].SizeBytes > results[i].SizeBytes {
					results[i], results[j] = results[j], results[i]
				}
			}
		}
	}

	// Limit
	if opts.Limit == 0 {
		opts.Limit = 100
	}
	if len(results) > opts.Limit {
		results = results[:opts.Limit]
	}

	return results
}

// OpenInExplorer membuka file di Explorer (stub untuk sekarang)
func (a *AppService) OpenInExplorer(itemID string) error {
	a.mu.Lock()
	item, ok := a.currentResults[itemID]
	a.mu.Unlock()

	if !ok {
		return fmt.Errorf("item tidak ditemukan: %s", itemID)
	}

	// TODO: Implement ShellExecute("explorer.exe", path)
	fmt.Printf("Opening: %s\n", item.Path)
	return nil
}

// GetTestMode mengembalikan status mode uji
func (a *AppService) GetTestMode() bool {
	return a.testMode
}
