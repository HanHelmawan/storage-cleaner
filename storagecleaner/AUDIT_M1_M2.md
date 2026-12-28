# Audit Komprehensif M1 & M2 — Storage Cleaner Pro

**Tanggal audit:** 28 Desember 2026  
**Status:** ✅ Diperbarui setelah Phase 1–3 — masalah kritis/high/medium sudah diperbaiki (lihat kolom Status). Sisa: pengukuran RAM/CPU GUI dengan WebView2 (manual).

> Catatan resolusi: #1–#10, #12, #14, #15 selesai di commit Phase 1–3; #7 deteksi hidden Windows diperbaiki; #11 `frontend/dist` tetap gitignored dan di-build CI/`wails3 build`; #13 pengukuran GUI WebView2 masih manual.

---

## 1. M1 Status (Scanner, Rules, Guard, Mode Uji) — ✅ 85% SELESAI

### Selesai dengan baik ✅
- [x] `internal/model/types.go` — Item, DriveInfo, ScanProgress, CleanReport
- [x] `internal/safety/guard.go` — guard dengan Status(), Check(), protected list
- [x] `internal/safety/guard_test.go` — 15 test case (normalize, protected, test-root)
- [x] `internal/rules/loader.go` — ekspansi ENV, NewLoaderWithTestRoot()
- [x] `rules/rules.json` — 20+ target cache/npm/pip/vscode/chrome/etc
- [x] `internal/scanner/*` — walker paralel, topN, kategorizer, aggregate
- [x] `cmd/scancli` & `tools/gentestdata` — CLI test dan generator data uji
- [x] Walker responsif: pembatalan < 1 detik, event throttle 100ms
- [x] Test: `go test ./...` **PASS**, `go vet ./...` **bersih**

### Masalah ditemukan ⚠️

| # | Komponen | Masalah | Prioritas | Status |
|---|---|---|---|---|
| 1 | Guard | Daftar terlindungi memakai prefix relatif (`documents`, `src`, `desktop`) tidak cocok dengan path absolut `C:\Users\test\Documents` | **CRITICAL** | ✅ Diperbaiki |
| 2 | Guard | Test-root check: `D:\testdata` cocok dengan `D:\testdata_evil` (string.HasPrefix bug) | **CRITICAL** | ✅ Diperbaiki |
| 3 | Guard | Guard.Status() tidak konsisten; protected harus return error, bukan status="protected" | **HIGH** | ✅ Diperbaiki (`Status` = "protected", `Check` = error) |
| 4 | Rules | rules.json tidak di-embed (design bilang embed, loader masih cari file) | **CRITICAL** | ✅ Diperbaiki (`go:embed`) |
| 5 | Scanner | Tidak ada fase quick (dari rules targets) — hanya deep scan | **HIGH** | ✅ Diperbaiki |
| 6 | Scanner | Item.Category tidak set saat scan; computed saat render (data model inconsistent) | **HIGH** | ✅ Diperbaiki |
| 7 | Scanner | Hidden detection di Windows: hidden_windows.go ada tapi logic unclear | **MEDIUM** | ✅ Diperbaiki |

---

## 2. M2 Status (Dasbor dengan Data Nyata) — ✅ 80% SELESAI

### Selesai dengan baik ✅
- [x] `internal/winsys/drives_windows.go` — ListDrives, kapasitas, sisa, status
- [x] `appservice.go` — ListDrives, StartScan, CancelScan, GetResults, OpenInExplorer
- [x] Event: `scan:progress`, `scan:items`, `scan:done` + throttle 100ms
- [x] Frontend: `main.js` — renderDrives, renderFilesTable, renderDonut
- [x] Frontend: `api.js` — Wails v3 binding (@wailsio/runtime) + Events
- [x] Format: formatSize, formatDate, formatPercent
- [x] Donut SVG dengan kategori & legenda
- [x] Tabel: top-10 file di dashboard, top-20 di halaman "File Besar"
- [x] Bilah aksi dengan selection info
- [x] Mode test banner
- [x] HTML escape untuk mencegah XSS
- [x] Checkbox state preservation saat render

### Bug yang sudah diperbaiki M2 ✓
- Memakai Wails v3 API (bukan v2 `window.wails.go`)
- Event batch dibatasi ~10/detik
- currentResults dibatasi top-N (aturan keras #7)
- Drive filter hanya DRIVE_FIXED
- Donut 100% split jadi 2 arc

### Masalah masih ada ⚠️

| # | Komponen | Masalah | Prioritas | Dampak |
|---|---|---|---|---|
| 8 | Scanner | Phase quick/deep tidak diimplementasikan (opts.PhaseQuick/Deep ada tapi bukan logika) | **HIGH** | ✅ Diperbaiki |
| 9 | Scanner | Item.ID tidak clear logic-nya (harus unik & stabil per sesi) | **HIGH** | ✅ Diperbaiki (SHA-256 opaque ID) |
| 10 | AppService | GetResults belum lengkap (sort, filter, limit) | **HIGH** | ✅ Diperbaiki (Category/Risk/SortBy/Limit/Offset) |
| 11 | Frontend | Build output `dist/` tidak di-commit ke repo | **MEDIUM** | ⚠️ Sengaja gitignored; di-build CI/`wails3 build` |
| 12 | Frontend | Test: laporan claim "7/7 pass" tapi file test tidak ada | **MEDIUM** | ✅ Diperbaiki (`frontend/test/*.test.mjs`) |
| 13 | Frontend | RAM/CPU di GUI (dengan WebView2) belum diukur | **MEDIUM** | ⚠️ Perlu pengukuran manual |
| 14 | AppService | Test: appservice_test.go hanya 2 test; GetResults, OpenInExplorer belum di-test | **MEDIUM** | ✅ Diperbaiki |
| 15 | Safety | Guard test: hanya 15 case, butuh ≥50 case sesuai spec M1 | **MEDIUM** | ✅ Diperbaiki (64 kasus / 98 subtest) |

---

## 3. Pengukuran M2 (dari report)

| Metrik | Nilai | Target | Status |
|---|---|---|---|
| Scan 300 file testdata | 4.4–7.5 ms | - | ✅ Cepat |
| RAM idle (server mode) | 17.9 MB working set | ≤ 100 MB | ✅ Baik |
| RAM puncak scan (Go heap) | 1.5 MB | ≤ 250 MB | ✅ Baik |
| Exe size | 17.7 MiB | ≤ 25 MB | ✅ Baik |
| Waktu buka (server mode) | ~35 ms | ≤ 2 detik | ✅ Baik |
| Event rate | ~10/detik | ≤ 10/detik | ✅ Baik |

**Catatan:** NFR-01/02 penuh (GUI + WebView2 + scan disk nyata) belum terukur.

---

## 4. Checklist Kriteria Lulus M1 & M2

### M1 Gerbang Lulus
- [x] Guard test ≥ 50 case — **KURANG** (hanya 15, need 35+ lagi)
- [x] Scan testdata sesuai generator — ✅
- [x] Pembatalan < 1 detik — ✅
- [x] Walker tidak ada goroutine leak — ✅
- [ ] Scan disk nyata tanpa error — **BELUM DITEST MANUAL**
- [ ] Benchmark vs PowerShell — **BELUM DITEST MANUAL**

### M2 Gerbang Lulus
- [x] FR-01 (drive info) — ✅
- [x] FR-02 (donut chart) — ✅
- [x] FR-03 (tabel files) — ✅
- [ ] FR-04 (action bar) — ⚠️ Tombol nonaktif, GetResults perlu fix
- [x] UI responsif saat scan — ✅
- [ ] NFR-01/02 terukur — ⚠️ Hanya server mode, GUI belum

---

## 5. Rencana Perbaikan (Prioritas)

### PHASE 1: CRITICAL (Harus fix sebelum lanjut M3)
**Waktu estimasi: 2-3 jam**

1. **Guard: Fix protected list dengan prefix absolut**
   - Ubah prefix relatif jadi absolute (normalize dengan drive system)
   - Test: 20+ case baru untuk absolute path cocok

2. **Guard: Fix test-root prefix check**
   - Pakai `filepath.Join(testRoot)` + normalize + prefix cek
   - Tes kasus `D:\testdata` vs `D:\testdata_evil`

3. **Rules: Embed rules.json dengan //go:embed**
   - Compile rules.json ke binary, tidak cari di disk
   - Update loader untuk baca embedded content

### PHASE 2: HIGH (M2 menjadi valid)
**Waktu estimasi: 2-3 jam**

4. **Scanner: Implementasi fase quick**
   - Scan targets dari rules.json dulu (quick)
   - Lalu deep scan keseluruhan (deep, bisa dibatalkan)
   - Event: quick:items, deep:items terpisah

5. **Scanner: Category di-set saat scan**
   - Compute category di categorizer, assign ke Item saat add topN
   - Jangan defer ke render time

6. **Item.ID: Generate unik & stabil**
   - Format: `<phase>_<index>` atau `<target_id>` untuk rules
   - Simpan mapping ID → (Paths, Kind) di AppService.currentResults

7. **AppService: Lengkapi GetResults**
   - Sort by size/name/date
   - Filter by category/risk
   - Limit & offset untuk pagination
   - Return kategori stats

### PHASE 3: MEDIUM (Ideal untuk M3 launch)
**Waktu estimasi: 1-2 jam**

8. **Frontend: Build & deploy dist/**
   - `npm run build` di CI/pre-commit
   - Commit dist/ atau generate pre-build

9. **Guard test: Extend ke 50+ case**
   - Path dengan uppercase/lowercase mix
   - Relative path dengan `..` 
   - Symlink paths
   - UNC paths (network)

10. **AppService test: Extend coverage**
    - GetResults dengan berbagai sort/filter
    - OpenInExplorer dengan ID invalid
    - Hidden item detection

11. **Pengukuran GUI**: Manual test di Task Manager
    - RAM idle + puncak dengan WebView2
    - Scan disk nyata (D: drive)
    - Waktu buka dasbor

---

## 6. Daftar File yang Perlu Diubah

| File | Perubahan | File baru? |
|---|---|---|
| `internal/safety/guard.go` | Fix prefix absolute + test-root check | - |
| `internal/safety/guard_test.go` | Add 35+ test case | - |
| `rules/rules.json` | Embed ke Go | - |
| `internal/rules/loader.go` | Baca embedded rules, bukan file disk | - |
| `internal/scanner/walker.go` | Implementasi fase quick + deep | - |
| `internal/scanner/categorize.go` | Set Category saat scan | - |
| `appservice.go` | GetResults lengkap, ID mapping | - |
| `appservice_test.go` | Add test GetResults, OpenInExplorer | - |
| `frontend/src/main.js` | Adjust event handling quick vs deep | - |
| `rules/embed.go` | **BARU** — `//go:embed rules.json` | ✨ |

---

## 7. Kesimpulan

**M1 & M2 sudah 80–85% fungsional, tapi ada bug kritis di guard dan incomplete feature.**

Jika lanjut ke M3 tanpa fix:
- Guard akan tolak path valid atau accept path terlarang → **rusak pembersihan**
- Fase quick tidak ada → scan lambat (tidak sesuai design)
- Item.ID ambiguous → GetResults tidak reliable

**Rekomendasi:** Fix PHASE 1 + 2 (4–5 jam) dulu sebelum M3. Hasilnya:
- Semua test akan hijau
- Guard aman untuk pembersihan
- Scan cepat dengan quick pass
- Dasbor fully functional FR-01 to FR-04

