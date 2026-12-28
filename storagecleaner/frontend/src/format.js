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
