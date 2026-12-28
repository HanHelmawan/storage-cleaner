import test from "node:test";
import assert from "node:assert/strict";

import { formatSize, formatDate, formatPercent } from "../src/format.js";

test("formatSize: nol dan nilai tidak valid", () => {
  assert.equal(formatSize(0), "0 B");
  assert.equal(formatSize(undefined), "0 B");
  assert.equal(formatSize(NaN), "0 B");
  assert.equal(formatSize(-5), "0 B");
});

test("formatSize: satuan biner", () => {
  assert.equal(formatSize(512), "512 B");
  assert.equal(formatSize(1024), "1.00 KB");
  assert.equal(formatSize(1536), "1.50 KB");
  assert.equal(formatSize(1024 * 1024), "1.00 MB");
  assert.equal(formatSize(1024 ** 3), "1.00 GB");
  assert.equal(formatSize(1024 ** 4), "1.00 TB");
});

test("formatDate: kosong dan tanggal valid", () => {
  assert.equal(formatDate(0), "-");
  assert.equal(formatDate(undefined), "-");
  // 2026-12-22 00:00:00 UTC
  assert.equal(formatDate(Date.UTC(2026, 11, 22) / 1000), "22 Des 2026");
});

test("formatPercent: satu desimal", () => {
  assert.equal(formatPercent(42.123), "42.1%");
  assert.equal(formatPercent(0), "0.0%");
  assert.equal(formatPercent(undefined), "0.0%");
});
