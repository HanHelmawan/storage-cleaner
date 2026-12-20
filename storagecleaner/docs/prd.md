# PRD — Storage Cleaner Pro (Windows)

| | |
|---|---|
| **Versi dokumen** | 0.1 (draf untuk disetujui) |
| **Tanggal** | 20 Desember 2026 |
| **Platform** | Windows 10/11 64-bit (tahap 1) |
| **Asal proyek** | Migrasi dari script PowerShell (`DiskCleaner.ps1`, `BersihDisk-GUI.ps1`) |
| **Dokumen terkait** | `design.md` (rancangan teknis), `milestones.md` (rencana kerja per milestone) |

---

## 1. Ringkasan

Storage Cleaner Pro adalah aplikasi desktop Windows yang membantu pengguna awam maupun developer menemukan dan membersihkan ruang disk yang terbuang, termasuk file tersembunyi dan berukuran besar, dengan **aman**, **jelas**, dan **ringan**.

Versi awal berupa script PowerShell untuk pemakaian pribadi. Versi ini mengubahnya menjadi aplikasi dengan dasbor analitik yang ramah pemula, scan yang cepat dan bisa dibatalkan, serta lapisan keamanan yang dipertahankan dari versi lama.

## 2. Latar belakang & masalah

| Masalah di versi lama | Dampak |
|---|---|
| Scan berjalan di thread UI (`DoEvents`), tanpa tombol batal | Jendela terlihat macet; scan "tidak pernah selesai" |
| Disk dilintasi berkali-kali (file besar, file tersembunyi, ukuran per target) | Waktu scan sangat lama |
| Interpreter PowerShell lambat untuk jutaan file | Tidak praktis di disk besar |
| Antarmuka bergaya developer | Sulit dipakai orang awam |
| "Tersembunyi" hanya berarti atribut Hidden | Banyak pemakan ruang nyata tidak terdeteksi |

## 3. Tujuan dan non-tujuan

### Tujuan
1. Scan disk yang **cepat, tidak membekukan UI, dan bisa dibatalkan**.
2. Dasbor analitik sesuai mockup: kartu drive, donut kategori, tabel file/folder terbesar.
3. Pembersihan yang **aman secara default** (Recycle Bin, simulasi, daftar terlindungi).
4. **Ringan** di laptop developer maupun pengguna (lihat bagian 7).
5. Bisa dipakai pemula tanpa memahami istilah teknis.

### Non-tujuan (tahap 1)
- Dukungan macOS/Linux.
- Registry cleaner, optimasi startup, atau "booster" sejenisnya.
- Sinkronisasi cloud, akun pengguna, telemetri, atau iklan.
- Penghapusan file sistem Windows secara langsung (komponen sistem hanya lewat mekanisme resmi Windows pada fase lanjut).
- Layanan latar belakang yang selalu berjalan.

## 4. Persona

**Rina, pengguna awam.** Laptop hampir penuh, tidak tahu apa yang aman dihapus. Butuh satu tombol dan penjelasan sederhana.

**Dika, mahasiswa/developer.** Punya `node_modules`, `.gradle`, cache npm/pip/Composer, ISO, dan emulator. Butuh melihat siapa yang makan ruang dan kontrol lebih detail.

## 5. Kebutuhan fungsional

Prioritas: **P0** wajib v1.0, **P1** sebaiknya v1.0, **P2** setelah v1.0.

### 5.1 Dasbor
| ID | Kebutuhan | Prioritas |
|---|---|---|
| FR-01 | Menampilkan semua drive fixed: kapasitas, terpakai, sisa, persen, dan status (Aman / Waspada / Kritis berdasarkan ambang) | P0 |
| FR-02 | Donut chart distribusi ruang per kategori (Video/Media, Aplikasi/Game, Dokumen, Cache/Temp, Lainnya) | P0 |
| FR-03 | Tabel file & folder terbesar dengan checkbox, lokasi, tanggal terakhir diubah, dan ukuran; tombol buka di Explorer | P0 |
| FR-04 | Bilah aksi: jumlah dan total ukuran terpilih; tombol Tinjau, Pindah ke Recycle Bin, Hapus | P0 |
| FR-05 | Pencarian file/folder pada hasil scan (Ctrl+K) | P1 |
| FR-06 | Panel status "Pembersihan Aman Aktif" yang menjelaskan perlindungan | P1 |

### 5.2 Pemindaian
| ID | Kebutuhan | Prioritas |
|---|---|---|
| FR-10 | **Fase cepat:** pindai target aman yang dikenal (dari `rules.json`) dan tampilkan hasil segera | P0 |
| FR-11 | **Fase mendalam** di latar belakang: file besar, file tersembunyi, folder terbesar; hasil muncul bertahap | P0 |
| FR-12 | Progres langsung (jumlah file, folder saat ini, ukuran terkumpul) dan tombol **Batal** yang merespons < 1 detik | P0 |
| FR-13 | Satu lintasan disk untuk semua kebutuhan (tidak ada lintasan ganda) | P0 |
| FR-14 | Lewati reparse point/symlink, folder tanpa izin, dan file cloud yang belum diunduh | P0 |
| FR-15 | Ambang ukuran minimum file besar dapat diatur (default 100 MB) | P1 |
| FR-16 | Cache hasil scan terakhir agar dasbor terbuka instan | P1 |
| FR-17 | Deteksi duplikat (hash bertahap: ukuran → hash parsial → hash penuh) | P2 |
| FR-18 | Pembacaan MFT NTFS (Administrator) untuk scan seluruh disk sangat cepat | P2 |

### 5.3 Pembersihan
| ID | Kebutuhan | Prioritas |
|---|---|---|
| FR-20 | Setiap item punya status: **Aman**, **Periksa dulu**, **Tersembunyi**, **Terlindungi** (tidak bisa dipilih) | P0 |
| FR-21 | Default aksi: pindah ke Recycle Bin; hapus permanen butuh konfirmasi eksplisit | P0 |
| FR-22 | **Mode simulasi** (dry-run) aktif pada penggunaan pertama | P0 |
| FR-23 | Pemeriksaan daftar terlarang di core **saat penghapusan**, bukan hanya saat scan | P0 |
| FR-24 | Deteksi aplikasi yang sedang berjalan (Chrome, VS Code, dll.); item terkait dilewati atau pengguna diminta menutup aplikasinya | P0 |
| FR-25 | File terkunci dilewati dan dilaporkan, sisanya tetap dibersihkan | P0 |
| FR-26 | Layar Tinjau: daftar apa yang akan dihapus, ukuran, dan risikonya sebelum konfirmasi | P0 |
| FR-27 | Ringkasan hasil: ruang yang dibebaskan, jumlah berhasil/dilewati/gagal | P0 |
| FR-28 | Kosongkan Recycle Bin per drive | P1 |
| FR-29 | Pembersihan komponen sistem lewat mekanisme resmi Windows (DISM, Storage Sense/cleanmgr, `powercfg`) dengan proses terangkat | P2 |

### 5.4 Pengalaman pemula
| ID | Kebutuhan | Prioritas |
|---|---|---|
| FR-30 | **Pembersihan Cerdas:** satu tombol, alur 3 langkah *Pindai → Tinjau → Bersihkan*; hanya item Aman yang terpilih otomatis | P0 |
| FR-31 | Penjelasan setiap item dalam bahasa awam ("Apa ini? Aman dihapus?") | P0 |
| FR-32 | Mode Lanjutan (toggle) untuk scan tersembunyi, hapus permanen, dan ambang manual | P1 |
| FR-33 | Onboarding singkat (maks. 3 layar) saat pertama dibuka | P1 |
| FR-34 | Pesan error dalam bahasa manusia dengan langkah lanjutan | P0 |

### 5.5 Riwayat & log
| ID | Kebutuhan | Prioritas |
|---|---|---|
| FR-40 | Halaman Riwayat: tanggal, ruang dibebaskan, jumlah item, status | P1 |
| FR-41 | Log teks setiap aksi pembersihan | P0 |
| FR-42 | Undo untuk item yang masih ada di Recycle Bin (buka Recycle Bin / pulihkan) | P2 |

### 5.6 Keselamatan pengembangan & pengujian
| ID | Kebutuhan | Prioritas |
|---|---|---|
| FR-50 | **Mode uji** `--test-root <folder>`: semua path di luar folder itu ditolak oleh guard; variabel lingkungan (`%TEMP%`, `%LOCALAPPDATA%`, `%APPDATA%`, `%USERPROFILE%`) dipetakan ke profil virtual di dalam folder tersebut; banner "MODE UJI" tampil di UI | P0 |
| FR-51 | Generator data uji (`tools/gentestdata`): file kecil banyak, file tersembunyi, junction/symlink, folder tanpa izin, file terkunci, sparse file, path panjang | P0 |
| FR-52 | CI di GitHub Actions (`windows-latest`) menjalankan `go vet` dan `go test ./...` pada setiap commit | P1 |
| FR-53 | Scan pada data nyata hanya dalam mode baca-saja/simulasi selama pengembangan | P0 |

## 6. Alur pengguna utama

1. Buka aplikasi → dasbor menampilkan drive dan ringkasan scan terakhir (jika ada).
2. Klik **Pembersihan Cerdas** → fase cepat selesai dalam hitungan detik, item Aman tercentang otomatis.
3. **Tinjau** → pengguna melihat daftar, ukuran, dan penjelasan.
4. **Pindah ke Recycle Bin** → progres → ringkasan hasil.
5. Opsional: **Pindai Mendalam** untuk file besar/tersembunyi → pilih manual → tinjau → bersihkan.

## 7. Kebutuhan non-fungsional (target awal)

Angka berikut adalah **target yang harus diverifikasi di milestone M1–M2**, bukan jaminan.

| ID | Kebutuhan | Target |
|---|---|---|
| NFR-01 | RAM saat idle (tanpa scan) | ≤ 100 MB termasuk WebView2 |
| NFR-02 | RAM puncak saat scan mendalam | ≤ 250 MB (struktur data terbatas: agregat + top-N) |
| NFR-03 | Ukuran file `.exe` | ≤ 25 MB |
| NFR-04 | Waktu buka aplikasi sampai dasbor tampil | ≤ 2 detik |
| NFR-05 | Fase cepat | ≤ 10 detik pada laptop umum |
| NFR-06 | Respons tombol Batal | < 1 detik |
| NFR-07 | CPU/I/O scan | Prioritas rendah (background); tidak mengganggu pekerjaan pengguna |
| NFR-08 | Tanpa service latar belakang, tanpa entri startup, tanpa koneksi jaringan, tanpa telemetri | Wajib |
| NFR-09 | Lingkungan developer ringan | Toolchain muat di drive D:; tanpa Visual Studio Build Tools |
| NFR-10 | Tidak menghapus apa pun di luar daftar yang divalidasi core | Wajib |

## 8. Keamanan & privasi

- Tidak ada data disk yang meninggalkan perangkat.
- UI mengirim **ID hasil scan**, bukan path mentah; core yang menerjemahkan dan memvalidasi ulang.
- Daftar terlarang minimal: Windows, Program Files, ProgramData\Microsoft, Documents, Desktop, Pictures, OneDrive, `.ssh`, folder proyek (`source`, `src`, `StudioProjects`), folder game/launcher, `pagefile.sys`, `hiberfil.sys`, `swapfile.sys`, System Volume Information, Recovery.
- Berjalan sebagai pengguna biasa; elevasi (UAC) hanya untuk tugas tertentu pada fase lanjut.

## 9. Ruang lingkup rilis

**v1.0 (MVP):** FR P0 + P1 yang ditandai; pengguna biasa (tanpa Administrator); target pengguna-level (Temp, cache aplikasi, file besar, tersembunyi level atribut); installer atau `.exe` portabel.

**v1.1:** Elevasi untuk Temp Windows/WER, kosongkan Recycle Bin, riwayat lengkap, pencarian.

**v2.0:** Duplikat, MFT, komponen sistem via mekanisme resmi, undo terintegrasi, penjadwalan pengingat.

## 10. Milestone

| Milestone | Hasil | Kriteria selesai |
|---|---|---|
| **M0** | Proyek Go + Wails berjalan, struktur folder, docs, folder `reference/`, CI dasar | Jendela kosong tampil; `wails3 doctor` bersih; CI hijau |
| **M1** | Scanner inti (CLI/test) + `rules.json` + guard + mode `--test-root` + generator data uji | Scan folder uji selesai, bisa dibatalkan; guard lulus ≥ 50 kasus uji; benchmark vs PowerShell tercatat |
| **M2** | Dasbor dengan data nyata | FR-01–FR-04 berfungsi; NFR-01/02 terukur |
| **M3** | Cleaner + safety + simulasi + ringkasan | FR-20–FR-27 lulus uji di folder uji terkunci (`--test-root`) dan di CI |
| **M4** | Pemula: Pembersihan Cerdas, penjelasan, onboarding, riwayat | FR-30–FR-34, FR-40–41 |
| **M5** | Rilis: build, installer, uji di laptop lain | Uji manual lulus; unduhan dapat dijalankan tanpa error |

Rincian tugas, prompt, dan gerbang lulus tiap milestone ada di `milestones.md`.

## 11. Kriteria penerimaan inti (contoh)

- **Scan batal:** saat scan berjalan, klik Batal → status kembali idle dalam < 1 detik dan tidak ada goroutine/proses tersisa.
- **Simulasi:** dengan simulasi aktif, tidak ada file yang berubah; ringkasan menandai hasil sebagai "simulasi".
- **Terlindungi:** item berstatus Terlindungi tidak dapat dicentang, dan permintaan hapus untuk path terlindungi ditolak oleh core meski dikirim manual.
- **File terkunci:** pembersihan folder cache dengan 1 file terkunci tetap menghapus file lain dan melaporkan 1 dilewati.
- **Aplikasi berjalan:** membersihkan cache Chrome saat Chrome terbuka menampilkan peringatan dan melewati item.

## 12. Risiko

| Risiko | Mitigasi |
|---|---|
| Bug penghapusan menyebabkan data hilang | Recycle Bin default, simulasi, validasi ganda di core, mode uji `--test-root`, uji otomatis di CI, Windows Sandbox untuk uji `.exe` |
| Antivirus/SmartScreen menandai aplikasi pembersih | Code signing pada rilis; hindari perilaku mencurigakan; dokumentasi jelas |
| Scan masih lambat di HDD | Fase cepat dulu, hasil bertahap, batas konkurensi sesuai jenis drive |
| Wails v3 baru stabil; API bisa berubah antar rilis mingguan | Pin versi persis di `go.mod`, upgrade sengaja |
| Ketergantungan WebView2 | Windows 11 dan Windows 10 terbaru sudah menyertakannya; installer bisa memeriksa dan memandu |
| Laptop developer terbatas (RAM/disk) | Toolchain di D:, tanpa C/C++ toolchain, tanpa framework JS berat |

## 13. Asumsi & pertanyaan terbuka

1. Stack yang diusulkan: Go + Wails v3 + frontend vanilla (lihat `design.md`). Perlu persetujuan.
2. Bahasa antarmuka v1: Indonesia; teks disiapkan agar bisa ditambah bahasa lain.
3. Distribusi awal: `.exe` portabel dan/atau installer; penandatanganan kode ditentukan kemudian.
4. Nama produk final dan ikon belum ditetapkan.
5. Apakah fase mendalam default aktif atau hanya di Mode Lanjutan? (usulan: aktif setelah fase cepat, bisa dibatalkan)
