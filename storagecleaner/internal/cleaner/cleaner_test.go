package cleaner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"storagecleaner/internal/model"
	"storagecleaner/internal/safety"
	"storagecleaner/internal/store"
)

// makeRoot membuat folder uji di dalam testdata/ proyek (aman, bukan data nyata).
func makeRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	base := filepath.Join(wd, "..", "..", "testdata")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("MkdirAll testdata: %v", err)
	}
	root, err := os.MkdirTemp(base, "cleaner-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return root
}

func writeFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("data-"+n), 0o644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func newService(root string) *Service {
	return &Service{
		Guard:  safety.NewGuardWithTestRoot(root),
		Logger: store.NewLogger(store.DataDir(root)),
	}
}

func resolverFor(items ...*model.Item) Resolver {
	m := make(map[string]*model.Item, len(items))
	for _, it := range items {
		m[it.ID] = it
	}
	return func(id string) (*model.Item, bool) {
		it, ok := m[id]
		return it, ok
	}
}

func TestSimulateDoesNotChangeFiles(t *testing.T) {
	root := makeRoot(t)
	dir := filepath.Join(root, "Temp")
	writeFiles(t, dir, "a.tmp", "b.tmp")
	item := &model.Item{ID: "id-1", Path: dir, Kind: "contents", Risk: model.RiskSafe}

	svc := newService(root)
	report := svc.RunClean([]string{"id-1"}, Options{Mode: ModePermanent, Simulate: true}, resolverFor(item))

	if !report.Simulated {
		t.Error("report harus ditandai Simulated")
	}
	if report.Deleted != 2 {
		t.Errorf("simulasi Deleted = %d, want 2", report.Deleted)
	}
	if report.FreedBytes == 0 {
		t.Error("simulasi harus menghitung FreedBytes")
	}
	for _, name := range []string{"a.tmp", "b.tmp"} {
		if !fileExists(filepath.Join(dir, name)) {
			t.Errorf("simulasi mengubah file %s", name)
		}
	}
}

func TestPreviewCleanDoesNotChangeFiles(t *testing.T) {
	root := makeRoot(t)
	dir := filepath.Join(root, "Cache")
	writeFiles(t, dir, "x.bin", "y.bin")
	item := &model.Item{ID: "id-p", Path: dir, Kind: "contents", Risk: model.RiskSafe}

	svc := newService(root)
	moved := 0
	svc.MoveToRecycleBin = func(string) error { moved++; return nil }

	report := svc.PreviewClean([]string{"id-p"}, ModeRecycle, resolverFor(item))
	if !report.Simulated {
		t.Error("preview harus Simulated")
	}
	if report.Deleted != 2 || report.FreedBytes == 0 {
		t.Errorf("preview salah hitung: %+v", report)
	}
	if moved != 0 {
		t.Errorf("preview tidak boleh memindahkan file, dipanggil %d kali", moved)
	}
	if !fileExists(filepath.Join(dir, "x.bin")) {
		t.Error("preview mengubah file")
	}
}

func TestUnknownIDRejected(t *testing.T) {
	root := makeRoot(t)
	svc := newService(root)
	report := svc.RunClean([]string{"tidak-ada"}, Options{Mode: ModePermanent}, resolverFor())
	if report.Skipped != 1 || report.Deleted != 0 {
		t.Errorf("ID tak dikenal harus skipped: %+v", report)
	}
	if len(report.Details) != 1 || !strings.Contains(report.Details[0].Reason, "tidak dikenal") {
		t.Errorf("alasan tidak jelas: %+v", report.Details)
	}
}

func TestProtectedPathRejectedEvenIfSentManually(t *testing.T) {
	root := makeRoot(t)
	svc := newService(root)
	item := &model.Item{
		ID:   "manual-protected",
		Path: `C:\Windows\System32\config\SAM`,
		Kind: "file",
		Risk: model.RiskReview, // sengaja bukan protected; guard harus tetap menolak
	}
	report := svc.RunClean([]string{"manual-protected"}, Options{Mode: ModePermanent, Simulate: true}, resolverFor(item))
	if report.Skipped != 1 || report.Deleted != 0 {
		t.Errorf("path terlindungi harus ditolak: %+v", report)
	}
	if len(report.Details) == 0 || !strings.Contains(report.Details[0].Reason, "ditolak guard") {
		t.Errorf("alasan guard tidak muncul: %+v", report.Details)
	}

	// Path di luar test-root juga harus ditolak.
	outside := &model.Item{ID: "outside", Path: filepath.Join(root, "..", "outside.txt"), Kind: "file"}
	report2 := svc.RunClean([]string{"outside"}, Options{Mode: ModePermanent, Simulate: true}, resolverFor(outside))
	if report2.Skipped != 1 {
		t.Errorf("path di luar test-root harus ditolak: %+v", report2)
	}
}

func TestLockedFileSkippedOthersDeleted(t *testing.T) {
	root := makeRoot(t)
	dir := filepath.Join(root, "Temp")
	writeFiles(t, dir, "a.tmp", "locked.tmp", "c.tmp")
	lockedPath := filepath.Join(dir, "locked.tmp")

	locked, err := windows.CreateFile(
		windows.StringToUTF16Ptr(lockedPath),
		windows.GENERIC_READ,
		0, // tanpa FILE_SHARE_DELETE: file terkunci untuk penghapusan
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		t.Fatalf("lock file: %v", err)
	}
	defer windows.CloseHandle(locked)

	item := &model.Item{ID: "contents", Path: dir, Kind: "contents", Risk: model.RiskSafe}
	svc := newService(root)
	report := svc.RunClean([]string{"contents"}, Options{Mode: ModePermanent}, resolverFor(item))

	if report.Deleted != 2 {
		t.Errorf("Deleted = %d, want 2 (%+v)", report.Deleted, report)
	}
	if report.Skipped != 1 {
		t.Errorf("Skipped = %d, want 1 (%+v)", report.Skipped, report)
	}
	if !fileExists(lockedPath) {
		t.Error("file terkunci tidak boleh terhapus")
	}
	for _, name := range []string{"a.tmp", "c.tmp"} {
		if fileExists(filepath.Join(dir, name)) {
			t.Errorf("file tidak terkunci %s harus terhapus", name)
		}
	}

	// Log aksi harus tertulis di dalam test-root.
	logPath := store.NewLogger(store.DataDir(root)).Path()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("baca log: %v", err)
	}
	if !strings.Contains(string(data), "locked.tmp") || !strings.Contains(string(data), "skipped") {
		t.Errorf("log tidak mencatat file terkunci: %s", data)
	}
}

func TestRunningProcessSkipped(t *testing.T) {
	root := makeRoot(t)
	dir := filepath.Join(root, "ChromeCache")
	writeFiles(t, dir, "f.bin")

	exe := filepath.Base(os.Args[0])
	procName := strings.TrimSuffix(exe, ".exe")
	item := &model.Item{
		ID:        "proc-item",
		Path:      filepath.Join(dir, "f.bin"),
		Kind:      "file",
		Risk:      model.RiskSafe,
		Processes: []string{procName},
	}

	svc := newService(root)
	svc.RunningProcesses = func(names []string) []string {
		// Simulasikan proses sedang berjalan secara deterministik.
		return names
	}
	report := svc.RunClean([]string{"proc-item"}, Options{Mode: ModePermanent}, resolverFor(item))
	if report.Skipped != 1 || report.Deleted != 0 {
		t.Errorf("item dengan proses berjalan harus dilewati: %+v", report)
	}
	if !strings.Contains(report.Details[0].Reason, "sedang berjalan") {
		t.Errorf("alasan proses tidak muncul: %+v", report.Details)
	}
	if !fileExists(item.Path) {
		t.Error("file tidak boleh dihapus saat proses berjalan")
	}
}

func TestRecycleModeUsesMover(t *testing.T) {
	root := makeRoot(t)
	dir := filepath.Join(root, "Cache")
	writeFiles(t, dir, "a.bin", "b.bin")

	var moved []string
	svc := newService(root)
	svc.MoveToRecycleBin = func(p string) error {
		moved = append(moved, p)
		return nil
	}

	item := &model.Item{ID: "rec", Path: dir, Kind: "contents", Risk: model.RiskSafe}
	report := svc.RunClean([]string{"rec"}, Options{Mode: ModeRecycle}, resolverFor(item))
	if report.Deleted != 2 {
		t.Errorf("Deleted = %d, want 2 (%+v)", report.Deleted, report)
	}
	if len(moved) != 2 {
		t.Errorf("mover dipanggil %d kali, want 2", len(moved))
	}
	if !fileExists(filepath.Join(dir, "a.bin")) {
		t.Error("mode recycle tidak boleh menghapus permanen (fake mover)")
	}
}

func TestInvalidModeRejected(t *testing.T) {
	root := makeRoot(t)
	svc := newService(root)
	report := svc.RunClean([]string{"x"}, Options{Mode: "hapus-semua"}, resolverFor())
	if report.Failed != 1 {
		t.Errorf("mode tidak dikenal harus gagal: %+v", report)
	}
}

func TestMultiplePathsTarget(t *testing.T) {
	root := makeRoot(t)
	d1 := filepath.Join(root, "Cache1")
	d2 := filepath.Join(root, "Cache2")
	writeFiles(t, d1, "one.tmp")
	writeFiles(t, d2, "two.tmp")
	item := &model.Item{ID: "multi", Path: d1, Paths: []string{d1, d2}, Kind: "contents", Risk: model.RiskSafe}

	svc := newService(root)
	report := svc.RunClean([]string{"multi"}, Options{Mode: ModePermanent}, resolverFor(item))
	if report.Deleted != 2 {
		t.Errorf("Deleted = %d, want 2 (%+v)", report.Deleted, report)
	}
	for _, p := range []string{filepath.Join(d1, "one.tmp"), filepath.Join(d2, "two.tmp")} {
		if fileExists(p) {
			t.Errorf("file masih ada: %s", p)
		}
	}
	// Folder target sendiri tetap ada untuk kind=contents.
	if !fileExists(d1) || !fileExists(d2) {
		t.Error("folder target kind=contents tidak boleh dihapus")
	}
}
