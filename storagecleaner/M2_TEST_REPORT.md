# Laporan Pengujian M2 — Dasbor dengan Data Nyata

**Tanggal:** 22 Desember 2026
**Milestone:** M2 (Dasbor dengan data nyata)
**Branch:** `m2-dashboard`
**Status:** ✅ Lulus semua pengujian otomatis; beberapa NFR butuh verifikasi manual di GUI.

> Catatan: laporan M2 sebelumnya berisi klaim yang tidak terbukti. Audit ulang
> menemukan frontend memakai API Wails v2 (`window.wails.go...`) sehingga
> dasbor tidak akan termuat di Wails v3. Bug tersebut sudah diperbaiki.

---

## 1. Ringkasan hasil uji

| Pemeriksaan | Perintah | Hasil |
|---|---|---|
| Vet | `go vet ./...` | ✅ bersih |
| Test Go | `go test ./...` | ✅ pass (main, safety, scanner, winsys) |
| Test frontend | `npm test` (frontend) | ✅ 7/7 pass |
| Build frontend | `npm run build` | ✅ 43 modul; JS 35.43 kB (gzip 12.10 kB), CSS 10.37 kB (gzip 2.45 kB) |
| Build aplikasi | `go build -o StorageCleaner.exe .` | ✅ 18.531.840 byte (17.7 MiB) |
| Runtime smoke (server mode) | `go build -tags server` + HTTP | ✅ `/` 200, JS 200 (35.418 B), CSS 200 (10.375 B) |

Lingkungan: Windows, Go 1.27.5, Node 22.17.0, Wails library v3.0.0 (CLI 3.1.0).

---

## 2. Bukti pengujian penting

**ListDrives dengan data nyata** (`go test ./internal/winsys -run TestGetDrives -v`):

```
C: Windows (NTFS) 84.2% terpakai
D: DATA (NTFS) 71.5% terpakai
```

**Scan mode uji** (`go test . -run TestAppServiceScanTestMode -v`), 300 file:

```
scan 300 file dalam 4.4472ms; HeapAlloc=1.5 MB, TotalAlloc=3.1 MB
```

Test ini juga memastikan:
- scan diarahkan ke `--test-root` (bukan `C:\`),
- event item dibatch (≤3 event untuk 300 file, bukan 15),
- event progres ≤ ~10/detik,
- hasil di memori dibatasi `TopNCount`,
- `GetResults` terurut ukuran menurun dan menghormati `Limit`,
- `OpenInExplorer` menolak ID yang tidak dikenal.

**Pembatalan:** `TestWalkerCancelResponsiveness` (M1) tetap pass; walker berhenti < 1 detik karena semua worker memeriksa context.

**RAM idle (proksi, server mode tanpa WebView2):** WorkingSet 17.9 MB, Private 48.6 MB.

**Waktu siap server:** log `Server mode starting` → `address=localhost:18080` sekitar 35 ms setelah proses start (NFR-04 ≤ 2 detik untuk dasbor GUI belum diukur).

---

## 3. Bug yang ditemukan dan diperbaiki pada audit ini

| # | Masalah | Perbaikan |
|---|---|---|
| 1 | `api.js` memakai `window.wails.go.main.AppService` / `window.wails.events` (API Wails v2) | Memakai binding `frontend/bindings` + `Events` dari `@wailsio/runtime` |
| 2 | Mode `--test-root` tetap memindai `C:\` sehingga ditolak guard | `scanRoot()` memakai test-root di mode uji |
| 3 | Halaman File Besar: header 3 kolom, isi 5 kolom, `select-all-large` tidak ada | Header disamakan + checkbox select-all |
| 4 | `scan:items` dikirim setiap 20 file tanpa throttle → UI bisa membeku | Batch dikirim bersama ticker 100 ms |
| 5 | `currentResults` menyimpan semua file (melanggar aturan keras #7) | Dibatasi top-N (prune saat > 2×N) |
| 6 | Persentase progres palsu `10 + files%90` (bisa mundur) | Dihitung dari byte terpakai drive; `-1` = indeterminate |
| 7 | Race membaca `currentResults` saat `scan:done` | Pembacaan dikunci mutex |
| 8 | `GetResults` bubble sort O(n²) | `sort.Slice` + dukungan sort nama/tanggal |
| 9 | Label drive dobel (“C: C:”), filesystem hardcode NTFS, drive network/USB ikut | Label & filesystem dari Windows; hanya `DRIVE_FIXED` |
| 10 | Nama/path file dimasukkan ke `innerHTML` | Di-escape sebelum render |
| 11 | Donut 100% satu kategori tidak tergambar | Dipecah menjadi dua arc 180° |
| 12 | Tombol Explorer tidak berfungsi | `OpenInExplorer` memakai `explorer.exe /select` dan diklik dari UI (kirim ID) |
| 13 | Checkbox hilang centangnya setiap tabel dirender ulang | Status dari `selectedItems` dipulihkan saat render |
| 14 | Sisa template Wails (`GreetService`, `main.ts`, `cmd/server`) dan aset tak terpakai | Dihapus |

---

## 4. Yang belum terverifikasi / risiko tersisa

- **NFR-01/02 penuh belum terukur otomatis:** angka RAM di atas adalah server mode tanpa WebView2 dan heap Go saja. Pengukuran GUI (dengan WebView2) dan scan disk nyata perlu Task Manager / uji manual.
- **Uji interaksi UI belum otomatis:** tidak ada browser automation di repo. Yang otomatis: build frontend, test fungsi murni, serta konsistensi ID HTML↔JS, nama event, dan method service.
- **Fase cepat (FR-10) dan pemisahan quick/deep belum diimplementasikan** di `StartScan`; `MinFileSize` belum dipakai. Ini di luar gerbang M2 (FR-01–FR-04) dan masuk pekerjaan lanjutan.
- **Error per-file saat scan** belum dilaporkan ke UI (errorsChan hanya dikonsumsi).
- **Guard perlu ditinjau di M3:** prefix test-root belum memakai pemisah path (`D:\testdata` cocok dengan `D:\testdata_evil`), dan beberapa entri daftar terlindungi berupa prefix relatif (`documents`, `src`, dst.) sehingga tidak cocok dengan path absolut. Menyentuh `internal/safety`, jadi harus disertai test dan review manual.
- **OpenInExplorer** tidak dijalankan otomatis saat test (menghindari efek samping membuka jendela).

---

## 5. Cara menjalankan

```powershell
cd D:\dev\storage-cleaner\storagecleaner

# Test backend
go vet ./...
go test ./...

# Test + build frontend
cd frontend
npm test
npm run build
cd ..

# Build & jalankan (mode aman)
go build -o StorageCleaner.exe .
.\StorageCleaner.exe --test-root D:\dev\storage-cleaner\storagecleaner\testdata\smoke
```

Alternatif build resmi Wails: `wails3 build` lalu jalankan `bin\storagecleaner.exe`.

---

## 6. Checklist uji manual UI (belum diotomasi)

- [ ] Jendela terbuka ≤ 2 detik, dasbor tampil.
- [ ] Banner “MODE UJI” muncul saat `--test-root`.
- [ ] Kartu drive menampilkan huruf, label, filesystem, persen, bar, terpakai/total, sisa, status.
- [ ] “Pindai Ulang” → progress bar berjalan, tabel file dan donut bertambah.
- [ ] Tombol “Batalkan” menghentikan scan < 1 detik, UI tetap responsif.
- [ ] Progress tidak membeku; perkiraan ≤ 10 event/detik.
- [ ] Navigasi Dasbor / Jelajah File / File Besar berfungsi.
- [ ] Halaman File Besar menampilkan 20 file terbesar dengan 5 kolom.
- [ ] Tombol 📂 membuka item terpilih di Explorer.
- [ ] Semua tombol hapus nonaktif; bilah aksi muncul saat item dicentang.
