// size-gate.ts: size ceilings, one per artifact, until O-81's per-program gate exists.
//
// Each artifact is built with TinyGo as wasip1 (-opt=z -no-debug) into out/. tests/size-ceiling.txt records
// each tested platform's size (`<platform-ID> <artifact> <bytes>`, IDs as in cmem/platforms.md):
//   go4mini-vm.wasm   internal/probe/vmrun: the VM, WASI and nothing else, the part that ships with a program
//   go4mini-cli.wasm  cmd/go4mini: the whole command, its tools included
// The ceiling is the worst of the platforms tested (owner, 2026-12-21): the largest line for the artifact.
// A build over it fails. A build is byte-identical between runs on one host, but TinyGo's builds differ by host
// in the Code section (2026-12-17: linux-x64 16 bytes bigger than win-x64), hence a line per platform.
//
//   bun scripts/size-gate.ts           check every artifact
//   bun scripts/size-gate.ts --update  record this platform's measured sizes as its lines (a deliberate
//                                      commit, with the reason in its message)

import { mkdirSync, readFileSync, statSync, writeFileSync } from "node:fs";

const ceilingFile = "tests/size-ceiling.txt";
const artifacts = [
  { label: "go4mini-vm.wasm", pkg: "./internal/probe/vmrun" },
  { label: "go4mini-cli.wasm", pkg: "./cmd/go4mini" },
];

const os = ({ win32: "win", darwin: "mac", linux: "linux" } as Record<string, string>)[process.platform];
const arch = ({ x64: "x64", arm64: "arm64" } as Record<string, string>)[process.arch];
if (!os || !arch) {
  console.error(`size-gate: ${process.platform}/${process.arch} is not a platform in cmem/platforms.md`);
  process.exit(1);
}
const platform = `${os}-${arch}`;
const update = process.argv.includes("--update");
const lines = readFileSync(ceilingFile, "utf8").split("\n").filter((l) => l.trim() !== "");
mkdirSync("out", { recursive: true });

let failed = false;
for (const a of artifacts) {
  const output = `out/${a.label}`;
  const build = Bun.spawnSync(["tinygo", "build", "-o", output, "-target=wasip1", "-opt=z", "-no-debug", a.pkg], {
    stdout: "inherit",
    stderr: "inherit",
  });
  if (build.exitCode !== 0) {
    console.error(`size-gate: tinygo build of ${a.pkg} failed (exit ${build.exitCode})`);
    process.exit(1);
  }
  const size = statSync(output).size;
  const prefix = `${platform} ${a.label} `;
  const index = lines.findIndex((l) => l.startsWith(prefix));
  if (update) {
    if (index === -1) lines.push(prefix + size);
    else lines[index] = prefix + size;
    console.log(`size-gate: ${platform} ${a.label} recorded as ${size} bytes (the ceiling is the largest line)`);
    continue;
  }
  // The ceiling: the largest line for this artifact, from any platform.
  let ceiling = NaN;
  let worst = "";
  for (const l of lines) {
    const [id, label, bytes] = l.trim().split(/\s+/);
    const n = Number(bytes);
    if (label !== a.label || !Number.isInteger(n) || n <= 0) continue;
    if (!(n <= ceiling)) {
      ceiling = n;
      worst = id!;
    }
  }
  const own = index === -1 ? NaN : Number(lines[index]!.slice(prefix.length));
  if (Number.isNaN(ceiling)) {
    console.error(`size-gate: no "<platform-ID> ${a.label} <bytes>" line in ${ceilingFile} (measure it: --update, then commit)`);
    failed = true;
  } else if (size > ceiling) {
    console.error(`size-gate: ${platform} ${a.label} is ${size} bytes, over the ceiling of ${ceiling} (${worst}) by ${size - ceiling}`);
    failed = true;
  } else {
    let note = "";
    if (Number.isNaN(own)) note = " (no line for this platform yet: --update records it)";
    else if (own !== size) note = ` (this platform's line says ${own}: --update records ${size})`;
    console.log(`size-gate: ${platform} ${a.label} is ${size} bytes, ceiling ${ceiling} (${worst})` + note);
  }
}
if (update) {
  lines.sort();
  writeFileSync(ceilingFile, lines.join("\n") + "\n");
}
process.exit(failed ? 1 : 0);
