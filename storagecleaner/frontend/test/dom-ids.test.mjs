import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const read = (rel) => readFileSync(new URL(rel, import.meta.url), "utf8");

test("setiap getElementById statis di main.js ada di index.html", () => {
  const js = read("../src/main.js");
  const html = read("../index.html");

  const ids = new Set(
    [...js.matchAll(/getElementById\("([^"]+)"\)/g)].map((m) => m[1])
  );

  assert.ok(ids.size > 0, "tidak ada getElementById yang ditemukan");
  for (const id of ids) {
    assert.ok(
      html.includes(`id="${id}"`),
      `elemen #${id} dipakai main.js tetapi tidak ada di index.html`
    );
  }
});

test("event yang didengar frontend terdaftar di backend", () => {
  const go = read("../../main.go");
  const js = read("../src/main.js");

  const registered = new Set(
    [...go.matchAll(/RegisterEvent\[[^\]]+\]\("([^"]+)"\)/g)].map((m) => m[1])
  );
  const listened = new Set(
    [...js.matchAll(/\bon\("([^"]+)"/g)].map((m) => m[1])
  );

  assert.ok(listened.size > 0, "tidak ada event listener yang ditemukan");
  for (const name of listened) {
    assert.ok(
      registered.has(name),
      `event "${name}" didengar frontend tetapi tidak didaftarkan di main.go`
    );
  }
});

test("method service yang dipanggil frontend ada di appservice.go", () => {
  const go = read("../../appservice.go");
  const js = read("../src/main.js");

  const methods = new Set(
    [...js.matchAll(/\bcall\("([A-Za-z0-9_]+)"/g)].map((m) => m[1])
  );

  assert.ok(methods.size > 0, "tidak ada pemanggilan service yang ditemukan");
  for (const method of methods) {
    assert.ok(
      go.includes(`func (a *AppService) ${method}(`),
      `method ${method} dipanggil frontend tetapi tidak ada di appservice.go`
    );
  }
});
