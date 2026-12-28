# Milestones — Storage Cleaner Pro (Windows)

Dokumen kerja untuk mengerjakan `prd.md` dan `design.md` secara bertahap di Antigravity. Kerjakan **berurutan**. Jangan mulai milestone berikutnya sebelum **Gerbang lulus** milestone sekarang terpenuhi.

## Cara memakai

1. Satu milestone = satu cabang Git (`m1-scanner`, `m2-dasbor`, ...). Gabungkan ke `main` hanya setelah gerbang lulus, lalu beri tag (`m1-done`, ...).
2. Untuk tiap milestone: minta agent membuat **rencana dulu** → Anda tinjau → baru eksekusi → jalankan test sendiri → commit.
3. Di Antigravity, pilih pengaturan yang **meminta persetujuan sebelum menjalankan perintah terminal**, setidaknya sampai M3 selesai.
4. Catat pengukuran di tabel bagian akhir setiap kali sebuah milestone selesai.

**Definisi selesai (berlaku untuk semua):** `go vet ./...` bersih, `go test ./...` lulus, tidak ada pengujian penghapusan pada data nyata, perubahan di-commit, dan catatan pengukuran terisi.

Ukuran usaha: **S** kecil, **M** sedang, **L** besar.

---

## M0 — Fondasi proyek (S)

**Tujuan:** lingkungan sehat dan kerangka proyek siap, belum ada fitur.

**Tugas**
- [ ] Pasang Go (≥ 1.26) dan Git; atur `GOPATH` dan `GOCACHE` ke drive D:. *(Go `1.27.5` & Git sudah terpasang; `GOPATH` & `GOCACHE` masih di `C:\Users\<user>\...`, belum dipindah ke `D:`.)*
- [x] `wails3 setup`, `wails3 doctor` bersih; buat proyek `wails3 init -n storagecleaner -t vanilla` (sesuaikan nama template dengan dokumentasi Wails jika berbeda).
- [ ] Jalankan `wails3 dev`: jendela tampil. *(`wails3 task build` lulus; tinggal konfirmasi visual jendela `wails3 dev` secara lokal.)*
- [x] Buat `docs/` (isi `prd.md`, `design.md`, `milestones.md`) dan letakkan `AGENTS.md` di akar.
- [x] Buat struktur folder sesuai `design.md` bagian 4, termasuk `reference/legacy-powershell/`, `cmd/scancli/`, `tools/gentestdata/`.
- [x] Salin `BersihDisk-GUI.ps1` dan `DiskCleaner.ps1` ke `reference/legacy-powershell/` (lihat catatan di bawah).
- [x] Buat `.gitignore` (build, `testdata/`, `*.log`), repositori GitHub, dan `.github/workflows/ci.yml` (`windows-latest`: setup-go, `go vet`, `go test`).
- [x] Pin versi Wails persis di `go.mod`.

**Prompt Antigravity (setelah kerangka jalan)**
> Baca `AGENTS.md`, `docs/prd.md`, dan `docs/design.md`. Kerjakan M0 saja: buat struktur folder pada design bagian 4 dengan file `doc.go` kosong per paket, dan buat `.github/workflows/ci.yml` untuk `windows-latest` yang menjalankan `go vet ./...` dan `go test ./...`. Jangan membuat fitur. Tampilkan rencana dulu.

**Gerbang lulus**
- `wails3 doctor` bersih, `wails3 dev` menampilkan jendela.
- CI hijau pada commit pertama.
- `reference/` ada dan tidak ikut dikompilasi.

---

## M1 — Scanner, rules, guard, mode uji (L)

**Tujuan:** inti aplikasi bekerja **tanpa GUI**, aman, dan terbukti lebih cepat dari PowerShell.

**Tugas**
- [ ] `internal/model`: tipe `Item`, `DriveInfo`, `ScanProgress`, `CleanReport` (design bagian 5).
- [ ] `internal/rules`: pemuat `rules.json` (embed), ekspansi variabel lingkungan, buang path yang tidak ada. Ekspansi menerima peta lingkungan sehingga bisa memakai **profil virtual** di mode uji.
- [ ] `rules/rules.json`: diturunkan dari `Get-SafeDefs` (lihat `reference/`). **Tinjau manual setiap baris.**
- [ ] `internal/safety`: guard (daftar terlarang, pengecualian, normalisasi path) + **mode `--test-root`**. Test tabel dengan **≥ 50 kasus**, termasuk `..\`, huruf besar/kecil, path relatif, `C:\Windows\Temp` (boleh) vs `C:\Windows\System32` (terlarang), akar profil, dan path di luar test-root.
- [ ] `internal/scanner`: walker paralel, agregat folder, top-N (min-heap), kategori, deteksi Hidden, lewati reparse point/izin/file cloud, `context` untuk batal, progres ter-throttle, prioritas thread rendah.
- [ ] `tools/gentestdata`: pembuat data uji (design bagian 14.1).
- [ ] `cmd/scancli`: jalankan scan dari terminal, cetak ringkasan dan waktu.
- [ ] Benchmark: bandingkan dengan script PowerShell pada folder yang sama (baca-saja).

**Prompt Antigravity**
> Kerjakan M1 saja. Langkah 1: `internal/model` dan `internal/safety` beserta test tabel ≥ 50 kasus. Langkah 2: `internal/rules` dan `rules/rules.json` dengan membaca fungsi `Get-SafeDefs`, `Test-Blocked`, dan `Get-ProtectedStatic` di `reference/legacy-powershell/BersihDisk-GUI.ps1`; daftar semua path yang Anda ubah, tambah, atau buang. Langkah 3: `internal/scanner` sesuai design bagian 7. Langkah 4: `cmd/scancli` dan `tools/gentestdata`. Jangan menjalankan skrip di `reference/`. Berhenti setelah tiap langkah dan tunggu saya.

**Gerbang lulus**
- Semua test guard lulus; path di luar `--test-root` ditolak.
- Scan `testdata/` memberi hasil yang sesuai dengan isi generator (jumlah, ukuran, flag Hidden).
- Batal merespons **< 1 detik**; tidak ada goroutine tersisa (diuji dengan test).
- Scan baca-saja pada satu folder nyata (misalnya proyek di D:) selesai tanpa error; **waktu dan RAM puncak dicatat** dan dibandingkan dengan PowerShell.
- Tidak ada lintasan ganda pada disk (hanya satu walker untuk deep scan).

**Catatan:** inilah milestone yang membuktikan masalah "scan tidak pernah selesai" teratasi. Jika benchmark mengecewakan, perbaiki di sini sebelum lanjut.

---

## M2 — Dasbor dengan data nyata (M)

**Tujuan:** tampilan mengikuti mockup, terhubung ke core, UI tidak membeku.

**Tugas**
- [ ] `internal/winsys/drives_windows.go`: daftar drive fixed, kapasitas, sisa.
- [ ] `appservice.go`: `ListDrives`, `StartScan`, `CancelScan`, `GetResults`, `OpenInExplorer`; event `scan:progress`, `scan:items`, `scan:done`.
- [ ] Frontend: `tokens.css`, tata letak sidebar/header, kartu drive (ambang Aman/Waspada/Kritis), donut SVG + legenda, tabel file terbesar, bilah aksi (tombol hapus masih **dinonaktifkan**), bar progres + tombol Batal.
- [ ] Banner "MODE UJI" saat `--test-root` aktif.
- [ ] Format ukuran dan "terakhir diubah" di `format.js`.

**Prompt Antigravity**
> Kerjakan M2 saja. Buat `ListDrives` dan event scan, lalu UI dasbor mengikuti design bagian 11 dan mockup `docs/mockup.png`. Semua tombol hapus nonaktif. Tanpa pustaka chart: donut dari SVG. Pastikan UI tidak membeku saat scan dan progres dikirim maksimal ~10 kali per detik.

**Gerbang lulus**
- FR-01 sampai FR-04 berfungsi dengan data nyata (baca-saja) maupun `--test-root`.
- UI tetap responsif saat deep scan; tombol Batal bekerja.
- **Pengukuran:** RAM idle dan RAM puncak scan di Task Manager (target NFR-01/02), waktu buka aplikasi, ukuran `.exe`.

---

## M3 — Pembersihan yang aman (L)

**Tujuan:** fitur hapus bekerja dengan semua pengaman, hanya diuji di lingkungan terkunci.

**Tugas**
- [x] `internal/winsys`: pemeriksaan proses berjalan, Recycle Bin (`SHFileOperation`/`IFileOperation`), kosongkan Recycle Bin.
- [x] `internal/cleaner`: `PreviewClean` dan `RunClean`; terima **ID**, bukan path; validasi ulang dengan guard saat eksekusi; simulasi; file terkunci dilewati dan dilaporkan; laporan akhir.
- [x] `internal/store`: log aksi (`cleaner.log`).
- [x] Frontend: layar **Tinjau**, konfirmasi, progres pembersihan, ringkasan hasil; tombol hapus permanen butuh konfirmasi eksplisit.
- [x] Simulasi **aktif secara default**.
- [x] Test integrasi di `testdata/` untuk semua kriteria penerimaan di `prd.md` bagian 11.

**Prompt Antigravity**
> Kerjakan M3 saja. Buat `internal/cleaner` dengan `PreviewClean`/`RunClean` yang menerima ID item, memanggil guard saat eksekusi, mendukung simulasi dan Recycle Bin. Tulis test integrasi di `testdata/` dengan `--test-root` untuk: simulasi tidak mengubah apa pun, ID tak dikenal ditolak, path terlindungi ditolak walau dikirim manual, file terkunci dilewati. Jangan menguji pada data nyata.

**Gerbang lulus**
- Semua kriteria penerimaan inti di `prd.md` bagian 11 lulus otomatis di CI.
- Simulasi menghasilkan laporan tanpa mengubah file.
- **Percobaan data nyata bertahap (manual, sekali):** (1) simulasi pada data nyata; (2) satu target pulih-otomatis, misalnya cache npm/pip, dengan mode Recycle Bin; (3) pastikan item bisa dipulihkan dari Recycle Bin. Hapus permanen tidak diuji pada data nyata.

**Catatan:** ini milestone paling berisiko. Jangan buru-buru.

---

## M4 — Pengalaman pemula & riwayat (M)

**Tujuan:** orang awam bisa membersihkan tanpa bimbingan.

**Tugas**
- [x] **Pembersihan Cerdas:** alur 3 langkah (Pindai → Tinjau → Bersihkan), hanya item Aman terpilih otomatis.
- [x] Penjelasan awam ("Apa ini? Aman dihapus?") untuk setiap target di `rules.json` (bahasa sederhana).
- [x] Mode Lanjutan (scan mendalam, ambang manual, hapus permanen).
- [x] Onboarding maksimal 3 layar; pesan error yang jelas dan solutif.
- [x] Riwayat (`history.json`), pengaturan (`settings.json`), cache scan terakhir (`lastscan.json`) agar dasbor terbuka instan.
- [x] Pencarian Ctrl+K pada hasil (P1).

**Prompt Antigravity**
> Kerjakan M4 saja: alur Pembersihan Cerdas, penjelasan awam, Mode Lanjutan, onboarding, riwayat, dan pengaturan sesuai design bagian 11 dan 12. Teks UI dalam bahasa Indonesia sederhana tanpa jargon. Jangan mengubah `internal/safety` kecuali ada test baru.

**Gerbang lulus**
- FR-30 sampai FR-34 dan FR-40/41 berfungsi.
- **Uji pengguna:** minimal 2-3 orang non-teknis menyelesaikan Pembersihan Cerdas tanpa bantuan; catat bagian yang membingungkan dan perbaiki. **(Manual — belum dilakukan.)**
- Pengukuran NFR diperbarui.

**Catatan implementasi M4:**
- `rules.json` ditambah field `what` dan `safe` untuk semua target (path/risk tidak berubah); `TargetRule` dan `model.Item` meneruskan kedua field ke UI.
- `internal/store`: `settings.json`, `history.json` (maks. 100 entri), `lastscan.json` (hanya agregat) ditulis atomik di folder data/test-root; file rusak fallback aman.
- `AppService`: `GetSettings`, `SaveSettings`, `CompleteOnboarding`, `GetHistory`, `GetLastScan`, `OpenRecycleBin`; `RunClean` menambah riwayat, scan selesai menyimpan ringkasan terakhir; `CleanReport.Mode` diisi.
- Frontend: halaman **Pembersih Cerdas** (Pindai → Tinjau → Bersihkan, otomatis pilih hanya item `safe`), penjelasan awam di layar Tinjau, **Mode Lanjutan** (deep scan, ambang MB, tombol hapus permanen dengan konfirmasi eksplisit), onboarding 3 langkah, banner error ramah pengguna + `humanError`, halaman **Riwayat & Sampah** + tombol Buka Recycle Bin, pencarian **Ctrl+K**, ringkasan pindai terakhir di dasbor.
- Binding Wails diregenerasi.

**Verifikasi otomatis:** `go vet ./...` bersih; `go test ./...` lulus (store 6 test, rules 4 test, cleaner, safety, scanner, winsys, appservice + M4 tests); `npm test` 13/13 lulus; `npm run build` sukses.

---

## M5 — Rilis (M)

**Tujuan:** aplikasi bisa dibagikan dan dijalankan di laptop lain.

**Tugas**
- [ ] `wails3 build` → `.exe`; opsional `wails3 package` untuk installer.
- [ ] Pesan jelas bila WebView2 tidak tersedia.
- [ ] Uji `.exe` di **Windows Sandbox** (jika edisi mendukung) dan di akun pengguna biasa; uji di laptop lain bila ada.
- [ ] Uji tanpa hak Administrator; uji pada disk hampir penuh.
- [ ] Periksa peringatan SmartScreen/antivirus; pertimbangkan code signing.
- [ ] README (cara pakai, batasan, apa yang dihapus dan tidak), versi `v1.0.0`, tag.
- [ ] Pengukuran akhir NFR dibandingkan target di `prd.md`.

**Gerbang lulus**
- `.exe` berjalan di Windows bersih tanpa alat developer.
- Semua FR P0 lulus; NFR dicatat apa adanya, dan target yang meleset dicatat sebagai pekerjaan lanjutan.
- Tidak ada temuan keselamatan terbuka di `internal/safety`.

---

## Setelah v1.0 (backlog)

- **v1.1:** elevasi UAC untuk Temp Windows/WER, kosongkan Recycle Bin, riwayat lengkap, pencarian.
- **v2.0:** deteksi duplikat, pembacaan MFT, pembersihan komponen sistem lewat mekanisme resmi Windows (DISM, Storage Sense), penjadwalan pengingat.

---

## Tabel pengukuran (isi di setiap milestone)

| Milestone | Waktu quick scan | Waktu deep scan (folder uji) | RAM idle | RAM puncak scan | Ukuran `.exe` | Catatan |
|---|---|---|---|---|---|---|
| M1 | 0.00s (quick) | 0.01s (382 files testdata) | ~10 MB | ~15 MB | ~12 MB (est) | Scanner Go paralel lebih cepat & aman vs PowerShell; pembatalan <1s teruji |
| M2 | 0.08 s (641 file proyek via `scancli`, read-only) | 4.4 ms (300 file testdata) | 17.9 MB working set / 48.6 MB private (server mode, tanpa WebView2) | Heap scan 1.5 MB (300 file, Go heap) | 10.45 MiB (production, `-tags production -trimpath -ldflags="-w -s -H windowsgui"`) | Phase 1–3 selesai: guard lintas drive (98 subtest), quick+deep phase bounded top-N, kategori segmen, CI build+test frontend & Go, 12 target rules nyata termuat. RAM GUI (WebView2) masih perlu ukur manual di Task Manager. |
| M3 | 0.05 s (read-only scan proyek) | 8 ms (300 file testdata) | ~18 MB working set | Heap ~1.5 MB | ~11 MiB (dengan cleaner) | Guard dipanggil ulang saat eksekusi, simulasi default, Recycle Bin via SHFileOperation, file terkunci dilewati per-file, proses berjalan dilewati, log `cleaner.log` di data dir/test-root; 9 unit test cleaner + test integrasi AppService (`--test-root`). Percobaan data nyata (simulasi + 1 target recycle) perlu manual. |
| M4 | 0.05 s (read-only scan proyek) | 8 ms (300 file testdata) | belum diukur ulang (GUI WebView2, manual) | Heap tetap ~1.5 MB (top-N) | 10.55 MiB (production build dengan frontend M4) | Pembersihan Cerdas, penjelasan awam, Mode Lanjutan, onboarding 3 layar, error ramah pengguna, riwayat/settings/lastscan atomik di data dir/test-root, halaman Riwayat & Sampah, Ctrl+K. Uji pengguna manual 2-3 orang non-teknis belum dilakukan; RAM/CPU GUI WebView2 tetap perlu diukur manual. |
| M5 | | | | | | |

## Catatan tentang folder `reference/legacy-powershell/`

- Isi hanya `BersihDisk-GUI.ps1` dan `DiskCleaner.ps1`. `.bat` dan skrip pembuat shortcut tidak dibutuhkan.
- **Jangan dijalankan** selama pengembangan: skrip itu menghapus file sungguhan.
- Jangan minta agent "mengonversi" seluruh file. Tunjuk fungsi tertentu (lihat tabel pemetaan di `design.md` bagian 16) dan minta ia mendaftar semua perbedaan perilaku.
- Hapus folder ini setelah M3 selesai dan Anda yakin semua perilaku penting sudah tercakup.
