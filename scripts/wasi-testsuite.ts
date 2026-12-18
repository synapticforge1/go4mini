// Copyright (c) 2026, synapticforge1. All rights reserved.
// Use of this source code is governed by the BSD 3-Clause license in the LICENSE file.

// wasi-testsuite.ts fetches the prebuilt WASI preview 1 tests of WebAssembly/wasi-testsuite (Apache-2.0) into
// out/wasi-testsuite, at the commit and with the sha256 sums pinned in tests/wasi-testsuite.lock. Files already
// there with the right sum are kept, so only the first run needs the network. tests/wasitestsuite_test.go runs
// them on the VM (O-47).
//
//   bun scripts/wasi-testsuite.ts           fetch what is missing, check every sum
//   bun scripts/wasi-testsuite.ts --pin SHA write the lock for commit SHA (a deliberate update: commit it)

import { mkdirSync, existsSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { ROOT } from "./lib.ts";

const REPO = "WebAssembly/wasi-testsuite";
const SUITES = ["rust", "c", "assemblyscript"];
const LOCK = join(ROOT, "tests", "wasi-testsuite.lock");
const OUT = join(ROOT, "out", "wasi-testsuite");

const sha256 = (b: Uint8Array) => new Bun.CryptoHasher("sha256").update(b).digest("hex");

async function get(url: string): Promise<Response> {
  for (let attempt = 1; ; attempt++) {
    const r = await fetch(url, { headers: { "User-Agent": "go4mini-wasi-testsuite" } });
    if (r.ok || attempt === 3) return r;
    await Bun.sleep(1000 * attempt);
  }
}

// The test files of one commit: each suite's wasm32-wasip1 folder, fixtures included.
async function listFiles(commit: string): Promise<string[]> {
  const r = await get(`https://api.github.com/repos/${REPO}/git/trees/${commit}?recursive=1`);
  if (!r.ok) throw new Error(`listing ${commit}: HTTP ${r.status}`);
  const tree = (await r.json()) as { truncated: boolean; tree: { path: string; type: string }[] };
  if (tree.truncated) throw new Error("the tree listing was truncated");
  const prefixes = SUITES.map((s) => `tests/${s}/testsuite/wasm32-wasip1/`);
  return tree.tree.filter((e) => e.type === "blob" && prefixes.some((p) => e.path.startsWith(p))).map((e) => e.path);
}

async function download(commit: string, path: string): Promise<Uint8Array> {
  const r = await get(`https://raw.githubusercontent.com/${REPO}/${commit}/${path}`);
  if (!r.ok) throw new Error(`${path}: HTTP ${r.status}`);
  return new Uint8Array(await r.arrayBuffer());
}

// local maps tests/<suite>/testsuite/wasm32-wasip1/<rest> to out/wasi-testsuite/<suite>/<rest>.
const local = (path: string) => join(OUT, path.replace(/^tests\/([^/]+)\/testsuite\/wasm32-wasip1\//, "$1/"));

async function pin(commit: string) {
  if (!/^[0-9a-f]{40}$/.test(commit)) throw new Error("--pin takes a full commit SHA");
  const lines = [`commit ${commit}`];
  for (const path of (await listFiles(commit)).sort()) {
    const b = await download(commit, path);
    lines.push(`${sha256(b)} ${path}`);
    mkdirSync(dirname(local(path)), { recursive: true });
    writeFileSync(local(path), b);
  }
  writeFileSync(LOCK, lines.join("\n") + "\n");
  console.log(`wasi-testsuite: pinned ${lines.length - 1} files at ${commit}`);
}

async function fetchPinned() {
  const [head, ...rest] = readFileSync(LOCK, "utf8").trim().split("\n");
  const commit = head.replace(/^commit /, "");
  let fetched = 0;
  for (const line of rest) {
    const [sum, path] = line.split(" ");
    const file = local(path);
    if (existsSync(file) && sha256(readFileSync(file)) === sum) continue;
    const b = await download(commit, path);
    if (sha256(b) !== sum) throw new Error(`${path}: sha256 ${sha256(b)}, the lock says ${sum}`);
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, b);
    fetched++;
  }
  console.log(`wasi-testsuite: ${rest.length} files at ${commit.slice(0, 12)} in out/wasi-testsuite (${fetched} fetched)`);
}

try {
  const i = process.argv.indexOf("--pin");
  await (i >= 0 ? pin(process.argv[i + 1] ?? "") : fetchPinned());
} catch (e) {
  console.error(`wasi-testsuite: ${(e as Error).message}`);
  process.exit(1);
}
