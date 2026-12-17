// size-gate.ts: size ceilings, one per artifact and platform, until O-81's per-program gate exists.
//
// Each artifact is built with TinyGo as wasip1 (-opt=z -no-debug) into out/ and compared with its line in
// tests/size-ceiling.txt (`<platform-ID> <artifact> <bytes>`, IDs as in cmem/platforms.md):
//   go4mini-vm.wasm   internal/probe/vmrun: the VM, WASI and nothing else, the part that ships with a program
//   go4mini-cli.wasm  cmd/go4mini: the whole command, its tools included
// Over a ceiling fails; under it passes and says by how much, so the ceiling can be lowered. A build is
// byte-identical between runs on one host, but TinyGo's Windows and Linux builds differ in the Code section
// (2026-12-17: linux-x64 16 bytes bigger), hence one line per platform.
//
//   bun scripts/size-gate.ts           check every artifact
//   bun scripts/size-gate.ts --update  write this platform's measured sizes as its ceilings (a deliberate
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
    console.log(`size-gate: ${platform} ${a.label} ceiling set to ${size} bytes`);
    continue;
  }
  const ceiling = index === -1 ? NaN : Number(lines[index]!.slice(prefix.length));
  if (!Number.isInteger(ceiling) || ceiling <= 0) {
    console.error(`size-gate: no "${prefix}<bytes>" line in ${ceilingFile} (measure it: --update, then commit)`);
    failed = true;
  } else if (size > ceiling) {
    console.error(`size-gate: ${platform} ${a.label} is ${size} bytes, over the ceiling of ${ceiling} by ${size - ceiling}`);
    failed = true;
  } else {
    const under = ceiling - size;
    console.log(`size-gate: ${platform} ${a.label} is ${size} bytes, ceiling ${ceiling}` + (under ? ` (${under} under: lower it)` : ""));
  }
}
if (update) {
  lines.sort();
  writeFileSync(ceilingFile, lines.join("\n") + "\n");
}
process.exit(failed ? 1 : 0);
