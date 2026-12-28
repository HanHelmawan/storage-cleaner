/**
 * Main application entry point
 */

import { call, on } from "./api.js";
import { formatSize, formatDate, formatPercent } from "./format.js";

// State
let state = {
  drives: [],
  scanResults: [],
  scanning: false,
  selectedItems: new Set(),
  categoryStats: {},
  testMode: false,
};

/**
 * Initialize application
 */
async function init() {
  console.log("🚀 Storage Cleaner starting...");

  // Setup event listeners
  setupEventListeners();

  // Load initial data
  await loadDrives();

  // Check test mode
  try {
    state.testMode = await call("GetTestMode");
    if (state.testMode) {
      document.getElementById("test-mode-banner").style.display = "block";
    }
  } catch (err) {
    console.warn("Could not get test mode:", err);
  }

  // Setup progress and done event listeners
  on("scan:progress", onScanProgress);
  on("scan:items", onScanItems);
  on("scan:done", onScanDone);

  console.log("✅ Application initialized");
}

/**
 * Load drives and populate UI
 */
async function loadDrives() {
  try {
    state.drives = await call("ListDrives");
    renderDrives();
  } catch (err) {
    console.error("Failed to load drives:", err);
    alert("Gagal memuat daftar drive: " + err);
  }
}

/**
 * Render drive cards
 */
function renderDrives() {
  const container = document.getElementById("drives-container");
  container.innerHTML = "";

  state.drives.forEach((drive) => {
    const card = createDriveCard(drive);
    container.appendChild(card);
  });
}

/**
 * Create a drive card element
 */
function createDriveCard(drive) {
  const card = document.createElement("div");
  card.className = "drive-card";

  const statusClass =
    drive.UsedPercent >= 90
      ? "critical"
      : drive.UsedPercent >= 70
        ? "warning"
        : "safe";
  const statusText =
    drive.UsedPercent >= 90
      ? "Kritis"
      : drive.UsedPercent >= 70
        ? "Waspada"
        : "Aman";

  const fillPercent = Math.min(100, Math.max(0, drive.UsedPercent));

  card.innerHTML = `
    <div class="drive-header">
      <div class="drive-label">${escapeHtml(drive.Letter)}: ${escapeHtml(drive.Label)}</div>
      <div class="drive-status ${statusClass}">
        <span>${statusText}</span>
      </div>
    </div>
    <div class="drive-info">
      <span>${escapeHtml(drive.FileSystem || "NTFS")}</span>
      <span>${formatPercent(drive.UsedPercent)}</span>
    </div>
    <div class="drive-bar">
      <div class="drive-bar-fill ${statusClass}" style="width: ${fillPercent}%"></div>
    </div>
    <div class="drive-footer">
      <span>${formatSize(drive.UsedBytes)} / ${formatSize(drive.TotalBytes)}</span>
      <span>${formatSize(drive.FreeBytes)} bebas</span>
    </div>
  `;

  return card;
}

/**
 * Handle scan progress event
 */
function onScanProgress(event) {
  const bar = document.getElementById("progress-bar");
  const percentEl = document.getElementById("progress-percent");

  if (typeof event.Percentage === "number" && event.Percentage >= 0) {
    bar.classList.remove("indeterminate");
    bar.style.width = event.Percentage + "%";
    percentEl.textContent = event.Percentage + "%";
  } else {
    // Persentase belum bisa dihitung (mis. mode uji): tampilkan animasi.
    bar.classList.add("indeterminate");
    percentEl.textContent = "";
  }

  if (event.FilesScanned !== undefined) {
    const phaseLabel = event.Phase === "quick" ? "Pemindaian cepat" : "Pemindaian mendalam";
    document.getElementById("progress-text").textContent =
      `${phaseLabel}... ${event.FilesScanned} file`;
  }
}

/**
 * Handle scan items event (batch)
 */
function onScanItems(event) {
  if (!event.Items) return;

  state.scanResults.push(...event.Items);

  // Batasi memori: simpan hanya 1000 item terbesar.
  const MAX_RESULTS = 1000;
  if (state.scanResults.length > MAX_RESULTS) {
    state.scanResults.sort((a, b) => (b.SizeBytes || 0) - (a.SizeBytes || 0));
    state.scanResults.length = MAX_RESULTS;
  }

  // Update category stats (dari semua item yang diterima)
  event.Items.forEach((item) => {
    const cat = item.Category || "other";
    if (!state.categoryStats[cat]) {
      state.categoryStats[cat] = { count: 0, size: 0 };
    }
    state.categoryStats[cat].count += 1;
    state.categoryStats[cat].size += item.SizeBytes || 0;
  });

  // Render top 10 files
  renderFilesTable();

  // Update donut
  renderDonut();

  // Update halaman File Besar jika sedang dibuka
  const largePage = document.getElementById("page-large");
  if (largePage && largePage.style.display !== "none") {
    renderLargeFilesTable();
  }
}

/**
 * Handle scan done event
 */
function onScanDone(event) {
  state.scanning = false;

  // Hide progress bar
  document.getElementById("scan-progress-container").style.display = "none";
  document.getElementById("progress-bar").classList.remove("indeterminate");

  if (event.Cancelled) {
    alert("🛑 Pemindaian dibatalkan");
  } else if (event.Error) {
    alert("❌ Error: " + event.Error);
  } else {
    alert(
      `✅ Pemindaian selesai!\n${event.ItemCount} item, ${formatSize(event.TotalSize)}`
    );
  }

  // Re-enable rescan button
  document.getElementById("rescan-btn").disabled = false;
}

/**
 * Escape text sebelum dimasukkan ke innerHTML.
 * Nama/path file berasal dari disk dan tidak boleh dipercaya sebagai HTML.
 */
function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

/**
 * Render files table (top 10)
 */
function renderFilesTable() {
  const tbody = document.getElementById("files-tbody");
  tbody.innerHTML = "";

  // Sort by size, limit to 10
  const sorted = [...state.scanResults].sort(
    (a, b) => (b.SizeBytes || 0) - (a.SizeBytes || 0)
  );
  const top10 = sorted.slice(0, 10);

  top10.forEach((item) => {
    const row = document.createElement("tr");
    const id = escapeHtml(item.ID);
    row.innerHTML = `
      <td><input type="checkbox" class="file-checkbox" data-id="${id}" ${state.selectedItems.has(item.ID) ? "checked" : ""} /></td>
      <td>
        <div class="file-name">${escapeHtml(item.Name)}</div>
        <div class="file-path">${escapeHtml(item.Path)}</div>
      </td>
      <td>${formatDate(item.LastModUnix)}</td>
      <td class="file-size">${formatSize(item.SizeBytes)}</td>
      <td class="file-actions">
        <button class="icon-btn open-explorer-btn" data-id="${id}" title="Buka">📂</button>
      </td>
    `;
    tbody.appendChild(row);
  });

  // Add checkbox listeners
  document.querySelectorAll(".file-checkbox").forEach((cb) => {
    cb.addEventListener("change", onFileCheckboxChange);
  });

  // Add explorer button listeners
  document.querySelectorAll(".open-explorer-btn").forEach((btn) => {
    btn.addEventListener("click", () => openInExplorer(btn.dataset.id));
  });
}

/**
 * Buka item di Explorer (UI hanya mengirim ID)
 */
async function openInExplorer(itemId) {
  try {
    await call("OpenInExplorer", itemId);
  } catch (err) {
    console.error("OpenInExplorer failed:", err);
    alert("Gagal membuka Explorer: " + err);
  }
}

/**
 * Render donut chart
 */
function renderDonut() {
  const svg = document.getElementById("donut-svg");
  const legend = document.getElementById("donut-legend");

  svg.innerHTML = "";
  legend.innerHTML = "";

  const categories = Object.entries(state.categoryStats).sort(
    (a, b) => b[1].size - a[1].size
  );
  if (categories.length === 0) return;

  const total = categories.reduce((sum, [, data]) => sum + data.size, 0);
  if (total === 0) return;

  const colors = {
    video: "#ef4444",
    app: "#3b82f6",
    doc: "#10b981",
    cache: "#f59e0b",
    other: "#8b5cf6",
  };

  const labels = {
    video: "Video/Media",
    app: "Aplikasi/Game",
    doc: "Dokumen",
    cache: "Cache/Temp",
    other: "Lainnya",
  };

  let currentAngle = -90; // Start at top

  categories.forEach(([category, data]) => {
    const percentage = (data.size / total) * 100;
    const sliceAngle = (percentage / 100) * 360;

    const startAngle = currentAngle;
    const endAngle = startAngle + sliceAngle;
    const color = colors[category] || colors.other;

    // Satu arc SVG tidak bisa menggambar lingkaran penuh (start == end);
    // pecah menjadi dua setengah lingkaran.
    const segments =
      sliceAngle >= 359.999
        ? [
            [startAngle, startAngle + 180],
            [startAngle + 180, startAngle + 360],
          ]
        : [[startAngle, endAngle]];

    segments.forEach(([s, e]) => {
      const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
      path.setAttribute("d", createDonutSlice(125, 125, 80, 50, s, e));
      path.setAttribute("fill", color);
      path.setAttribute("stroke", "white");
      path.setAttribute("stroke-width", "2");
      svg.appendChild(path);
    });

    // Add legend item
    const legendItem = document.createElement("div");
    legendItem.className = "legend-item";
    legendItem.innerHTML = `
      <div class="legend-color" style="background-color: ${color}"></div>
      <div class="legend-label">
        <span>${labels[category] || category}</span>
        <span class="legend-value">${formatSize(data.size)} (${percentage.toFixed(1)}%)</span>
      </div>
    `;
    legend.appendChild(legendItem);

    currentAngle = endAngle;
  });

  // Add center text (total)
  const text = document.createElementNS("http://www.w3.org/2000/svg", "text");
  text.setAttribute("x", "125");
  text.setAttribute("y", "125");
  text.setAttribute("text-anchor", "middle");
  text.setAttribute("dominant-baseline", "central");
  text.setAttribute("font-size", "16");
  text.setAttribute("font-weight", "600");
  text.textContent = formatSize(total);
  svg.appendChild(text);
}

/**
 * Create donut slice path (SVG)
 */
function createDonutSlice(cx, cy, radius, innerRadius, startAngle, endAngle) {
  const start = polarToCartesian(cx, cy, radius, endAngle);
  const end = polarToCartesian(cx, cy, radius, startAngle);
  const innerStart = polarToCartesian(cx, cy, innerRadius, endAngle);
  const innerEnd = polarToCartesian(cx, cy, innerRadius, startAngle);

  const largeArc = endAngle - startAngle > 180 ? 1 : 0;

  return [
    `M ${start.x} ${start.y}`,
    `A ${radius} ${radius} 0 ${largeArc} 0 ${end.x} ${end.y}`,
    `L ${innerEnd.x} ${innerEnd.y}`,
    `A ${innerRadius} ${innerRadius} 0 ${largeArc} 1 ${innerStart.x} ${innerStart.y}`,
    `Z`,
  ].join(" ");
}

/**
 * Convert polar to cartesian coordinates
 */
function polarToCartesian(cx, cy, radius, angle) {
  const rad = ((angle % 360) * Math.PI) / 180;
  return {
    x: cx + radius * Math.cos(rad),
    y: cy + radius * Math.sin(rad),
  };
}

/**
 * Handle file checkbox change
 */
function onFileCheckboxChange(event) {
  const id = event.target.dataset.id;
  if (event.target.checked) {
    state.selectedItems.add(id);
  } else {
    state.selectedItems.delete(id);
  }
  updateActionBar();
}

/**
 * Update action bar visibility and info
 */
function updateActionBar() {
  const bar = document.getElementById("action-bar");
  if (state.selectedItems.size === 0) {
    bar.style.display = "none";
  } else {
    bar.style.display = "flex";
    const totalSize = [...state.selectedItems].reduce((sum, id) => {
      const item = state.scanResults.find((i) => i.ID === id);
      return sum + (item?.SizeBytes || 0);
    }, 0);
    document.getElementById("selection-info").textContent = `Terpilih: ${state.selectedItems.size} item (${formatSize(totalSize)})`;
  }
}

/**
 * Switch page
 */
function switchPage(page) {
  // Hide all pages
  document.querySelectorAll(".page-content").forEach((p) => {
    p.style.display = "none";
  });

  // Show selected page
  const pageEl = document.getElementById(`page-${page}`);
  if (pageEl) {
    pageEl.style.display = "block";
  }

  // Update nav active state
  document.querySelectorAll(".nav-item").forEach((link) => {
    if (link.dataset.page === page) {
      link.classList.add("active");
    } else {
      link.classList.remove("active");
    }
  });

  // Update header title
  const titles = {
    dashboard: "Dasbor Penyimpanan",
    explore: "Jelajah File",
    large: "File Besar",
  };
  document.getElementById("page-title").textContent = titles[page] || "Storage Cleaner";
  document.getElementById("page-desc").textContent =
    page === "dashboard"
      ? "Lihat penggunaan disk dan hapus file sampah"
      : page === "explore"
        ? "Jelajahi file per kategori"
        : "File dan folder dengan ukuran terbesar";

  // Update table if large files
  if (page === "large") {
    renderLargeFilesTable();
  }
}

/**
 * Render large files table (top 20)
 */
function renderLargeFilesTable() {
  const tbody = document.getElementById("large-files-tbody");
  tbody.innerHTML = "";

  // Sort by size, limit to 20
  const sorted = [...state.scanResults].sort(
    (a, b) => (b.SizeBytes || 0) - (a.SizeBytes || 0)
  );
  const top20 = sorted.slice(0, 20);

  if (top20.length === 0) {
    tbody.innerHTML = '<tr><td colspan="5" class="text-muted">Lakukan pindai untuk melihat file besar</td></tr>';
    return;
  }

  top20.forEach((item) => {
    const row = document.createElement("tr");
    const id = escapeHtml(item.ID);
    row.innerHTML = `
      <td><input type="checkbox" class="file-checkbox-large" data-id="${id}" ${state.selectedItems.has(item.ID) ? "checked" : ""} /></td>
      <td>
        <div class="file-name">${escapeHtml(item.Name)}</div>
        <div class="file-path">${escapeHtml(item.Path)}</div>
      </td>
      <td>${formatDate(item.LastModUnix)}</td>
      <td class="file-size">${formatSize(item.SizeBytes)}</td>
      <td class="file-actions">
        <button class="icon-btn open-explorer-btn" data-id="${id}" title="Buka">📂</button>
      </td>
    `;
    tbody.appendChild(row);
  });

  // Add checkbox listeners
  document.querySelectorAll(".file-checkbox-large").forEach((cb) => {
    cb.addEventListener("change", onFileCheckboxChange);
  });

  // Add explorer button listeners
  document.querySelectorAll(".open-explorer-btn").forEach((btn) => {
    btn.addEventListener("click", () => openInExplorer(btn.dataset.id));
  });
}

/**
 * Setup event listeners
 */
function setupEventListeners() {
  // Page navigation
  document.querySelectorAll(".nav-item").forEach((link) => {
    link.addEventListener("click", (e) => {
      e.preventDefault();
      const page = link.dataset.page;
      switchPage(page);
    });
  });

  document.getElementById("rescan-btn").addEventListener("click", startScan);
  document.getElementById("cancel-scan-btn").addEventListener(
    "click",
    cancelScan
  );

  const selectAll = document.getElementById("select-all");
  if (selectAll) {
    selectAll.addEventListener("change", (e) => {
      document.querySelectorAll(".file-checkbox").forEach((cb) => {
        cb.checked = e.target.checked;
        cb.dispatchEvent(new Event("change"));
      });
    });
  }

  const selectAllLarge = document.getElementById("select-all-large");
  if (selectAllLarge) {
    selectAllLarge.addEventListener("change", (e) => {
      document.querySelectorAll(".file-checkbox-large").forEach((cb) => {
        cb.checked = e.target.checked;
        cb.dispatchEvent(new Event("change"));
      });
    });
  }
}

/**
 * Start scan
 */
async function startScan() {
  if (state.scanning) return;

  state.scanning = true;
  state.scanResults = [];
  state.categoryStats = {};
  state.selectedItems.clear();

  // Show progress bar
  const progressBar = document.getElementById("progress-bar");
  progressBar.classList.remove("indeterminate");
  progressBar.style.width = "0%";
  document.getElementById("progress-percent").textContent = "0%";
  document.getElementById("progress-text").textContent = "Memindai...";
  document.getElementById("scan-progress-container").style.display = "flex";
  document.getElementById("rescan-btn").disabled = true;

  try {
    const opts = {
      Drive: state.drives[0]?.Letter || "C",
      PhaseQuick: true,
      PhaseDeep: true,
      TopNCount: 500,
      MinFileSize: 100 * 1024 * 1024,
    };
    await call("StartScan", opts);
  } catch (err) {
    console.error("Scan error:", err);
    alert("Error starting scan: " + err);
    state.scanning = false;
    document.getElementById("scan-progress-container").style.display = "none";
    document.getElementById("rescan-btn").disabled = false;
  }
}

/**
 * Cancel scan
 */
async function cancelScan() {
  try {
    await call("CancelScan");
  } catch (err) {
    console.error("Cancel error:", err);
  }
}

// Initialize on page load
document.addEventListener("DOMContentLoaded", init);
