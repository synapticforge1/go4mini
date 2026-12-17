// size-gate.ts: the VM's size ceiling, one per platform, until O-81's per-program gate exists.
//
// Builds cmd/go4mini with TinyGo as wasip1 (-opt=z -no-debug) into out/, and compares its size with this
// platform's line in tests/size-ceiling.txt (`<platform-ID> go4mini-vm.wasm <bytes>`, IDs as in
// cmem/platforms.md). Over the ceiling fails; under it passes and says by how much, so the ceiling can be
// lowered. A build is byte-identical between runs on one host, but TinyGo's Windows and Linux builds differ in
// the Code section (measured 2026-12-17: win-x64 257,344, linux-x64 257,360), hence one line per platform.
//
//   bun scripts/size-gate.ts           check
//   bun scripts/size-gate.ts --update  write this platform's measured size as its ceiling (a deliberate
//                                      commit, with the reason in its message)

import { mkdirSync, readFileSync, statSync, writeFileSync } from "node:fs";

const ceilingFile = "tests/size-ceiling.txt";
const output = "out/go4mini-vm.wasm";
const label = "go4mini-vm.wasm";

const os = ({ win32: "win", darwin: "mac", linux: "linux" } as Record<string, string>)[process.platform];
const arch = ({ x64: "x64", arm64: "arm64" } as Record<string, string>)[process.arch];
if (!os || !arch) {
  console.error(`size-gate: ${process.platform}/${process.arch} is not a platform in cmem/platforms.md`);
  process.exit(1);
}
const platform = `${os}-${arch}`;

mkdirSync("out", { recursive: true });
const build = Bun.spawnSync(
  ["tinygo", "build", "-o", output, "-target=wasip1", "-opt=z", "-no-debug", "./cmd/go4mini"],
  { stdout: "inherit", stderr: "inherit" },
);
if (build.exitCode !== 0) {
  console.error(`size-gate: tinygo build failed (exit ${build.exitCode})`);
  process.exit(1);
}
const size = statSync(output).size;

const lines = readFileSync(ceilingFile, "utf8").split("\n").filter((l) => l.trim() !== "");
const prefix = `${platform} ${label} `;
const index = lines.findIndex((l) => l.startsWith(prefix));

if (process.argv.includes("--update")) {
  const line = `${prefix}${size}`;
  if (index === -1) lines.push(line);
  else lines[index] = line;
  lines.sort();
  writeFileSync(ceilingFile, lines.join("\n") + "\n");
  console.log(`size-gate: ${platform} ceiling set to ${size} bytes`);
  process.exit(0);
}

const ceiling = index === -1 ? NaN : Number(lines[index]!.slice(prefix.length));
if (!Number.isInteger(ceiling) || ceiling <= 0) {
  console.error(`size-gate: no "${prefix}<bytes>" line in ${ceilingFile} (measure it: --update, then commit)`);
  process.exit(1);
}
if (size > ceiling) {
  console.error(`size-gate: ${platform} ${label} is ${size} bytes, over the ceiling of ${ceiling} by ${size - ceiling}`);
  process.exit(1);
}
const under = ceiling - size;
console.log(`size-gate: ${platform} ${label} is ${size} bytes, ceiling ${ceiling}` + (under ? ` (${under} under: lower it)` : ""));
