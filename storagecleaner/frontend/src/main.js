/**
 * Main application entry point
 */

import { call, on } from "./api.js";
import {
  formatSize,
  formatDate,
  formatPercent,
  formatDateTime,
  selectSafeItems,
  filterItems,
  humanError,
} from "./format.js";

// State
let state = {
  drives: [],
  scanResults: [],
  scanning: false,
  selectedItems: new Set(),
  categoryStats: {},
  testMode: false,
  cleanMode: "recycle",
  cleanIds: [],
  cleanRunning: false,
  cleanSimulate: true,
  cleanReport: null,
  smartFlow: false,
  smartScanning: false,
  settings: {
    AdvancedMode: false,
    SimulateByDefault: true,
    BigFileThresholdBytes: 100 * 1024 * 1024,
    Language: "id",
    OnboardingDone: false,
  },
  onboardingStep: 1,
};

/**
 * Tampilkan pesan kesalahan ramah pengguna (bukan alert teknis).
 */
function showError(err, context = "umum") {
  const info = humanError(err, context);
  document.getElementById("error-title").textContent = info.title;
  document.getElementById("error-text").innerHTML =
    `<div>${escapeHtml(info.message)}</div><div class="text-muted">${escapeHtml(info.hint)}</div>`;
  document.getElementById("error-banner").style.display = "flex";
}

function hideError() {
  document.getElementById("error-banner").style.display = "none";
}

const RISK_LABELS = {
  safe: "Aman",
  review: "Periksa dulu",
  hidden: "Tersembunyi",
  protected: "Terlindungi",
};

function riskBadge(item) {
  const risk = item.Risk || "review";
  const label = RISK_LABELS[risk] || risk;
  return `<span class="risk-badge ${escapeHtml(risk)}">${escapeHtml(label)}</span>`;
}

/**
 * Initialize application
 */
async function init() {
  console.log("🚀 Storage Cleaner starting...");

  // Setup event listeners
  setupEventListeners();

  // Muat pengaturan dulu (mode lanjutan, onboarding)
  try {
    const loaded = await call("GetSettings");
    if (loaded) state.settings = loaded;
  } catch (err) {
    console.warn("Could not load settings:", err);
  }
  applySettingsToUI();

  // Load initial data
  await loadDrives();
  await loadLastScan();

  // Check test mode
  try {
    state.testMode = await call("GetTestMode");
    if (state.testMode) {
      document.getElementById("test-mode-banner").style.display = "block";
    }
  } catch (err) {
    console.warn("Could not get test mode:", err);
  }

  // Onboarding saat pertama dibuka
  if (!state.settings.OnboardingDone) {
    openOnboarding();
  }

  // Setup progress and done event listeners
  on("scan:progress", onScanProgress);
  on("scan:items", onScanItems);
  on("scan:done", onScanDone);
  on("clean:progress", onCleanProgress);
  on("clean:done", onCleanDone);

  console.log("✅ Application initialized");
}

/**
 * Terapkan pengaturan ke UI (Mode Lanjutan, ambang, tombol permanen).
 */
function applySettingsToUI() {
  const advanced = !!state.settings.AdvancedMode;
  const toggle = document.getElementById("advanced-mode-toggle");
  if (toggle) toggle.checked = advanced;

  const advOptions = document.getElementById("advanced-options");
  if (advOptions) advOptions.style.display = advanced ? "flex" : "none";

  const permBtn = document.getElementById("permanent-btn");
  if (permBtn) permBtn.style.display = advanced ? "inline-flex" : "none";

  const mb = Math.max(1, Math.round((state.settings.BigFileThresholdBytes || 0) / (1024 * 1024)));
  const thresholdInput = document.getElementById("big-file-threshold-mb");
  if (thresholdInput && !thresholdInput.matches(":focus")) {
    thresholdInput.value = String(mb || 100);
  }
}

async function saveSettings() {
  try {
    await call("SaveSettings", state.settings);
  } catch (err) {
    console.warn("SaveSettings failed:", err);
    showError(err, "umum");
  }
}

function openOnboarding() {
  state.onboardingStep = 1;
  renderOnboardingStep();
  document.getElementById("onboarding-modal").style.display = "flex";
}

function renderOnboardingStep() {
  for (let i = 1; i <= 3; i++) {
    const el = document.getElementById(`onboarding-step-${i}`);
    if (el) el.style.display = i === state.onboardingStep ? "block" : "none";
  }
  const nextBtn = document.getElementById("onboarding-next-btn");
  nextBtn.textContent = state.onboardingStep >= 3 ? "Mulai" : "Lanjut";
}

async function finishOnboarding() {
  document.getElementById("onboarding-modal").style.display = "none";
  state.settings.OnboardingDone = true;
  try {
    await call("CompleteOnboarding");
  } catch (err) {
    console.warn("CompleteOnboarding failed:", err);
  }
}

async function loadLastScan() {
  try {
    const summary = await call("GetLastScan");
    const el = document.getElementById("last-scan-info");
    if (!el) return;
    if (summary && summary.Time) {
      el.textContent =
        `Pindai terakhir: ${formatDateTime(summary.Time)} • ` +
        `${summary.ItemCount ?? 0} item, ${formatSize(summary.TotalSize || 0)}`;
    } else {
      el.textContent = "Belum ada pemindaian tersimpan.";
    }
  } catch (err) {
    console.warn("GetLastScan failed:", err);
  }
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
    showError(err, "load");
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
    const text = `${phaseLabel}... ${event.FilesScanned} file`;
    document.getElementById("progress-text").textContent = text;
    if (state.smartScanning) {
      document.getElementById("smart-progress-text").textContent = text;
      const smartBar = document.getElementById("smart-progress-bar");
      const smartPercent = document.getElementById("smart-progress-percent");
      if (typeof event.Percentage === "number" && event.Percentage >= 0) {
        smartBar.classList.remove("indeterminate");
        smartBar.style.width = event.Percentage + "%";
        smartPercent.textContent = event.Percentage + "%";
      } else {
        smartBar.classList.add("indeterminate");
        smartPercent.textContent = "";
      }
    }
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

  const wasSmart = state.smartScanning;
  state.smartScanning = false;
  if (wasSmart) {
    document.getElementById("smart-progress-container").style.display = "none";
    document.getElementById("smart-scan-btn").disabled = false;
  }

  if (event.Cancelled) {
    if (!wasSmart) showError(new Error("Pemindaian dibatalkan"), "scan");
  } else if (event.Error) {
    showError(new Error(event.Error), "scan");
  } else {
    if (!wasSmart) {
      // Ringkasan singkat ditampilkan di dasbor, bukan alert yang mengganggu.
      document.getElementById("last-scan-info").textContent =
        `Pemindaian selesai: ${event.ItemCount} item, ${formatSize(event.TotalSize)}`;
    }
  }

  // Re-enable rescan button
  document.getElementById("rescan-btn").disabled = false;

  // Alur Pembersihan Cerdas: otomatis pilih item Aman lalu buka Tinjau.
  if (wasSmart && !event.Cancelled && !event.Error) {
    const safeItems = selectSafeItems(state.scanResults);
    if (safeItems.length === 0) {
      showError(
        new Error("Tidak ada file aman yang bisa dibersihkan saat ini."),
        "scan"
      );
      return;
    }
    const ids = safeItems.map((i) => i.ID);
    openReview("recycle", ids, true);
  }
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
    const isProtected = item.Risk === "protected";
    row.innerHTML = `
      <td><input type="checkbox" class="file-checkbox" data-id="${id}" ${state.selectedItems.has(item.ID) ? "checked" : ""} ${isProtected ? "disabled title=\"Item terlindungi tidak dapat dihapus\"" : ""} /></td>
      <td>
        <div class="file-name">${escapeHtml(item.Name)}${riskBadge(item)}</div>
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
    showError(err, "explorer");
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
  if (event.target.disabled) {
    event.target.checked = false;
    return;
  }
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
    smart: "Pembersih Cerdas",
    history: "Riwayat & Sampah",
  };
  const descriptions = {
    dashboard: "Lihat penggunaan disk dan hapus file sampah",
    explore: "Jelajahi file per kategori",
    large: "File dan folder dengan ukuran terbesar",
    smart: "Pindai, tinjau, lalu bersihkan file sampah dengan aman",
    history: "Catatan pembersihan dan akses Recycle Bin",
  };
  document.getElementById("page-title").textContent = titles[page] || "Storage Cleaner";
  document.getElementById("page-desc").textContent = descriptions[page] || "";

  // Update table if large files
  if (page === "large") {
    renderLargeFilesTable();
  }
  if (page === "history") {
    renderHistory();
  }
}

/**
 * Render halaman Riwayat & Sampah dari history.json.
 */
async function renderHistory() {
  const tbody = document.getElementById("history-tbody");
  tbody.innerHTML = '<tr><td colspan="5" class="text-muted">Memuat riwayat...</td></tr>';
  try {
    const entries = (await call("GetHistory")) || [];
    if (entries.length === 0) {
      tbody.innerHTML = '<tr><td colspan="5" class="text-muted">Belum ada riwayat pembersihan.</td></tr>';
      return;
    }
    tbody.innerHTML = "";
    entries.forEach((e) => {
      const modeLabel = e.Simulated
        ? "Simulasi"
        : e.Mode === "permanent"
          ? "Hapus permanen"
          : "Recycle Bin";
      const statusParts = [];
      if (e.Deleted) statusParts.push(`${e.Deleted} berhasil`);
      if (e.Skipped) statusParts.push(`${e.Skipped} dilewati`);
      if (e.Failed) statusParts.push(`${e.Failed} gagal`);
      const row = document.createElement("tr");
      row.innerHTML = `
        <td>${escapeHtml(formatDateTime(e.Time))}</td>
        <td>${escapeHtml(modeLabel)}</td>
        <td>${escapeHtml(formatSize(e.FreedBytes || 0))}</td>
        <td>${escapeHtml(e.ItemCount ?? 0)}</td>
        <td>${escapeHtml(statusParts.join(", ") || "-")}</td>
      `;
      tbody.appendChild(row);
    });
  } catch (err) {
    console.error("GetHistory failed:", err);
    tbody.innerHTML = '<tr><td colspan="5" class="text-muted">Gagal memuat riwayat.</td></tr>';
    showError(err, "load");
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
    const isProtected = item.Risk === "protected";
    row.innerHTML = `
      <td><input type="checkbox" class="file-checkbox-large" data-id="${id}" ${state.selectedItems.has(item.ID) ? "checked" : ""} ${isProtected ? "disabled title=\"Item terlindungi tidak dapat dihapus\"" : ""} /></td>
      <td>
        <div class="file-name">${escapeHtml(item.Name)}${riskBadge(item)}</div>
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
        if (cb.disabled) return;
        cb.checked = e.target.checked;
        cb.dispatchEvent(new Event("change"));
      });
    });
  }

  const selectAllLarge = document.getElementById("select-all-large");
  if (selectAllLarge) {
    selectAllLarge.addEventListener("change", (e) => {
      document.querySelectorAll(".file-checkbox-large").forEach((cb) => {
        if (cb.disabled) return;
        cb.checked = e.target.checked;
        cb.dispatchEvent(new Event("change"));
      });
    });
  }

  document.getElementById("review-btn").addEventListener("click", () => openReview("recycle"));
  document.getElementById("recycle-btn").addEventListener("click", () => openReview("recycle"));
  document.getElementById("permanent-btn").addEventListener("click", () => {
    if (!state.settings.AdvancedMode) return;
    openReview("permanent");
  });
  document.getElementById("review-cancel-btn").addEventListener("click", closeCleanModal);
  document.getElementById("review-confirm-btn").addEventListener("click", confirmClean);
  document.getElementById("clean-close-btn").addEventListener("click", closeCleanModal);
  document.getElementById("simulate-checkbox").addEventListener("change", (e) => {
    state.cleanSimulate = e.target.checked;
    updateConfirmButton();
  });
  document.getElementById("permanent-confirm-checkbox").addEventListener("change", updateConfirmButton);

  // Mode Lanjutan
  document.getElementById("advanced-mode-toggle").addEventListener("change", (e) => {
    state.settings.AdvancedMode = e.target.checked;
    applySettingsToUI();
    saveSettings();
  });
  document.getElementById("deep-scan-toggle").addEventListener("change", (e) => {
    state.settings.DeepScan = e.target.checked;
    saveSettings();
  });
  document.getElementById("big-file-threshold-mb").addEventListener("change", (e) => {
    const mb = Math.max(1, Number(e.target.value) || 100);
    state.settings.BigFileThresholdBytes = mb * 1024 * 1024;
    saveSettings();
  });

  // Pembersihan Cerdas
  document.getElementById("smart-scan-btn").addEventListener("click", startSmartClean);
  document.getElementById("smart-cancel-btn").addEventListener("click", cancelScan);

  // Riwayat
  document.getElementById("open-recycle-bin-btn").addEventListener("click", async () => {
    try {
      await call("OpenRecycleBin");
    } catch (err) {
      showError(err, "explorer");
    }
  });

  // Onboarding
  document.getElementById("onboarding-next-btn").addEventListener("click", () => {
    if (state.onboardingStep >= 3) {
      finishOnboarding();
    } else {
      state.onboardingStep += 1;
      renderOnboardingStep();
    }
  });
  document.getElementById("onboarding-skip-btn").addEventListener("click", finishOnboarding);

  // Error banner
  document.getElementById("error-close-btn").addEventListener("click", hideError);

  // Pencarian Ctrl+K
  document.addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      document.getElementById("search-input").focus();
      document.getElementById("search-input").select();
    } else if (e.key === "Escape") {
      hideSearchResults();
    }
  });
  document.getElementById("search-input").addEventListener("input", (e) => {
    renderSearchResults(e.target.value);
  });
  document.addEventListener("click", (e) => {
    const box = document.querySelector(".search-box");
    if (box && !box.contains(e.target)) hideSearchResults();
  });
}

/**
 * Mulai alur Pembersihan Cerdas: Pindai → Tinjau → Bersihkan.
 */
async function startSmartClean() {
  if (state.scanning) return;
  state.smartFlow = true;
  state.smartScanning = true;

  const bar = document.getElementById("smart-progress-bar");
  bar.classList.remove("indeterminate");
  bar.style.width = "0%";
  document.getElementById("smart-progress-percent").textContent = "0%";
  document.getElementById("smart-progress-text").textContent = "Memindai...";
  document.getElementById("smart-progress-container").style.display = "flex";
  document.getElementById("smart-scan-btn").disabled = true;

  try {
    await startScan();
  } catch (err) {
    state.smartScanning = false;
    document.getElementById("smart-progress-container").style.display = "none";
    document.getElementById("smart-scan-btn").disabled = false;
    showError(err, "scan");
  }
}

let searchMatches = [];

function renderSearchResults(query) {
  const box = document.getElementById("search-results");
  searchMatches = filterItems(state.scanResults, query).slice(0, 20);
  if (!String(query || "").trim()) {
    hideSearchResults();
    return;
  }
  if (searchMatches.length === 0) {
    box.innerHTML = '<div class="search-empty text-muted">Tidak ada file yang cocok.</div>';
    box.style.display = "block";
    return;
  }
  box.innerHTML = "";
  searchMatches.forEach((item) => {
    const row = document.createElement("button");
    row.type = "button";
    row.className = "search-result";
    row.innerHTML = `
      <span class="file-name">${escapeHtml(item.Name)}</span>
      <span class="file-path">${escapeHtml(item.Path)}</span>
      <span class="file-size">${escapeHtml(formatSize(item.SizeBytes || 0))}</span>
    `;
    row.addEventListener("click", () => {
      if (item.Risk !== "protected") {
        state.selectedItems.add(item.ID);
        updateActionBar();
        renderFilesTable();
        renderLargeFilesTable();
      }
      hideSearchResults();
    });
    box.appendChild(row);
  });
  box.style.display = "block";
}

function hideSearchResults() {
  const box = document.getElementById("search-results");
  if (box) box.style.display = "none";
}

/**
 * Buka layar Tinjau untuk item terpilih.
 * UI hanya mengirim ID item; path tidak pernah dikirim ke backend.
 */
async function openReview(mode, idsOverride = null, smart = false) {
  if (state.cleanRunning) return;
  const ids = idsOverride || [...state.selectedItems];
  if (ids.length === 0) return;

  state.cleanMode = mode;
  state.cleanIds = ids;
  if (!smart) state.smartFlow = false;
  // Simulasi selalu aktif secara default saat layar Tinjau dibuka.
  document.getElementById("simulate-checkbox").checked = true;
  state.cleanSimulate = true;
  state.cleanReport = null;

  const permanent = mode === "permanent";
  document.getElementById("permanent-confirm-wrap").style.display = permanent ? "block" : "none";
  document.getElementById("permanent-confirm-checkbox").checked = false;

  document.getElementById("review-mode-info").textContent = permanent
    ? "Mode: Hapus permanen. File tidak masuk Recycle Bin dan tidak bisa dipulihkan."
    : "Mode: Pindah ke Recycle Bin (default). File masih bisa dipulihkan dari Recycle Bin.";

  // Tampilkan daftar item terpilih dari hasil scan.
  const listEl = document.getElementById("review-list");
  listEl.innerHTML = "";
  let totalSize = 0;
  state.cleanIds.forEach((id) => {
    const item = state.scanResults.find((i) => i.ID === id);
    if (!item) return;
    totalSize += item.SizeBytes || 0;
    const row = document.createElement("div");
    row.className = "review-row";
    const what = item.What ? `<div class="review-explain"><strong>Apa ini?</strong> ${escapeHtml(item.What)}</div>` : "";
    const safe = item.Safe ? `<div class="review-explain"><strong>Aman dihapus?</strong> ${escapeHtml(item.Safe)}</div>` : "";
    row.innerHTML = `
      <div>
        <div class="file-name">${escapeHtml(item.Name)}${riskBadge(item)}</div>
        <div class="file-path">${escapeHtml(item.Path)}</div>
        ${what}${safe}
      </div>
      <div class="file-size">${formatSize(item.SizeBytes)}</div>
    `;
    listEl.appendChild(row);
  });
  document.getElementById("review-summary").textContent =
    `${state.cleanIds.length} item dipilih (${formatSize(totalSize)})`;

  // Minta pratinjau dari core (tanpa mengubah apa pun).
  try {
    const preview = await call("PreviewClean", state.cleanIds, mode);
    state.previewReport = preview;
    const info = document.getElementById("review-mode-info");
    info.textContent +=
      ` Perkiraan: ${preview.Deleted ?? 0} akan diproses, ${preview.Skipped ?? 0} dilewati, ` +
      `${preview.Failed ?? 0} gagal, ${formatSize(preview.FreedBytes || 0)}.`;
  } catch (err) {
    console.error("PreviewClean failed:", err);
  }

  updateConfirmButton();
  document.getElementById("review-panel").style.display = "block";
  document.getElementById("clean-progress-panel").style.display = "none";
  document.getElementById("clean-summary-panel").style.display = "none";
  document.getElementById("clean-modal").style.display = "flex";
}

function updateConfirmButton() {
  const btn = document.getElementById("review-confirm-btn");
  const permanent = state.cleanMode === "permanent";
  const confirmCb = document.getElementById("permanent-confirm-checkbox");
  btn.disabled = permanent && !confirmCb.checked;

  const simulate = document.getElementById("simulate-checkbox").checked;
  if (simulate) {
    btn.textContent = "Mulai Simulasi";
    btn.className = "btn btn-primary";
  } else if (permanent) {
    btn.textContent = "Hapus Permanen";
    btn.className = "btn btn-danger";
  } else {
    btn.textContent = "Pindahkan ke Recycle Bin";
    btn.className = "btn btn-secondary";
  }
}

async function confirmClean() {
  if (state.cleanRunning) return;
  const simulate = document.getElementById("simulate-checkbox").checked;
  const mode = state.cleanMode;
  if (mode === "permanent" && !state.settings.AdvancedMode) {
    return;
  }
  if (mode === "permanent" && !document.getElementById("permanent-confirm-checkbox").checked) {
    return;
  }

  state.cleanRunning = true;
  state.cleanSimulate = simulate;
  state.cleanReport = null;

  document.getElementById("review-panel").style.display = "none";
  document.getElementById("clean-summary-panel").style.display = "none";
  document.getElementById("clean-progress-panel").style.display = "block";
  document.getElementById("clean-progress-text").textContent = simulate
    ? "Mensimulasikan..."
    : "Membersihkan...";
  document.getElementById("clean-progress-percent").textContent = "0%";
  document.getElementById("clean-progress-bar").style.width = "0%";

  try {
    // UI hanya mengirim ID item ke core.
    const report = await call("RunClean", state.cleanIds, mode, simulate);
    showCleanSummary(report);
  } catch (err) {
    console.error("RunClean failed:", err);
    state.cleanRunning = false;
    closeCleanModal();
    showError(err, "clean");
  } finally {
    state.cleanRunning = false;
  }
}

function onCleanProgress(event) {
  if (!state.cleanRunning) return;
  const total = event.Total || state.cleanIds.length || 1;
  const index = event.Index || 0;
  const percent = Math.min(100, Math.round((index / total) * 100));
  document.getElementById("clean-progress-bar").style.width = percent + "%";
  document.getElementById("clean-progress-percent").textContent = percent + "%";
  const statusText =
    event.Status === "success"
      ? "dihapus"
      : event.Status === "simulated"
        ? "disimulasikan"
        : event.Status === "skipped"
          ? "dilewati"
          : "gagal";
  document.getElementById("clean-progress-text").textContent =
    `${index}/${total} • ${event.Status ? statusText : "memproses"}`;
}

function onCleanDone(event) {
  if (!event || !event.Report) return;
  state.cleanReport = event.Report;
  if (state.cleanRunning) {
    showCleanSummary(event.Report);
  }
}

function showCleanSummary(report) {
  state.cleanRunning = false;
  document.getElementById("review-panel").style.display = "none";
  document.getElementById("clean-progress-panel").style.display = "none";
  document.getElementById("clean-summary-panel").style.display = "block";

  const simulated = !!report.Simulated;
  document.getElementById("clean-summary-title").textContent = simulated
    ? "Hasil Simulasi"
    : "Pembersihan Selesai";
  document.getElementById("clean-summary-note").textContent = simulated
    ? "Simulasi selesai. Tidak ada file yang diubah atau dihapus."
    : "File yang diproses sudah dipindahkan atau dihapus sesuai mode.";

  const stats = [
    { value: formatSize(report.FreedBytes || 0), label: simulated ? "Ruang yang bisa kembali" : "Ruang kembali" },
    { value: report.Deleted ?? 0, label: simulated ? "Akan diproses" : "Berhasil" },
    { value: report.Skipped ?? 0, label: "Dilewati" },
    { value: report.Failed ?? 0, label: "Gagal" },
  ];
  document.getElementById("clean-summary-stats").innerHTML = stats
    .map(
      (s) =>
        `<div class="clean-stat"><span class="stat-value">${escapeHtml(s.value)}</span><span class="stat-label">${escapeHtml(s.label)}</span></div>`
    )
    .join("");

  const detailsEl = document.getElementById("clean-details-list");
  detailsEl.innerHTML = "";
  const statusLabels = {
    success: "Berhasil",
    simulated: "Simulasi",
    skipped: "Dilewati",
    failed: "Gagal",
  };
  (report.Details || []).forEach((d) => {
    const row = document.createElement("div");
    row.className = "review-row";
    row.innerHTML = `
      <div>
        <div class="file-path">${escapeHtml(d.Path || d.ItemID || "")}</div>
        ${d.Reason ? `<span class="review-reason">${escapeHtml(d.Reason)}</span>` : ""}
      </div>
      <div>${escapeHtml(statusLabels[d.Status] || d.Status || "")}</div>
    `;
    detailsEl.appendChild(row);
  });
}

function closeCleanModal() {
  if (state.cleanRunning) return;
  document.getElementById("clean-modal").style.display = "none";
  document.getElementById("review-panel").style.display = "block";
  document.getElementById("clean-progress-panel").style.display = "none";
  document.getElementById("clean-summary-panel").style.display = "none";
  if (state.smartFlow) {
    state.smartFlow = false;
    state.smartScanning = false;
    state.selectedItems.clear();
    updateActionBar();
    renderFilesTable();
  }
}

/**
 * Start scan
 */
async function startScan() {
  if (state.scanning) return;

  const triggeredBySmart = state.smartScanning;
  state.scanning = true;
  state.scanResults = [];
  state.categoryStats = {};
  state.selectedItems.clear();
  if (!triggeredBySmart) {
    state.smartFlow = false;
  }

  // Show progress bar
  const progressBar = document.getElementById("progress-bar");
  progressBar.classList.remove("indeterminate");
  progressBar.style.width = "0%";
  document.getElementById("progress-percent").textContent = "0%";
  document.getElementById("progress-text").textContent = "Memindai...";
  document.getElementById("scan-progress-container").style.display = "flex";
  document.getElementById("rescan-btn").disabled = true;

  try {
    const advanced = !!state.settings.AdvancedMode;
    const deepToggle = document.getElementById("deep-scan-toggle");
    const opts = {
      Drive: state.drives[0]?.Letter || "C",
      PhaseQuick: true,
      // Scan mendalam hanya di Mode Lanjutan (atau bila toggle deep aktif).
      PhaseDeep: advanced && (triggeredBySmart ? !!deepToggle?.checked : true),
      TopNCount: 500,
      MinFileSize:
        advanced && state.settings.BigFileThresholdBytes > 0
          ? state.settings.BigFileThresholdBytes
          : 100 * 1024 * 1024,
    };
    await call("StartScan", opts);
  } catch (err) {
    console.error("Scan error:", err);
    state.scanning = false;
    state.smartScanning = false;
    document.getElementById("scan-progress-container").style.display = "none";
    if (triggeredBySmart) {
      document.getElementById("smart-progress-container").style.display = "none";
      document.getElementById("smart-scan-btn").disabled = false;
    }
    document.getElementById("rescan-btn").disabled = false;
    showError(err, "scan");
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
