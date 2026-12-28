package scanner

import (
	"container/heap"
	"sync"
)

// TopN adalah min-heap untuk top-N file terbesar
type TopN struct {
	maxSize int
	heap    fileHeap
	mu      sync.Mutex
}

// fileEntry untuk heap
type fileEntry struct {
	path      string
	name      string
	sizeBytes int64
	hidden    bool
	lastModUnix int64
}

// fileHeap adalah min-heap dari fileEntry
type fileHeap []fileEntry

func (h fileHeap) Len() int           { return len(h) }
func (h fileHeap) Less(i, j int) bool { return h[i].sizeBytes < h[j].sizeBytes }
func (h fileHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *fileHeap) Push(x interface{}) {
	*h = append(*h, x.(fileEntry))
}
func (h *fileHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// NewTopN membuat TopN heap baru
func NewTopN(maxSize int) *TopN {
	return &TopN{
		maxSize: maxSize,
		heap:    make(fileHeap, 0),
	}
}

// Add menambahkan atau update entry jika melewati threshold.
// Mengembalikan true jika entry sekarang berada di top-N.
func (t *TopN) Add(path, name string, sizeBytes int64, hidden bool, lastModUnix int64) bool {
	if sizeBytes <= 0 {
		return false
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	entry := fileEntry{
		path:        path,
		name:        name,
		sizeBytes:   sizeBytes,
		hidden:      hidden,
		lastModUnix: lastModUnix,
	}

	// Jika heap belum penuh, tambahkan langsung
	if len(t.heap) < t.maxSize {
		heap.Push(&t.heap, entry)
		return true
	}

	// Jika heap penuh dan entry lebih besar dari min, replace
	if len(t.heap) > 0 && entry.sizeBytes > t.heap[0].sizeBytes {
		heap.Pop(&t.heap)
		heap.Push(&t.heap, entry)
		return true
	}

	return false
}

// Get mengembalikan copy dari heap (sorted by size desc)
func (t *TopN) Get() []fileEntry {
	t.mu.Lock()
	defer t.mu.Unlock()

	// Sort descending by size
	result := make([]fileEntry, len(t.heap))
	for i, e := range t.heap {
		result[i] = e
	}

	// Bubble sort simple (untuk n kecil)
	for i := 0; i < len(result); i++ {
		for j := i + 1; j < len(result); j++ {
			if result[j].sizeBytes > result[i].sizeBytes {
				result[i], result[j] = result[j], result[i]
			}
		}
	}

	return result
}

// Len mengembalikan jumlah entry
func (t *TopN) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.heap)
}
