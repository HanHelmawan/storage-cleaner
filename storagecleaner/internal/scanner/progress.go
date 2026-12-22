package scanner

import (
	"sync"
	"time"
)

// ProgressTracker melacak progres scan dengan throttle
type ProgressTracker struct {
	mu              sync.Mutex
	filesScanned    int64
	bytesSeen       int64
	currentDir      string
	phase           string // "quick" atau "deep"
	done            bool
	cancelled       bool
	startTime       time.Time
	lastReportTime  time.Time
	throttleDur     time.Duration
}

// NewProgressTracker membuat tracker baru
func NewProgressTracker(throttleDur time.Duration) *ProgressTracker {
	if throttleDur == 0 {
		throttleDur = 100 * time.Millisecond
	}
	return &ProgressTracker{
		throttleDur:    throttleDur,
		startTime:      time.Now(),
		lastReportTime: time.Now(),
		phase:          "quick",
	}
}

// RecordFile mencatat 1 file diproses
func (pt *ProgressTracker) RecordFile(sizeBytes int64, currentDir string) {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	pt.filesScanned++
	pt.bytesSeen += sizeBytes
	pt.currentDir = currentDir
}

// RecordFiles mencatat N file sekaligus
func (pt *ProgressTracker) RecordFiles(count int64, totalBytes int64, currentDir string) {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	pt.filesScanned += count
	pt.bytesSeen += totalBytes
	pt.currentDir = currentDir
}

// SetPhase mengubah fase (quick -> deep)
func (pt *ProgressTracker) SetPhase(phase string) {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	pt.phase = phase
}

// SetDone menandai scan selesai
func (pt *ProgressTracker) SetDone() {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	pt.done = true
}

// SetCancelled menandai scan dibatalkan
func (pt *ProgressTracker) SetCancelled() {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	pt.cancelled = true
	pt.done = true
}

// ShouldReport mengembalikan true jika sudah waktunya lapor progress
func (pt *ProgressTracker) ShouldReport() bool {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	now := time.Now()
	if now.Sub(pt.lastReportTime) >= pt.throttleDur {
		pt.lastReportTime = now
		return true
	}
	return false
}

// Snapshot mengembalikan snapshot progress saat ini
func (pt *ProgressTracker) Snapshot() (filesScanned, bytesSeen int64, phase, currentDir string, done, cancelled bool) {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	return pt.filesScanned, pt.bytesSeen, pt.phase, pt.currentDir, pt.done, pt.cancelled
}

// Elapsed mengembalikan durasi sejak start
func (pt *ProgressTracker) Elapsed() time.Duration {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	return time.Since(pt.startTime)
}
