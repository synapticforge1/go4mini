// size-gate.ts: the VM's size ceiling (O-11), until O-81's per-program gate exists.
//
// Builds cmd/go4mini with TinyGo as wasip1 (-opt=z -no-debug) into out/, and compares its size
// with the ceiling in tests/size-ceiling.txt. Over the ceiling fails; under it passes and says by
// how much, so the ceiling can be lowered. A wasm build is the same bytes on every host, so the
// one number holds for CI and for the dev machine.
//
//   bun scripts/size-gate.ts           check
//   bun scripts/size-gate.ts --update  write the measured size as the new ceiling (a deliberate
//                                      commit, with the reason in its message)

import { mkdirSync, readFileSync, statSync, writeFileSync } from "node:fs";

const ceilingFile = "tests/size-ceiling.txt";
const output = "out/go4mini-vm.wasm";
const label = "go4mini-vm.wasm";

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

if (process.argv.includes("--update")) {
  writeFileSync(ceilingFile, `${label} ${size}\n`);
  console.log(`size-gate: ceiling set to ${size} bytes`);
  process.exit(0);
}

const line = readFileSync(ceilingFile, "utf8").split("\n").find((l) => l.startsWith(label + " "));
const ceiling = line ? Number(line.slice(label.length + 1)) : NaN;
if (!Number.isInteger(ceiling) || ceiling <= 0) {
  console.error(`size-gate: no "${label} <bytes>" line in ${ceilingFile}`);
  process.exit(1);
}
if (size > ceiling) {
  console.error(`size-gate: ${label} is ${size} bytes, over the ceiling of ${ceiling} by ${size - ceiling}`);
  process.exit(1);
}
const under = ceiling - size;
console.log(`size-gate: ${label} is ${size} bytes, ceiling ${ceiling}` + (under ? ` (${under} under: lower it)` : ""));
