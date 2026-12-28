package main

import (
	"context"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"storagecleaner/internal/cleaner"
	"storagecleaner/internal/model"
	"storagecleaner/internal/rules"
	"storagecleaner/internal/safety"
	"storagecleaner/internal/scanner"
	"storagecleaner/internal/store"
	"storagecleaner/internal/winsys"
)

// AppService adalah service utama yang diekpos ke frontend
type AppService struct {
	mu             sync.Mutex
	cleanMu        sync.Mutex
	ctx            context.Context
	cancel         context.CancelFunc
	walker         *scanner.Walker
	currentResults map[string]*model.Item // ID -> Item (dibatasi top-N)
	guard          *safety.Guard
	rulesLoader    *rules.Loader
	cleaner        *cleaner.Service
	testMode       bool
	testRoot       string
	emit           func(name string, data any) // hook untuk test; nil = event Wails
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

	logger := store.NewLogger(store.DataDir(testRoot))

	return &AppService{
		ctx:            context.Background(),
		currentResults: make(map[string]*model.Item),
		guard:          guard,
		rulesLoader:    rulesLoader,
		cleaner: &cleaner.Service{
			Guard:  guard,
			Logger: logger,
		},
		testMode: testRoot != "",
		testRoot: testRoot,
	}
}

// emitEvent mengirim event ke UI. Di test, emitter bisa diganti lewat field emit.
func (a *AppService) emitEvent(name string, data any) {
	if a.emit != nil {
		a.emit(name, data)
		return
	}
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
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
	Percentage   int // -1 = belum bisa dihitung (indeterminate)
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

	if opts.TopNCount <= 0 {
		opts.TopNCount = 500
	}
	if opts.MinFileSize <= 0 {
		if a.testMode {
			// Mode uji memakai file dummy kecil; ambang 100MB akan menyembunyikan semuanya.
			opts.MinFileSize = 1
		} else {
			opts.MinFileSize = 100 * 1024 * 1024 // 100MB
		}
	}
	// Default: jalankan kedua fase jika tidak ada yang diset
	if !opts.PhaseQuick && !opts.PhaseDeep {
		opts.PhaseQuick = true
		opts.PhaseDeep = true
	}

	// Setup context untuk cancel
	a.ctx, a.cancel = context.WithCancel(context.Background())
	walker := scanner.NewWalker(a.ctx, 0) // 0 = auto (NumCPU-1)
	a.walker = walker
	a.currentResults = make(map[string]*model.Item)
	ctx := a.ctx
	a.mu.Unlock()

	// Jalankan scan di goroutine agar UI tidak membeku
	go a.runScan(ctx, walker, opts)

	return nil
}

// scanRoot menentukan folder yang dipindai.
// Di mode uji, scan selalu diarahkan ke test-root agar guard mengizinkannya.
func (a *AppService) scanRoot(opts StartScanOptions) string {
	if a.testRoot != "" {
		return a.testRoot
	}

	drive := strings.ToUpper(strings.TrimSpace(opts.Drive))
	drive = strings.TrimSuffix(drive, "\\")
	drive = strings.TrimSuffix(drive, ":")
	if len(drive) != 1 || drive[0] < 'A' || drive[0] > 'Z' {
		drive = "C"
	}
	return drive + ":\\"
}

// scanTargetBytes mengembalikan jumlah byte terpakai pada drive target,
// dipakai untuk menghitung persentase progres. 0 = tidak diketahui.
func (a *AppService) scanTargetBytes(root string) int64 {
	if a.testRoot != "" {
		return 0
	}

	drives, err := winsys.GetDrives()
	if err != nil {
		return 0
	}
	for _, d := range drives {
		if strings.HasPrefix(strings.ToLower(root), strings.ToLower(d.Letter)+":") {
			return d.UsedBytes
		}
	}
	return 0
}

// runScan adalah internal function yang menjalankan scan
func (a *AppService) runScan(ctx context.Context, walker *scanner.Walker, opts StartScanOptions) {
	defer func() {
		a.mu.Lock()
		a.walker = nil
		a.cancel = nil
		a.mu.Unlock()
	}()

	rootPath := a.scanRoot(opts)

	// Validasi path
	if err := a.guard.Check(rootPath); err != nil {
		a.emitEvent("scan:done", ScanDoneEvent{
			Error: fmt.Sprintf("Path tidak aman: %v", err),
		})
		return
	}

	// PHASE QUICK: Scan rules targets
	var quickBytes int64
	if opts.PhaseQuick {
		var err error
		quickBytes, err = a.runQuickPhase(ctx, opts)
		if err != nil {
			// Lanjut ke deep phase meski ada error di quick
			fmt.Printf("Quick phase error: %v\n", err)
		}
		if ctx.Err() != nil {
			// Dibatalkan selama quick phase
			a.emitEvent("scan:done", ScanDoneEvent{Cancelled: true})
			return
		}
	}

	// PHASE DEEP: Scan keseluruhan drive
	if opts.PhaseDeep {
		a.runDeepPhase(ctx, walker, opts, rootPath)
	} else {
		// Jika hanya quick phase, emit final stats
		a.mu.Lock()
		itemCount := len(a.currentResults)
		a.mu.Unlock()
		a.emitEvent("scan:done", ScanDoneEvent{
			ItemCount: itemCount,
			TotalSize: quickBytes,
		})
	}
}

// pruneResults membatasi currentResults ke top-N (aturan keras #7: jangan simpan semua file).
func (a *AppService) pruneResults(maxItems int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.currentResults) <= maxItems*2 {
		return
	}
	items := make([]*model.Item, 0, len(a.currentResults))
	for _, item := range a.currentResults {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].SizeBytes > items[j].SizeBytes
	})
	for _, item := range items[maxItems:] {
		delete(a.currentResults, item.ID)
	}
}

// runQuickPhase memindai hanya path dari rules
func (a *AppService) runQuickPhase(ctx context.Context, opts StartScanOptions) (int64, error) {
	rulesItems, err := a.rulesLoader.Load()
	if err != nil {
		return 0, fmt.Errorf("load rules: %w", err)
	}

	topN := scanner.NewTopN(opts.TopNCount)
	categorizer := scanner.NewCategorizer()

	// Throttle untuk batch item dan progres (~10x/detik).
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	var pendingItems []*model.Item
	filesScanned := int64(0)
	bytesScanned := int64(0)

	flushItems := func() {
		if len(pendingItems) == 0 {
			return
		}
		a.emitEvent("scan:items", ScanItemsEvent{Items: pendingItems})
		pendingItems = nil
	}

	// Scan setiap rules item
	for _, ruleItem := range rulesItems {
		if ctx.Err() != nil {
			break
		}

		// Scan paths dari rule item
		for _, targetPath := range ruleItem.Paths {
			if ctx.Err() != nil {
				break
			}
			// Validasi ulang dengan guard saat scan; target terlarang/di luar test-root dilewati.
			if err := a.guard.Check(targetPath); err != nil {
				continue
			}

			err := filepath.WalkDir(targetPath, func(path string, d fs.DirEntry, err error) error {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err != nil {
					return nil // Lewati file/folder yang tidak bisa diakses
				}
				// Lewati reparse point / symlink (cegah loop & keluar test-root).
				if d.Type()&fs.ModeSymlink != 0 {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if d.IsDir() {
					return nil
				}

				info, err := d.Info()
				if err != nil {
					return nil
				}

				hidden := isHiddenFile(d.Name(), path)
				filesScanned++
				bytesScanned += info.Size()

				// Throttle flush & progres di dalam walk agar UI tidak membeku.
				select {
				case <-ticker.C:
					flushItems()
					a.pruneResults(opts.TopNCount)
					a.emitEvent("scan:progress", ScanProgressEvent{
						Phase:        "quick",
						FilesScanned: filesScanned,
						BytesSeen:    bytesScanned,
						CurrentDir:   filepath.Dir(path),
						Percentage:   -1,
					})
				default:
				}

				// Hanya simpan jika masuk top-N (aturan keras #7).
				if !topN.Add(path, d.Name(), info.Size(), hidden, info.ModTime().Unix()) {
					return nil
				}

				category := categorizer.Categorize(path, d.Name(), info.Size())

				item := &model.Item{
					ID:          hashFilePath(path),
					Name:        d.Name(),
					Path:        path,
					Kind:        "file",
					SizeBytes:   info.Size(),
					Risk:        ruleItem.Risk,
					Category:    category,
					Hidden:      hidden,
					LastModUnix: info.ModTime().Unix(),
					Note:        ruleItem.Note,
					Processes:   ruleItem.Processes,
					NeedsAdmin:  ruleItem.NeedsAdmin,
				}

				a.mu.Lock()
				a.currentResults[item.ID] = item
				a.mu.Unlock()

				pendingItems = append(pendingItems, item)

				return nil
			})

			if err != nil && err != ctx.Err() {
				// Log tapi jangan stop scan
				fmt.Printf("Quick phase walk error at %s: %v\n", targetPath, err)
			}
		}
	}

	// Flush sisa batch & batasi hasil akhir ke top-N.
	flushItems()
	a.pruneResults(opts.TopNCount)

	// Emit progress untuk quick phase
	a.emitEvent("scan:progress", ScanProgressEvent{
		Phase:        "quick",
		FilesScanned: filesScanned,
		BytesSeen:    bytesScanned,
		Percentage:   100,
	})

	return bytesScanned, nil
}

// runDeepPhase melakukan scan penuh drive
func (a *AppService) runDeepPhase(ctx context.Context, walker *scanner.Walker, opts StartScanOptions, rootPath string) {
	// Mulai scan penuh
	filesChan, errorsChan, err := walker.Walk(rootPath)
	if err != nil {
		a.emitEvent("scan:done", ScanDoneEvent{
			Error: fmt.Sprintf("Scan error: %v", err),
		})
		return
	}

	topN := scanner.NewTopN(opts.TopNCount)
	categorizer := scanner.NewCategorizer()
	targetBytes := a.scanTargetBytes(rootPath)

	// Throttle: progres dan batch item dikirim maksimal ~10x/detik.
	progressTicker := time.NewTicker(100 * time.Millisecond)
	defer progressTicker.Stop()

	var pendingItems []*model.Item

	flushItems := func() {
		if len(pendingItems) == 0 {
			return
		}
		a.emitEvent("scan:items", ScanItemsEvent{Items: pendingItems})
		pendingItems = nil
	}

	pruneResults := func() {
		a.pruneResults(opts.TopNCount)
	}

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

			// Ambang ukuran minimum file besar (FR-15)
			if file.SizeBytes < opts.MinFileSize {
				continue
			}

			// Add ke top-N; hanya simpan di memori jika masuk top-N (aturan #7)
			if !topN.Add(file.Path, file.Name, file.SizeBytes, file.Hidden, file.LastModUnix) {
				continue
			}

			// Categorize
			category := categorizer.Categorize(file.Path, file.Name, file.SizeBytes)

			risk := model.RiskReview
			if file.Hidden {
				risk = model.RiskHidden
			}

			// Create item (UI hanya menerima ID untuk aksi; path hanya tampilan)
			item := &model.Item{
				ID:          file.ID,
				Name:        file.Name,
				Path:        file.Path,
				Kind:        "file",
				SizeBytes:   file.SizeBytes,
				Risk:        risk,
				Category:    category,
				Hidden:      file.Hidden,
				LastModUnix: file.LastModUnix,
			}

			a.mu.Lock()
			// Jangan timpa item quick phase (yang punya Risk/Kind dari rules)
			if _, exists := a.currentResults[item.ID]; !exists {
				a.currentResults[item.ID] = item
				pendingItems = append(pendingItems, item)
			}
			a.mu.Unlock()

		case _, ok := <-errorsChan:
			if !ok {
				errorsChan = nil
			}

		case <-progressTicker.C:
			flushItems()
			pruneResults()

			files, bytes := walker.Stats()
			percentage := -1
			if targetBytes > 0 {
				percentage = int(bytes * 100 / targetBytes)
				if percentage > 99 {
					percentage = 99
				}
			}
			a.emitEvent("scan:progress", ScanProgressEvent{
				Phase:        "deep",
				FilesScanned: files,
				BytesSeen:    bytes,
				Percentage:   percentage,
			})

		case <-ctx.Done():
			a.emitEvent("scan:done", ScanDoneEvent{Cancelled: true})
			return
		}

		if filesChan == nil && errorsChan == nil {
			break scanLoop
		}
	}

	// Emit sisa batch
	flushItems()
	pruneResults()

	// Emit final stats
	_, bytes := walker.Stats()
	a.mu.Lock()
	itemCount := len(a.currentResults)
	a.mu.Unlock()

	a.emitEvent("scan:done", ScanDoneEvent{
		ItemCount: itemCount,
		TotalSize: bytes,
	})
}

// CancelScan membatalkan scan yang sedang berjalan
func (a *AppService) CancelScan() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.cancel == nil {
		return fmt.Errorf("tidak ada scan yang sedang berjalan")
	}
	a.cancel()
	return nil
}

// GetResultsOptions adalah opsi untuk GetResults
type GetResultsOptions struct {
	Category string // Filter by category: "video", "app", "doc", "cache", "other"
	Risk     string // Filter by risk: "safe", "review", "hidden", "protected"
	SortBy   string // "size", "name", "date"
	Limit    int    // Default 100
	Offset   int    // Default 0 (untuk halaman)
}

// GetResults mengembalikan items hasil scan
func (a *AppService) GetResults(opts GetResultsOptions) []*model.Item {
	a.mu.Lock()
	results := make([]*model.Item, 0, len(a.currentResults))
	for _, item := range a.currentResults {
		if opts.Category != "" && item.Category != opts.Category {
			continue
		}
		if opts.Risk != "" && string(item.Risk) != opts.Risk {
			continue
		}
		results = append(results, item)
	}
	a.mu.Unlock()

	switch opts.SortBy {
	case "name":
		sort.Slice(results, func(i, j int) bool {
			return strings.ToLower(results[i].Name) < strings.ToLower(results[j].Name)
		})
	case "date":
		sort.Slice(results, func(i, j int) bool {
			return results[i].LastModUnix > results[j].LastModUnix
		})
	default: // "size" atau kosong
		sort.Slice(results, func(i, j int) bool {
			return results[i].SizeBytes > results[j].SizeBytes
		})
	}

	if opts.Limit <= 0 {
		opts.Limit = 100
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}
	if opts.Offset >= len(results) {
		return []*model.Item{}
	}
	results = results[opts.Offset:]
	if len(results) > opts.Limit {
		results = results[:opts.Limit]
	}

	return results
}

// OpenInExplorer membuka file di Explorer. UI hanya mengirim ID, bukan path.
func (a *AppService) OpenInExplorer(itemID string) error {
	a.mu.Lock()
	item, ok := a.currentResults[itemID]
	a.mu.Unlock()

	if !ok {
		return fmt.Errorf("item tidak ditemukan: %s", itemID)
	}

	cmd := exec.Command("explorer.exe", "/select,", item.Path)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("gagal membuka Explorer: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}

// CleanProgressEvent adalah event progres pembersihan
type CleanProgressEvent struct {
	ItemID     string
	Path       string
	Status     string
	Reason     string
	FreedBytes int64
	Index      int
	Total      int
}

// CleanDoneEvent adalah event selesai pembersihan
type CleanDoneEvent struct {
	Report model.CleanReport
}

// resolveItem menerjemahkan ID dari UI menjadi Item hasil scan.
func (a *AppService) resolveItem(id string) (*model.Item, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	item, ok := a.currentResults[id]
	return item, ok
}

// PreviewClean memvalidasi apa yang akan dihapus berdasarkan ID tanpa mengubah apa pun.
func (a *AppService) PreviewClean(ids []string, mode string) model.CleanReport {
	a.cleanMu.Lock()
	defer a.cleanMu.Unlock()
	return a.cleaner.PreviewClean(ids, mode, a.resolveItem)
}

// RunClean menjalankan pembersihan berdasarkan ID item.
// mode: "recycle" (default) atau "permanent"; simulate=true tidak mengubah file.
func (a *AppService) RunClean(ids []string, mode string, simulate bool) model.CleanReport {
	a.cleanMu.Lock()
	defer a.cleanMu.Unlock()

	a.cleaner.OnProgress = func(p cleaner.Progress) {
		a.emitEvent("clean:progress", CleanProgressEvent{
			ItemID:     p.ItemID,
			Path:       p.Path,
			Status:     p.Status,
			Reason:     p.Reason,
			FreedBytes: p.FreedBytes,
			Index:      p.Index,
			Total:      p.Total,
		})
	}
	defer func() { a.cleaner.OnProgress = nil }()

	report := a.cleaner.RunClean(ids, cleaner.Options{
		Mode:     mode,
		Simulate: simulate,
	}, a.resolveItem)

	a.emitEvent("clean:done", CleanDoneEvent{Report: report})
	return report
}

// GetTestMode mengembalikan status mode uji
func (a *AppService) GetTestMode() bool {
	return a.testMode
}

// hashFilePath membuat ID opaque yang stabil untuk path file
func hashFilePath(p string) string {
	return scanner.ItemID(p)
}

// isHiddenFile mengecek apakah file tersembunyi (atribut Hidden/System Windows + dotfile)
func isHiddenFile(name, fullPath string) bool {
	return scanner.IsHidden(name, fullPath)
}
