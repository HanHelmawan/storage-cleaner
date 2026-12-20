# AGENTS.md — Storage Cleaner Pro

Baca `docs/prd.md` dan `docs/design.md` sebelum mengerjakan tugas apa pun. Keduanya adalah sumber kebenaran.

## Stack
- Go (≥ 1.26) + Wails v3 (versi dipin di `go.mod`), frontend vanilla HTML/CSS/JS.
- Hanya Windows. Tanpa CGO. Tanpa framework JS atau pustaka chart.

## Aturan keras (jangan dilanggar)
1. **Jangan pernah menjalankan penghapusan pada data nyata.** Uji hanya dengan `--test-root` pada `testdata/`, di Windows Sandbox, atau di CI. Scan pada data nyata hanya baca-saja/simulasi.
2. UI hanya mengirim **ID item**, tidak pernah path mentah, ke fungsi pembersihan.
3. Pemeriksaan `internal/safety` wajib dipanggil **saat penghapusan**, bukan hanya saat scan.
4. Default aksi adalah Recycle Bin; hapus permanen butuh konfirmasi eksplisit.
5. Tidak ada akses jaringan, telemetri, service latar belakang, atau entri startup.
6. Scan tidak boleh berjalan di thread UI, harus bisa dibatalkan, dan melintasi disk **satu kali**.
7. Jangan menyimpan semua file di memori; simpan agregat per folder dan top-N saja.
8. `reference/legacy-powershell/` **hanya untuk dibaca**. Jangan menjalankan skrip di dalamnya (skrip itu menghapus file sungguhan) dan jangan menyalin PowerShell baris demi baris; pelajari perilakunya lalu tulis ulang dalam Go.
9. Jangan menjalankan perintah terminal yang menghapus atau memindahkan file di luar folder proyek.
10. Setiap perubahan pada `rules/rules.json` atau `internal/safety` wajib disertai test dan ditandai jelas untuk ditinjau manual.

## Cara kerja
- Kerjakan **satu milestone per permintaan** (M0–M5 di `docs/prd.md`). Jangan loncat.
- Tampilkan rencana sebelum mengubah banyak file; tulis test untuk `internal/safety` dan `internal/scanner`.
- Jalankan `go vet ./...` dan `go test ./...` sebelum menyatakan selesai.
- Commit kecil dengan pesan jelas per langkah.
- Teks antarmuka berbahasa Indonesia, sederhana, tanpa jargon.
