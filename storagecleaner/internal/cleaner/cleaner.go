package cleaner

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"storagecleaner/internal/model"
	"storagecleaner/internal/safety"
	"storagecleaner/internal/store"
	"storagecleaner/internal/winsys"
)

const (
	ModeRecycle   = "recycle"
	ModePermanent = "permanent"
)

// Resolver menerjemahkan ID item (dari UI) menjadi Item hasil scan.
// UI tidak pernah mengirim path mentah.
type Resolver func(id string) (*model.Item, bool)

// Options adalah opsi RunClean.
type Options struct {
	Mode     string // "recycle" (default) atau "permanent"
	Simulate bool   // true = hitung saja, ubah nol file
}

// Progress melaporkan kemajuan pembersihan per item/file.
type Progress struct {
	ItemID     string
	Path       string
	Status     string
	Reason     string
	FreedBytes int64
	Index      int
	Total      int
}

// Service menjalankan pratinjau dan pembersihan.
type Service struct {
	Guard            *safety.Guard
	Logger           *store.Logger
	MoveToRecycleBin func(path string) error
	RunningProcesses func(names []string) []string
	OnProgress       func(Progress)
}

func (s *Service) mover() func(string) error {
	if s.MoveToRecycleBin != nil {
		return s.MoveToRecycleBin
	}
	return winsys.MoveToRecycleBin
}

func (s *Service) procs() func([]string) []string {
	if s.RunningProcesses != nil {
		return s.RunningProcesses
	}
	return winsys.RunningProcesses
}

func normalizeMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return ModeRecycle, nil
	}
	if m != ModeRecycle && m != ModePermanent {
		return "", fmt.Errorf("mode tidak dikenal: %s", mode)
	}
	return m, nil
}

// validateItem memvalidasi ulang item saat eksekusi: guard, status terlindungi,
// dan proses yang sedang berjalan (FR-23, FR-24).
func (s *Service) validateItem(item *model.Item) (paths []string, skipReason string) {
	if item == nil {
		return nil, "item kosong"
	}
	if item.Risk == model.RiskProtected {
		return nil, "item terlindungi"
	}
	paths = item.Paths
	if len(paths) == 0 && item.Path != "" {
		paths = []string{item.Path}
	}
	if len(paths) == 0 {
		return nil, "path kosong"
	}
	for _, p := range paths {
		if s.Guard == nil {
			return nil, "guard tidak tersedia"
		}
		if err := s.Guard.Check(p); err != nil {
			return nil, fmt.Sprintf("ditolak guard: %v", err)
		}
	}
	if len(item.Processes) > 0 {
		if running := s.procs()(item.Processes); len(running) > 0 {
			return nil, fmt.Sprintf("aplikasi sedang berjalan: %s", strings.Join(running, ", "))
		}
	}
	return paths, ""
}

// sizeOf menghitung total ukuran file pada path (file atau folder).
func sizeOf(path string) int64 {
	info, err := os.Lstat(path)
	if err != nil {
		return 0
	}
	if !info.IsDir() {
		return info.Size()
	}
	var total int64
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// PreviewClean memvalidasi item berdasarkan ID dan menghitung apa yang akan
// dihapus tanpa mengubah apa pun.
func (s *Service) PreviewClean(ids []string, mode string, resolve Resolver) model.CleanReport {
	m, err := normalizeMode(mode)
	if err != nil {
		return model.CleanReport{
			Simulated: true,
			Failed:    len(ids),
			Details:   []model.CleanDetail{{Status: "failed", Reason: err.Error()}},
		}
	}
	return s.run(ids, Options{Mode: m, Simulate: true}, resolve, true)
}

// RunClean menjalankan pembersihan berdasarkan ID. Saat Simulate=true tidak ada
// file yang diubah.
func (s *Service) RunClean(ids []string, opts Options, resolve Resolver) model.CleanReport {
	m, err := normalizeMode(opts.Mode)
	if err != nil {
		return model.CleanReport{
			Simulated: opts.Simulate,
			Failed:    len(ids),
			Details:   []model.CleanDetail{{Status: "failed", Reason: err.Error()}},
		}
	}
	opts.Mode = m
	return s.run(ids, opts, resolve, false)
}

func (s *Service) run(ids []string, opts Options, resolve Resolver, preview bool) model.CleanReport {
	report := model.CleanReport{Simulated: opts.Simulate || preview, Mode: opts.Mode}
	successStatus := "success"
	if report.Simulated {
		successStatus = "simulated"
	}

	emit := func(p Progress) {
		if s.OnProgress != nil {
			s.OnProgress(p)
		}
	}
	logf := func(format string, args ...any) {
		if s.Logger != nil {
			_ = s.Logger.Logf(format, args...)
		}
	}

	addDetail := func(index int, id, path, status, reason string, freed int64) {
		report.Details = append(report.Details, model.CleanDetail{
			ItemID: id,
			Path:   path,
			Status: status,
			Reason: reason,
		})
		switch status {
		case "success":
			report.Deleted++
			report.FreedBytes += freed
		case "simulated":
			report.Deleted++
			report.FreedBytes += freed
		case "failed":
			report.Failed++
		default:
			report.Skipped++
		}
		if !preview {
			logf("mode=%s simulate=%v status=%s id=%s path=%q reason=%q freed=%d",
				opts.Mode, report.Simulated, status, id, path, reason, freed)
		}
		emit(Progress{
			ItemID:     id,
			Path:       path,
			Status:     status,
			Reason:     reason,
			FreedBytes: freed,
			Index:      index + 1,
			Total:      len(ids),
		})
	}

	for i, id := range ids {
		item, ok := resolve(id)
		if !ok || item == nil {
			addDetail(i, id, "", "skipped", "ID tidak dikenal", 0)
			continue
		}
		paths, reason := s.validateItem(item)
		if reason != "" {
			addDetail(i, id, item.Path, "skipped", reason, 0)
			continue
		}

		// Item bisa punya beberapa path (target multi-path).
		for _, p := range paths {
			s.cleanPath(i, item, p, opts, report.Simulated, successStatus, preview, addDetail, logf)
		}
	}

	if !preview {
		logf("SELESAI mode=%s simulate=%v deleted=%d skipped=%d failed=%d freed=%d",
			opts.Mode, report.Simulated, report.Deleted, report.Skipped, report.Failed, report.FreedBytes)
	}
	return report
}

func (s *Service) cleanPath(
	index int,
	item *model.Item,
	path string,
	opts Options,
	simulated bool,
	successStatus string,
	preview bool,
	addDetail func(index int, id, path, status, reason string, freed int64),
	logf func(format string, args ...any),
) {
	kind := item.Kind
	if kind == "" {
		kind = "file"
	}
	info, statErr := os.Lstat(path)

	switch kind {
	case "file":
		if statErr != nil {
			addDetail(index, item.ID, path, "skipped", "file tidak ditemukan", 0)
			return
		}
		size := info.Size()
		if simulated {
			addDetail(index, item.ID, path, successStatus, "", size)
			return
		}
		var err error
		if opts.Mode == ModeRecycle {
			err = s.mover()(path)
		} else {
			err = os.Remove(path)
		}
		if err != nil {
			addDetail(index, item.ID, path, "skipped", removalReason(err), 0)
			return
		}
		addDetail(index, item.ID, path, "success", "", size)

	case "folder":
		if statErr != nil {
			addDetail(index, item.ID, path, "skipped", "folder tidak ditemukan", 0)
			return
		}
		size := sizeOf(path)
		if simulated {
			addDetail(index, item.ID, path, successStatus, "", size)
			return
		}
		var err error
		if opts.Mode == ModeRecycle {
			err = s.mover()(path)
		} else {
			err = os.RemoveAll(path)
		}
		if err != nil {
			addDetail(index, item.ID, path, "skipped", removalReason(err), 0)
			return
		}
		addDetail(index, item.ID, path, "success", "", size)

	case "contents":
		if statErr != nil || !info.IsDir() {
			addDetail(index, item.ID, path, "skipped", "folder tidak ditemukan", 0)
			return
		}
		s.cleanContents(index, item, path, opts, simulated, successStatus, addDetail, logf)

	case "recyclebin":
		if simulated {
			addDetail(index, item.ID, path, successStatus, "", 0)
			return
		}
		if err := winsys.EmptyRecycleBin(path); err != nil {
			addDetail(index, item.ID, path, "failed", err.Error(), 0)
			return
		}
		addDetail(index, item.ID, path, "success", "", 0)

	default:
		addDetail(index, item.ID, path, "failed", fmt.Sprintf("jenis item tidak dikenal: %s", kind), 0)
	}
}

// cleanContents membersihkan isi folder tanpa menghapus folder itu sendiri.
// File terkunci dilewati dan dilaporkan; file lain tetap dibersihkan.
func (s *Service) cleanContents(
	index int,
	item *model.Item,
	dir string,
	opts Options,
	simulated bool,
	successStatus string,
	addDetail func(index int, id, path, status, reason string, freed int64),
	logf func(format string, args ...any),
) {
	if opts.Mode == ModeRecycle {
		entries, err := os.ReadDir(dir)
		if err != nil {
			addDetail(index, item.ID, dir, "skipped", fmt.Sprintf("baca folder: %v", err), 0)
			return
		}
		for _, e := range entries {
			child := filepath.Join(dir, e.Name())
			size := sizeOf(child)
			if simulated {
				addDetail(index, item.ID, child, successStatus, "", size)
				continue
			}
			if err := s.mover()(child); err != nil {
				addDetail(index, item.ID, child, "skipped", removalReason(err), 0)
				continue
			}
			addDetail(index, item.ID, child, "success", "", size)
		}
		return
	}

	// Mode permanen: hapus file satu per satu agar file terkunci tidak
	// menggagalkan seluruh folder.
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p == dir {
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, p)
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		size := info.Size()
		if simulated {
			addDetail(index, item.ID, p, successStatus, "", size)
			return nil
		}
		if rmErr := os.Remove(p); rmErr != nil {
			addDetail(index, item.ID, p, "skipped", removalReason(rmErr), 0)
			return nil
		}
		addDetail(index, item.ID, p, "success", "", size)
		return nil
	})

	// Hapus folder kosong dari yang terdalam.
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
}

func removalReason(err error) string {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "used by another process") ||
		strings.Contains(msg, "sharing violation") ||
		strings.Contains(msg, "access is denied") ||
		strings.Contains(msg, "permission denied") ||
		strings.Contains(msg, "being used") {
		return "file terkunci atau tidak dapat diakses: " + err.Error()
	}
	return err.Error()
}
