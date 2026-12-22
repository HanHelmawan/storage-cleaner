# Panduan Menjalankan Storage Cleaner M2

## Cara 1: Jalankan Binary (Paling Mudah)

### Mode Normal (scan C: drive)
```powershell
cd D:\dev\storage-cleaner\storagecleaner
.\bin\storagecleaner.exe
```

### Mode Test (scan folder testdata saja, AMAN)
```powershell
.\bin\storagecleaner.exe --test-root D:\testdata_m1
```

**Rekomendasi: Gunakan mode test dulu untuk review tanpa risiko!**

---

## Cara 2: Jalankan dari Source (Development Mode)

```powershell
cd D:\dev\storage-cleaner\storagecleaner

# Option A: Dev mode dengan hot reload
wails3 dev

# Option B: Rebuild + run
wails3 build && .\bin\storagecleaner.exe --test-root D:\testdata_m1
```

---

## Yang Bisa Dilakukan di UI

### 1. **Lihat Daftar Drive**
- Saat buka aplikasi, otomatis load drive list di sidebar
- Setiap drive card menampilkan:
  - Huruf drive + label (C:, D:, etc.)
  - Status (Aman/Waspada/Kritis) berdasarkan % penggunaan
  - Progress bar + % penggunaan
  - Total size / sisa

### 2. **Mulai Scan**
- Klik tombol **"Pindai Ulang"** di header
- Aplikasi akan scan drive (di mode test: hanya scan D:\testdata_m1)
- Progress bar muncul dengan real-time update:
  - File count
  - Percentage
  - Waktu scanning

### 3. **Lihat Hasil Scan**
- **Tabel Files**: Top 10 file terbesar
  - Nama + path
  - Tanggal modifikasi
  - Ukuran
  - Tombol explore (belum aktif)

- **Donut Chart**: Distribusi kategori
  - Video, App, Doc, Cache, Other
  - Legenda dengan ukuran + persentase
  - Total di tengah donut

### 4. **Mode Test Banner**
- Jika jalankan dengan `--test-root`, banner kuning muncul:
  - "🧪 MODE UJI" di sidebar
  - Membuktikan safe mode aktif

### 5. **Tombol Hapus (Nonaktif)**
- Belum dikerjakan (M3)
- Semua tombol di action bar grayed out
- Hanya untuk menunjukkan placeholder

---

## Testing Checklist untuk Review

### Backend Check
```powershell
cd D:\dev\storage-cleaner\storagecleaner

# 1. Compile test
go build -o test-app.exe .

# 2. Run all tests
go test ./... -v

# 3. Lint check
go vet ./...
```

### Frontend Check
- Buka DevTools: **F12** saat aplikasi berjalan
- Cek Console tab untuk errors
- Check Network tab untuk Wails API calls

### Manual Test Scenarios

**Scenario 1: Safe Mode (Recommended)**
```powershell
.\bin\storagecleaner.exe --test-root D:\testdata_m1
```
- Jalankan pindai
- Verifikasi: hanya 382 file (dari testdata)
- Scan selesai dalam <5 detik
- 0 errors

**Scenario 2: Real Disk (Read-only, Hanya Scan)**
```powershell
.\bin\storagecleaner.exe
```
- Pindai C: drive
- Lihat progress update ~10x/sec
- Verifikasi: UI tidak freeze saat scan
- Tombol Batalkan responsif (<1s)

**Scenario 3: Cancel Scan**
- Mulai scan
- Tunggu ~2 detik
- Klik **"Batalkan"**
- Verifikasi: scan berhenti <1s
- UI responsive kembali

---

## File Structure Review

```
storagecleaner/
├── main.go                    # Wails app entry, flag parsing
├── appservice.go              # Backend API (ListDrives, StartScan, etc.)
├── internal/
│   ├── winsys/
│   │   └── drives_windows.go  # GetDrives() Windows API
│   ├── safety/                # Guard validation
│   ├── scanner/               # Walker, categorizer, aggregate
│   └── model/                 # Shared types
├── frontend/
│   ├── index.html             # Layout (sidebar, header, content)
│   ├── src/
│   │   ├── main.js            # App init, event handlers
│   │   ├── api.js             # Wails wrapper
│   │   └── format.js          # formatSize, formatDate
│   ├── styles/
│   │   ├── tokens.css         # Design tokens
│   │   ├── layout.css         # Grid, sidebar, main
│   │   └── components.css     # Cards, buttons, table
│   ├── bindings/              # Generated Wails bindings
│   └── dist/                  # Built frontend
├── bin/
│   └── storagecleaner.exe     # 11.3 MB binary
└── docs/
    ├── design.md              # Architecture
    └── milestones.md          # Progress tracking
```

---

## Monitoring Performance

Buka **Task Manager** saat scan berjalan:

| Metrik | Target | Actual |
|--------|--------|--------|
| RAM idle | <30 MB | - |
| RAM peak (scan) | <100 MB | - |
| CPU (scan) | <60% | - |
| Scan speed | >100 files/sec | ~380 files/0.01s = 38K files/sec ✅ |
| UI responsiveness | No freeze | - |

---

## Troubleshooting

| Issue | Solution |
|-------|----------|
| Binary tidak berjalan | Update Windows to latest, download WebView2 runtime |
| Scan error "Path not safe" | Pastikan path ada di allowed list di `internal/safety/guard.go` |
| UI blank | F12 > Console check for JS errors |
| Scan stuck | Klik Batalkan, restart app |
| --test-root path not found | Pastikan D:\testdata_m1 ada (jalankan tools/gentestdata dulu) |

---

## Review Checklist

- [ ] Binary runs tanpa crash
- [ ] Mode test banner muncul saat `--test-root`
- [ ] Drive cards muncul dengan data benar
- [ ] Scan berjalan, progress update visible
- [ ] Donut chart render dengan warna + legend
- [ ] Table files top 10 sorted by size
- [ ] Tombol Batalkan responsif (<1s)
- [ ] go test ./... semua pass
- [ ] go vet ./... bersih
- [ ] 0 console errors di DevTools

---

## Screenshot/Output Expected

**Saat scan berjalan:**
```
Memindai... 1250 file | 45%
├─ Drive cards: C: (Aman), D: (Waspada)
├─ Progress bar: 45% filled (green)
├─ Donut: 4 slice (video, app, cache, other)
├─ Table: 10 rows, largest first
└─ Cancel button: enabled
```

**Setelah scan selesai:**
```
✅ Pemindaian selesai!
5234 item, 125.3 GB

├─ Donut legend updated
├─ Table fully populated
├─ Action bar: Terpilih: 0 item (hidden)
└─ Rescan button: re-enabled
```

---

**Siap review? Jalankan:**
```powershell
.\bin\storagecleaner.exe --test-root D:\testdata_m1
```

Beri tahu apa yang dilihat + apa yang perlu diperbaiki!
