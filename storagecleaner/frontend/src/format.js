/**
 * Format utilities
 */

/**
 * Format bytes to human-readable size (B, KB, MB, GB, TB)
 * @param {number} bytes - Size in bytes
 * @returns {string} Formatted size with unit
 */
export function formatSize(bytes) {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  
  const units = ["B", "KB", "MB", "GB", "TB"];
  const index = Math.floor(Math.log(bytes) / Math.log(1024));
  const size = bytes / Math.pow(1024, index);
  
  return size.toFixed(index === 0 ? 0 : 2) + " " + units[index];
}

/**
 * Format Unix timestamp to readable date string
 * @param {number} unixTime - Unix timestamp in seconds
 * @returns {string} Formatted date (e.g., "22 Des 2026")
 */
export function formatDate(unixTime) {
  if (!unixTime) return "-";
  
  const date = new Date(unixTime * 1000);
  const months = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", 
                  "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
  
  return `${date.getDate()} ${months[date.getMonth()]} ${date.getFullYear()}`;
}

/**
 * Format percentage with 1 decimal
 * @param {number} percent - Percentage value
 * @returns {string} Formatted percentage
 */
export function formatPercent(percent) {
  return (percent || 0).toFixed(1) + "%";
}

/**
 * Format tanggal+jam dari string ISO/RFC3339
 * @param {string} iso
 * @returns {string}
 */
export function formatDateTime(iso) {
  if (!iso) return "-";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return String(iso);
  const months = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
                  "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];
  const pad = (n) => String(n).padStart(2, "0");
  return `${date.getDate()} ${months[date.getMonth()]} ${date.getFullYear()} ${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

/**
 * Pilih otomatis hanya item berisiko "safe" untuk Pembersihan Cerdas.
 * Item review/hidden/protected tidak pernah dipilih otomatis.
 * @param {Array} items
 * @returns {Array}
 */
export function selectSafeItems(items) {
  if (!Array.isArray(items)) return [];
  return items.filter((item) => item && item.Risk === "safe" && item.Risk !== "protected");
}

/**
 * Filter hasil scan berdasarkan nama atau path (tidak peka huruf besar/kecil).
 * Query kosong mengembalikan semua item.
 * @param {Array} items
 * @param {string} query
 * @returns {Array}
 */
export function filterItems(items, query) {
  if (!Array.isArray(items)) return [];
  const q = String(query ?? "").trim().toLowerCase();
  if (!q) return [...items];
  return items.filter((item) => {
    const name = String(item?.Name ?? "").toLowerCase();
    const path = String(item?.Path ?? "").toLowerCase();
    return name.includes(q) || path.includes(q);
  });
}

/**
 * Ubah error teknis menjadi pesan bahasa manusia dengan langkah lanjutan.
 * @param {any} err
 * @param {string} context - "scan" | "clean" | "explorer" | "load"
 * @returns {{title: string, message: string, hint: string}}
 */
export function humanError(err, context = "umum") {
  const raw = String(err?.message ?? err ?? "");
  const lower = raw.toLowerCase();
  let message = "Terjadi kesalahan yang tidak terduga.";
  let hint = "Coba ulangi. Jika masih gagal, tutup lalu buka lagi aplikasi.";

  if (lower.includes("tidak ada file aman")) {
    message = "Tidak ada file aman yang bisa dibersihkan saat ini.";
    hint = "Coba pindai ulang nanti atau gunakan halaman File Besar untuk memilih manual.";
  } else if (lower.includes("sudah berjalan") || lower.includes("already running")) {
    message = "Pemindaian masih berjalan.";
    hint = "Tunggu sampai selesai atau tekan Batalkan.";
  } else if (lower.includes("tidak ditemukan") || lower.includes("not found") || lower.includes("no such file")) {
    message = "Item atau folder tidak ditemukan.";
    hint = "File mungkin sudah terhapus. Coba pindai ulang.";
  } else if (lower.includes("akses") || lower.includes("access") || lower.includes("permission") || lower.includes("denied")) {
    message = "Aplikasi tidak punya izin untuk membuka bagian ini.";
    hint = "Jalankan sebagai administrator atau lewati item ini.";
  } else if (lower.includes("timeout") || lower.includes("batas waktu")) {
    message = "Proses memakan waktu terlalu lama.";
    hint = "Coba lagi dengan item yang lebih sedikit.";
  } else if (context === "scan") {
    message = "Pemindaian gagal dijalankan.";
    hint = "Pastikan drive terpasang dan coba pindai ulang.";
  } else if (context === "clean") {
    message = "Pembersihan gagal dijalankan.";
    hint = "Coba matikan aplikasi yang memakai file tersebut lalu ulangi.";
  } else if (context === "explorer") {
    message = "Tidak bisa membuka folder di Explorer.";
    hint = "Folder mungkin sudah terhapus. Coba pindai ulang.";
  } else if (context === "load") {
    message = "Gagal memuat data.";
    hint = "Coba muat ulang halaman atau buka lagi aplikasi.";
  }

  return {
    title: "Terjadi Kendala",
    message,
    hint: `${hint} Detail teknis: ${raw || "tidak ada"} (lihat cleaner.log).`,
  };
}
