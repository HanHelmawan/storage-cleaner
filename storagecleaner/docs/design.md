# Design — Storage Cleaner Pro (Windows)

| | |
|---|---|
| **Versi dokumen** | 0.1 |
| **Tanggal** | 20 Desember 2026 |
| **Dokumen terkait** | `prd.md`, `milestones.md` |
| **Stack** | Go (≥ 1.26) + Wails v3 (pin `v3.0.0`) + frontend vanilla HTML/CSS/JS |

---

## 1. Prinsip desain

1. **Ringan dulu:** tanpa framework JS berat, tanpa pustaka chart, tanpa C/C++ toolchain, tanpa service latar belakang.
2. **Aman dulu:** semua keputusan penghapusan diambil dan divalidasi di core Go, bukan di UI.
3. **Satu lintasan:** disk dilintasi sekali untuk semua kebutuhan analitik.
4. **Responsif:** scan di goroutine terpisah, progres di-throttle, selalu bisa dibatalkan.
5. **Aturan sebagai data:** daftar target pembersihan ada di `rules.json`, bukan di kode.

## 2. Pilihan teknologi

| Lapisan | Pilihan | Alasan |
|---|---|---|
| Bahasa core | Go ≥ 1.26 | Kompilasi cepat, binary kecil, konkurensi mudah, toolchain ringan |
| Kerangka desktop | Wails v3.0.0 (stabil) | Memakai WebView2 bawaan Windows, bukan browser terbundel |
| UI | HTML + CSS (variabel) + JS modul ES | Tanpa `node_modules` berat; mockup mudah ditiru |
| Chart | SVG buatan sendiri (donut, bar) | Tanpa dependensi |
| Penyimpanan | File JSON di `%LOCALAPPDATA%\StorageCleanerPro\` | Cukup untuk v1; pertimbangkan SQLite murni-Go (`modernc.org/sqlite`) jika cache membesar |
| API Windows | `golang.org/x/sys/windows` | Tanpa CGO |

> Catatan versi: Wails v3 mensyaratkan Go 1.26+; pin versi persis di `go.mod` dan di perintah instal agar build konsisten. Jika bagian template (`wails3 init -t ...`) atau perintah berbeda dari dokumen ini, ikuti `wails3 doctor` dan dokumentasi resmi.

## 3. Arsitektur

```
┌────────────────────────── Frontend (WebView2) ──────────────────────────┐
│ views/: dashboard, quick-clean, big-files, explorer, history, settings   │
│ components/: drive-card, donut, file-table, action-bar, risk-badge       │
│ state.js (store sederhana) · api.js (pembungkus pemanggilan Go + event)  │
└───────────────▲───────────────────────────────────────┬─────────────────┘
        event progres/hasil                      panggilan service
┌───────────────┴───────────────────────────────────────▼─────────────────┐
│ Go: AppService (diekspos ke UI)                                          │
│   ├─ internal/scanner   walker paralel, agregasi, top-N, kategori        │
│   ├─ internal/rules     muat rules.json (embed), ekspansi %ENV%          │
│   ├─ internal/safety    guard: daftar terlarang, normalisasi path        │
│   ├─ internal/cleaner   hapus/Recycle Bin, simulasi, laporan             │
│   ├─ internal/winsys    drive, proses, prioritas thread, Recycle Bin     │
│   ├─ internal/store     riwayat, pengaturan, cache hasil (JSON)          │
│   └─ internal/model     tipe data bersama                                │
└──────────────────────────────────────────────────────────────────────────┘
```

## 4. Struktur proyek

```
storage-cleaner/
├─ AGENTS.md                  # aturan untuk agent Antigravity
├─ docs/
│  ├─ prd.md
│  └─ design.md
├─ main.go                    # bootstrap aplikasi & jendela
├─ appservice.go              # service yang diekspos ke frontend
├─ rules/
│  └─ rules.json              # target pembersihan (di-embed)
├─ internal/
│  ├─ model/        types.go
│  ├─ rules/        loader.go, expand.go
│  ├─ safety/       guard.go, protected.go
│  ├─ scanner/      walker.go, aggregate.go, topn.go, categorize.go, progress.go
│  ├─ cleaner/      cleaner.go, report.go
│  ├─ winsys/       drives_windows.go, procs_windows.go,
│  │                priority_windows.go, recyclebin_windows.go
│  └─ store/        history.go, settings.go, cache.go
├─ frontend/
│  ├─ index.html
│  ├─ src/          main.js, state.js, api.js, format.js, views/, components/
│  └─ styles/       tokens.css, layout.css, components.css
├─ cmd/scancli/               # CLI kecil untuk uji & benchmark scanner (tanpa GUI)
├─ tools/gentestdata/         # pembuat data uji (di luar build aplikasi)
├─ testdata/                  # hasil generator (file dummy), bukan data nyata
├─ reference/legacy-powershell/  # skrip lama, HANYA BACAAN (jangan dijalankan)
├─ .github/workflows/ci.yml   # go vet + go test di windows-latest
├─ build/                     # konfigurasi build/ikon/manifest bawaan Wails
└─ go.mod
```

Struktur bawaan hasil `wails3 init` boleh berbeda sedikit; sesuaikan dengan memindahkan, bukan menulis ulang.

## 5. Model data (Go)

```go
type Risk string // "safe" | "review" | "hidden" | "protected"

type DriveInfo struct {
    Letter      string  // "C"
    Label       string
    FileSystem  string  // "NTFS"
    TotalBytes  int64
    UsedBytes   int64
    FreeBytes   int64
    UsedPercent float64
    Status      string  // "ok" | "warning" | "critical"
}

type Item struct {
    ID          string   // ID stabil untuk sesi scan ini; dipakai UI
    Name        string
    Path        string   // hanya untuk ditampilkan; UI tidak mengirimnya balik
    Paths       []string // untuk target multi-path
    Kind        string   // "contents" | "file" | "folder" | "recyclebin"
    SizeBytes   int64
    Risk        Risk
    Category    string   // video | app | doc | cache | other
    Hidden      bool
    LastModUnix int64
    Note        string   // penjelasan awam
    Processes   []string // proses yang harus tertutup
    NeedsAdmin  bool
}

type ScanProgress struct {
    Phase        string // "quick" | "deep"
    FilesScanned int64
    BytesSeen    int64
    CurrentDir   string
    Done         bool
    Cancelled    bool
}

type CleanReport struct {
    Simulated bool
    FreedBytes int64
    Deleted, Skipped, Failed int
    Details   []CleanDetail
}
```

## 6. API antara UI dan Go

**Service (UI → Go)**

| Method | Fungsi |
|---|---|
| `ListDrives()` | Daftar drive fixed + ringkasan |
| `StartScan(opts)` | Mulai scan (fase cepat lalu mendalam); kembali segera |
| `CancelScan()` | Batalkan scan berjalan |
| `GetResults(filter)` | Ambil item hasil scan (terfilter/terurut/halaman) |
| `PreviewClean(ids, mode)` | Hitung dan validasi apa yang akan dihapus (tanpa mengubah apa pun) |
| `RunClean(ids, mode, simulate)` | Jalankan pembersihan; mode: `recycle` atau `permanent` |
| `OpenInExplorer(id)` | Buka lokasi item di Explorer |
| `GetHistory()` / `GetSettings()` / `SaveSettings()` | Riwayat dan pengaturan |

**Event (Go → UI)**: `scan:progress` (maks. ~10×/detik), `scan:items` (batch item baru), `scan:done`, `clean:progress`, `clean:done`.

Aturan: **UI hanya mengirim `ID`**. Core menerjemahkan ID ke path dari hasil scan di memori dan memvalidasi ulang.

## 7. Scanner

### 7.1 Algoritma
- Penelusuran direktori paralel dengan **worker pool** (jumlah = `max(1, NumCPU-1)`, lebih kecil untuk HDD), antrean direktori terbatas.
- Setiap direktori dibaca dengan `os.ReadDir`; di Windows, entri sudah membawa ukuran dan atribut sehingga `Info()` murah.
- Per file: tambahkan ke agregat folder induk, perbarui **top-N** (min-heap, N = 500 default) jika melewati ambang, tentukan kategori dari ekstensi/jalur, tandai Hidden/System dari atribut.
- **Tidak menyimpan semua file.** Memori hanya: agregat ukuran per folder (pohon ringkas), top-N file, dan hitungan per kategori.
- Reparse point/symlink tidak diikuti; folder tanpa izin dicatat lalu dilewati; file cloud yang belum diunduh (atribut *recall on data access*) dilewati agar tidak memicu unduhan.

### 7.2 Dua fase
1. **Quick:** hanya path dari `rules.json` (puluhan folder). Hasil muncul dalam hitungan detik.
2. **Deep:** satu lintasan drive untuk top-N file besar, file tersembunyi, agregat folder, dan distribusi kategori. Hasil dikirim bertahap.

### 7.3 Pembatalan & progres
- `context.Context` dibawa ke semua worker; pembatalan diperiksa tiap direktori.
- Progres dikumpulkan lewat counter atomik dan dikirim ke UI dengan ticker ~100 ms (throttle).

### 7.4 Beban rendah
- Goroutine worker dikunci ke thread OS (`runtime.LockOSThread`) lalu `SetThreadPriority(THREAD_MODE_BACKGROUND_BEGIN)` agar prioritas CPU dan I/O turun; UI tidak ikut melambat.
- Tidak ada pekerjaan saat idle; tidak ada timer latar.

### 7.5 Kategori (untuk donut)
| Kategori | Dasar |
|---|---|
| Video/Media | `.mp4 .mkv .avi .mov .mp3 .flac .jpg .png ...` |
| Aplikasi/Game | `Program Files*`, folder game/launcher, `.exe .dll` di folder aplikasi |
| Dokumen | `.pdf .docx .xlsx .pptx .txt ...` |
| Cache/Temp | path dari `rules.json` + folder `Temp`, `Cache` |
| Lainnya | sisanya |

### 7.6 Tanggal pada tabel
Waktu *last access* di NTFS sering tidak diperbarui. Tampilkan **terakhir diubah** (`LastModUnix`) dan beri label yang jelas.

## 8. Rules engine (`rules/rules.json`)

Diturunkan dari `Get-SafeDefs` di script lama. Contoh:

```json
{
  "version": 1,
  "targets": [
    {
      "id": "user-temp",
      "name": "File sementara (Temp pengguna)",
      "paths": ["%TEMP%"],
      "kind": "contents",
      "risk": "safe",
      "note": "File sementara. File yang sedang dipakai dilewati otomatis (normal).",
      "processes": []
    },
    {
      "id": "npm-cache",
      "name": "Cache npm",
      "paths": ["%LOCALAPPDATA%\\npm-cache"],
      "kind": "contents",
      "risk": "safe",
      "note": "Terisi lagi otomatis saat npm install.",
      "processes": ["node", "npm"]
    },
    {
      "id": "windows-temp",
      "name": "File sementara Windows",
      "paths": ["%SystemRoot%\\Temp"],
      "kind": "contents",
      "risk": "safe",
      "needsAdmin": true,
      "note": "Folder Temp milik Windows."
    },
    {
      "id": "vscode-cache",
      "name": "Cache VS Code",
      "paths": [
        "%APPDATA%\\Code\\Cache", "%APPDATA%\\Code\\CachedData",
        "%APPDATA%\\Code\\Code Cache", "%APPDATA%\\Code\\GPUCache",
        "%APPDATA%\\Code\\logs"
      ],
      "kind": "contents",
      "risk": "safe",
      "processes": ["Code"],
      "note": "Pengaturan & ekstensi tidak terhapus."
    }
  ]
}
```

Target lain yang dipindahkan dari script lama: crash dump, WER, cache pip/Composer/NuGet, cache shader DirectX/AMD, staging Arduino, cache HTML Steam, cache Discord, cache Chrome/Edge per profil (`Cache`, `Code Cache`, `GPUCache`), dan Recycle Bin.

Loader mengekspansi variabel lingkungan, membuang path yang tidak ada, dan menolak target yang melanggar guard saat startup (gagal keras, bukan diam-diam).

## 9. Safety guard

Dipindahkan dari `Test-Blocked` dan diperketat.

1. **Normalisasi:** `filepath.Clean`, huruf besar/kecil tidak dibedakan, tolak path relatif, tolak path tanpa drive.
2. **Daftar terlarang (prefix):** Windows, Program Files (x86), ProgramData\Microsoft, `%USERPROFILE%` (akar), Documents, Desktop, Pictures, OneDrive, `.ssh`, `.vscode\extensions`, `Code\User`, Login Data browser, serta di setiap drive: `Windows`, `Program Files*`, `ProgramData`, `$Recycle.Bin`, `System Volume Information`, `Recovery`, `WindowsApps`, folder game/launcher (`Games`, `Steam`, `SteamLibrary`, `XboxGames`, `Epic Games`, `Riot Games`, `GOG Games`, `Battle.net`), folder proyek (`source`, `src`, `StudioProjects`), dan file `pagefile.sys`, `hiberfil.sys`, `swapfile.sys`.
3. **Pengecualian eksplisit** (boleh dihapus isinya): `%SystemRoot%\Temp` dan `ProgramData\Microsoft\Windows\WER`.
4. **Validasi dua kali:** saat scan (menentukan `Risk`) dan saat `RunClean` (menentukan boleh/tidak). Path yang melewati reparse point dihentikan.
5. **Proses berjalan:** item dengan `Processes` yang aktif → dilewati atau minta tutup aplikasi (hanya daftar putih aplikasi yang boleh ditutup otomatis, dan hanya jika pengguna mengizinkan).
6. **Default:** Recycle Bin. Hapus permanen hanya jika pengguna mengaktifkannya dan mengonfirmasi.
7. **Mode uji (`--test-root <folder>`):** jika diberikan, setiap path di luar folder itu ditolak, apa pun aturan lainnya. Variabel lingkungan pada `rules.json` diekspansi ke **profil virtual** di dalam folder uji (`<root>\Temp`, `<root>\AppData\Local`, `<root>\AppData\Roaming`, `<root>\User`), sehingga seluruh target dapat diuji tanpa menyentuh profil nyata. Banner "MODE UJI" tampil di UI. Jalur hapus permanen hanya boleh diuji di mode ini selama pengembangan.

## 10. Cleaner

```
RunClean(ids, mode, simulate):
  1. Ambil Item dari hasil scan berdasarkan ID (tolak ID tak dikenal)
  2. Untuk tiap Item: guard.Check → proses berjalan? → eksekusi
  3. kind=contents: hapus per file (file terkunci dilewati, dihitung)
     kind=file/folder: Recycle Bin (SHFileOperation/IFileOperation) atau hapus permanen
     kind=recyclebin: SHEmptyRecycleBin
  4. simulate=true: hitung saja, ubah nol file
  5. Kirim clean:progress; kembalikan CleanReport; tulis log + riwayat
```

## 11. Desain antarmuka

### 11.1 Token
| Token | Nilai awal |
|---|---|
| Latar | `#f4f6f5`, kartu `#ffffff`, garis `#e3e7e5` |
| Aksen/aman | hijau `#1f7a3f` |
| Waspada | oranye `#d97706` |
| Kritis/bahaya | merah `#c62828` |
| Info/netral | biru-abu `#456b80`, abu `#8a948f` |
| Font | `Inter`/sistem sans; angka dan path pakai monospace |
| Radius kartu | 10–12 px |

Dukung tema terang dulu; gelap menyusul lewat variabel CSS.

### 11.2 Tata letak (mengikuti mockup)
- **Sidebar kiri:** Dasbor, Jelajah File, File Besar, Pembersih Cepat, Riwayat & Sampah, dan panel "Pembersihan Aman Aktif".
- **Header:** judul, kolom pencarian (Ctrl+K), tombol *Pindai Ulang*.
- **Ringkasan Penyimpanan:** satu kartu per drive: label, sistem berkas, persen, bar progres, `terpakai / total`, sisa dengan status.
- **Visualisasi & Kategori:** donut (total terpakai di tengah) + legenda kategori (ukuran dan persen).
- **File & Folder Terbesar:** tabel dengan checkbox, nama + path, terakhir diubah, ukuran, tombol buka Explorer.
- **Bilah aksi bawah:** "Terpilih: N item (X GB)" + *Tinjau* / *Pindah ke Recycle Bin* / *Hapus*.

### 11.3 Ambang status drive
| Terpakai | Status | Warna |
|---|---|---|
| < 70% | Aman | hijau |
| 70–89% | Waspada | oranye |
| ≥ 90% | Kritis | merah |

### 11.4 Lencana risiko
Aman (hijau), Periksa dulu (kuning), Tersembunyi (biru), Terlindungi (abu, checkbox dinonaktifkan).

### 11.5 Alur Pembersihan Cerdas
`Pindai (progres + Batal)` → `Tinjau (daftar + penjelasan + total)` → `Bersihkan (progres)` → `Ringkasan (ruang kembali, dilewati, gagal)`.

### 11.6 Aksesibilitas & kejelasan
Kontras warna cukup, fokus keyboard terlihat, teks bahasa awam, ikon tidak menjadi satu-satunya penanda status.

## 12. Penyimpanan data lokal

`%LOCALAPPDATA%\StorageCleanerPro\`

| File | Isi |
|---|---|
| `settings.json` | mode lanjutan, ambang file besar, simulasi, bahasa |
| `history.json` | ringkasan setiap pembersihan |
| `lastscan.json` | ringkasan scan terakhir (bukan daftar penuh file) |
| `cleaner.log` | log teks aksi |

## 13. Penanganan error

- Folder tanpa izin, file terkunci, dan path hilang adalah kondisi normal: dicatat, tidak menghentikan scan/pembersihan.
- Kegagalan fatal ditampilkan sebagai pesan awam + tombol "Coba lagi" + lokasi log.
- Semua panic di goroutine ditangkap dan dilaporkan ke UI, bukan menutup aplikasi.

## 14. Strategi pengujian

| Jenis | Isi |
|---|---|
| Unit | guard (path terlarang, normalisasi), loader rules, top-N, kategori, format ukuran |
| Integrasi | scanner pada `testdata/` (folder besar buatan), pembatalan, folder tanpa izin, symlink/junction |
| Pembersih | simulasi tidak mengubah apa pun; file terkunci dilewati; ID tak dikenal ditolak |
| Performa | catat waktu scan, RAM puncak, ukuran binary tiap milestone |
| CI | GitHub Actions `windows-latest` (Windows bersih sekali pakai): `go vet`, `go test ./...`, build non-GUI |
| Manual | Mode `--test-root`; Windows Sandbox untuk uji `.exe` (jika edisi Windows mendukung); akun Windows pengguna biasa; laptop dengan disk hampir penuh |

Aturan: **tidak ada pengujian penghapusan pada data nyata.** Gunakan `--test-root` dengan `testdata/`, Windows Sandbox, atau CI. Scan pada data nyata hanya baca-saja/simulasi.

### 14.1 Data uji (`tools/gentestdata`)

Generator membuat di dalam folder uji (disarankan di drive D:):

- profil virtual: `Temp\`, `AppData\Local\npm-cache\`, `AppData\Roaming\Code\Cache\` berisi ribuan file kecil dan beberapa file sedang;
- file tersembunyi (atribut Hidden) dan Hidden+System;
- junction/symlink ke folder lain, termasuk satu yang membentuk loop;
- folder tanpa izin (ACL menolak pengguna uji);
- file terkunci (dibuka proses uji dengan akses eksklusif);
- file "besar" berupa sparse file (ukuran logis besar, ruang fisik kecil);
- path panjang (> 260 karakter) serta nama dengan spasi dan unicode.

Keterbatasan: data buatan tidak mewakili kinerja I/O disk nyata. Ukur performa juga dengan scan **baca-saja** pada folder nyata.

## 15. Build & rilis

- Dev: `wails3 dev`. Build: `wails3 build` menghasilkan `.exe`.
- Paket: `wails3 package` (installer) sesuai dokumentasi Wails; mulailah dengan `.exe` portabel.
- Pastikan WebView2 tersedia; sediakan pesan bila tidak ada.
- Rilis publik: pertimbangkan code signing untuk mengurangi peringatan SmartScreen.

## 16. Pemetaan script PowerShell → Go

| Script lama | Menjadi |
|---|---|
| `Get-SafeDefs`, `New-Def`, `New-Entry` | `rules/rules.json` + `internal/rules` + `model.Item` |
| `Get-DirSize` | agregat di `internal/scanner` |
| `Find-LargeFiles`, `Find-HiddenFiles` | satu walker di `internal/scanner` (top-N + flag hidden) |
| `Test-Excluded`, `$script:SkipTop` | konfigurasi pengecualian scanner + `internal/safety` |
| `Test-Blocked`, `Get-ProtectedStatic`, `Get-FileClass`, `Get-HiddenClass` | `internal/safety` + klasifikasi `Risk` |
| `Get-RunningProcs`, `Stop-BlockingApps` | `internal/winsys/procs_windows.go` |
| `Remove-Contents`, `Remove-Target` | `internal/cleaner` |
| `Get-FixedDrives`, drive info | `internal/winsys/drives_windows.go` |
| `Write-Log` | `internal/store` (log + riwayat) |
| `Format-Size` | `frontend/src/format.js` |
| `Show-GuiDashboard`, `Invoke-Scan`, `Add-Row` | `frontend/` + `AppService` |
| `Buat-Shortcut-BersihDisk.ps1`, `Jalankan-DiskCleaner.bat` | tidak dibutuhkan (diganti `.exe`/installer) |

Skrip lama disimpan di `reference/legacy-powershell/` hanya sebagai referensi perilaku (lihat `AGENTS.md`).
