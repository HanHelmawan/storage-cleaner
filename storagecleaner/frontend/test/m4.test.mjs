import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

import {
  selectSafeItems,
  filterItems,
  humanError,
  formatDateTime,
} from "../src/format.js";

const items = [
  { ID: "1", Name: "cache-a.tmp", Path: "C:\\Temp\\cache-a.tmp", Risk: "safe", SizeBytes: 100 },
  { ID: "2", Name: "video.mp4", Path: "C:\\Video\\video.mp4", Risk: "review", SizeBytes: 900 },
  { ID: "3", Name: "secret.dat", Path: "C:\\Hidden\\secret.dat", Risk: "hidden", SizeBytes: 50 },
  { ID: "4", Name: "system.dll", Path: "C:\\Windows\\system.dll", Risk: "protected", SizeBytes: 500 },
  { ID: "5", Name: "cache-b.tmp", Path: "D:\\Temp\\cache-b.tmp", Risk: "safe", SizeBytes: 20 },
];

test("selectSafeItems hanya memilih item berisiko safe", () => {
  const got = selectSafeItems(items).map((i) => i.ID);
  assert.deepEqual(got, ["1", "5"]);
  assert.deepEqual(selectSafeItems([]), []);
  assert.deepEqual(selectSafeItems(undefined), []);
});

test("filterItems: cocok nama/path tanpa peduli huruf besar/kecil", () => {
  assert.equal(filterItems(items, "").length, 5);
  assert.equal(filterItems(items, "   ").length, 5);
  assert.deepEqual(filterItems(items, "CACHE").map((i) => i.ID), ["1", "5"]);
  assert.deepEqual(filterItems(items, "d:\\temp").map((i) => i.ID), ["5"]);
  assert.deepEqual(filterItems(items, "tidak-ada"), []);
  assert.deepEqual(filterItems(null, "x"), []);
});

test("humanError memberi pesan awam dan langkah lanjutan", () => {
  const e1 = humanError(new Error("scan sudah berjalan"), "scan");
  assert.match(e1.message, /masih berjalan/i);
  assert.ok(e1.hint.length > 0);

  const e2 = humanError(new Error("item tidak ditemukan: abc"), "explorer");
  assert.match(e2.message, /tidak ditemukan/i);
  assert.match(e2.hint, /pindai ulang/i);

  const e3 = humanError(new Error("access denied"), "clean");
  assert.match(e3.message, /izin/i);
  assert.match(e3.hint, /administrator/i);

  const e4 = humanError(new Error("boom"), "clean");
  assert.match(e4.message, /Pembersihan gagal/i);
  assert.match(e4.hint, /cleaner\.log/);
});

test("formatDateTime menangani ISO dan nilai kosong", () => {
  assert.equal(formatDateTime(""), "-");
  assert.equal(formatDateTime(undefined), "-");
  assert.notEqual(formatDateTime("2026-12-28T10:05:00Z"), "-");
});

test("index.html memuat elemen M4 utama", () => {
  const html = readFileSync(new URL("../index.html", import.meta.url), "utf8");
  for (const id of [
    "page-smart",
    "page-history",
    "smart-scan-btn",
    "advanced-mode-toggle",
    "advanced-options",
    "big-file-threshold-mb",
    "onboarding-modal",
    "onboarding-skip-btn",
    "onboarding-next-btn",
    "search-input",
    "search-results",
    "history-tbody",
    "open-recycle-bin-btn",
    "error-banner",
    "error-text",
    "error-close-btn",
    "last-scan-info",
    "permanent-btn",
  ]) {
    assert.ok(html.includes(`id="${id}"`), `elemen #${id} harus ada di index.html`);
  }
});

test("main.js memakai RunClean hanya dengan ID, mode recycle default, dan simulator default", () => {
  const js = readFileSync(new URL("../src/main.js", import.meta.url), "utf8");
  assert.match(js, /call\("RunClean",\s*state\.cleanIds,\s*mode,\s*simulate\)/);
  assert.match(js, /selectSafeItems/);
  assert.match(js, /humanError/);
  // Hapus permanen wajib konfirmasi eksplisit dan hanya di Mode Lanjutan.
  assert.match(js, /permanent-confirm-checkbox/);
  assert.match(js, /AdvancedMode/);
});
