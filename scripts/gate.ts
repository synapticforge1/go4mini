// gate.ts: the whole gate of cmem/testing.md, in order, on the working tree. The tests run here, locally, and
// are not repeated on GitHub: CI only publishes (workspace review-process.md § 10; owner, 2026-11-17).
// release.ts runs it before any push; run it by hand before any commit.
//
//   bun scripts/gate.ts            every step; stops at the first failure
//   bun scripts/gate.ts --list     print the steps
//   bun scripts/gate.ts --only X   run the one step whose name starts with the word X (privacy, size, ...)
//
// TinyGo and the fetched wasi-testsuite are required (GO4MINI_REQUIRE_TINYGO=1, GO4MINI_REQUIRE_WASI_TESTSUITE=1):
// a skipped compat test does not pass the gate.
// The privacy step searches tracked and untracked (not ignored) files for machine paths and email addresses,
// plus one extended regex per line of cmem/local/privacy-patterns.txt (gitignored: personal tokens stay local);
// then every commit message on HEAD the same way, and it fails if cmem/review-issues.md or cmem/local is tracked.

import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { ROOT, git, run } from "./lib.ts";
import { usbEnv } from "./usbenv.ts";

type Step = { name: string; check: () => { ok: boolean; out: string } };

// Every spawned step keeps its caches and temporary files on the repository's drive (usbenv.ts); the privacy
// step's git calls do not get that environment.
const cmd = (argv: string[], env: Record<string, string> = {}) => () => {
  const r = run(argv, { env: { ...usbEnv(), ...env } });
  return { ok: r.code === 0, out: r.out };
};

// Addresses that may appear: the commit trailer's no-reply address, and test data on the domains reserved for
// examples (RFC 2606, RFC 6761). Anything else is personal information until shown otherwise.
const allowedEmails = new Set(["noreply@anthropic.com"]);
const allowedEmail = (e: string) =>
  allowedEmails.has(e.toLowerCase()) || /@(example\.(com|org|net)|[\w.-]+\.(example|invalid|test))$/i.test(e);

const EMAIL = String.raw`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`;

function privacy(): { ok: boolean; out: string } {
  // Each pattern is an extended regex for git grep and, the same text, a JavaScript regex for the line check.
  const paths = [
    String.raw`[A-Za-z]:[\\/]+(Programs|Users|scoop|tools)[\\/]`,
    String.raw`/[a-z]/(Programs|Users)/`,
    String.raw`/home/[a-z]`,
  ];
  const local = join(ROOT, "cmem", "local", "privacy-patterns.txt");
  if (existsSync(local)) {
    for (const l of readFileSync(local, "utf8").split(/\r?\n/)) if (l.trim() && !l.startsWith("#")) paths.push(l.trim());
  }
  // The private files are gitignored; one that was ever added stays tracked regardless, so ask git.
  const tracked = git(["ls-files", "--", "cmem/review-issues.md", "cmem/local"]).trim();
  if (tracked !== "") return { ok: false, out: `tracked, but private (git rm --cached them):\n${tracked}` };
  const args = ["git", "grep", "--untracked", "-I", "-n", "-i", "-E"];
  for (const p of [...paths, EMAIL]) args.push("-e", p);
  args.push("--", ".", ":!cmem/local");
  const r = run(args);
  const note = existsSync(local) ? "" : "note: no cmem/local/privacy-patterns.txt; generic patterns only";
  if (r.code !== 0 && r.code !== 1) return { ok: false, out: r.out };
  const pathRes = paths.map((p) => new RegExp(p, "i"));
  // A hit is a line with a path pattern, or with an address other than the allowed ones.
  const hit = (l: string) =>
    l.trim() !== "" &&
    (pathRes.some((re) => re.test(l)) || (l.match(new RegExp(EMAIL, "gi")) ?? []).some((e) => !allowedEmail(e)));
  const hits = r.code === 1 ? [] : r.out.split("\n").filter(hit);
  // Commit messages are published with the history: every message on HEAD, the same patterns.
  for (const [i, l] of git(["log", "--format=%h %B"]).split("\n").entries()) if (hit(l)) hits.push(`commit message line ${i + 1}: ${l}`);
  return { ok: hits.length === 0, out: hits.length ? hits.join("\n") : note };
}

const steps: Step[] = [
  {
    name: "format",
    check: () => {
      const r = run(["gofmt", "-l", "internal", "cmd", "tests"]);
      return { ok: r.code === 0 && r.out.trim() === "", out: r.out };
    },
  },
  { name: "vet", check: cmd(["go", "vet", "./..."]) },
  { name: "unit (internal, cmd: the surface test included)", check: cmd(["go", "test", "./internal/...", "./cmd/...", "-count=1"]) },
  { name: "wasi-testsuite (fetch, check the pinned hashes)", check: cmd(["bun", "scripts/wasi-testsuite.ts"]) },
  {
    name: "compat (TinyGo-built programs, wasi-testsuite, on the VM)",
    check: cmd(["go", "test", "./tests", "-count=1"], { GO4MINI_REQUIRE_TINYGO: "1", GO4MINI_REQUIRE_WASI_TESTSUITE: "1" }),
  },
  { name: "size (the VM alone, the whole command)", check: cmd(["bun", "scripts/size-gate.ts"]) },
  { name: "scripts (bun test)", check: cmd(["bun", "test", "scripts/"]) },
  { name: "memory (cmem limits)", check: cmd(["bun", "scripts/check-cmem.ts"]) },
  { name: "privacy", check: privacy },
];

if (process.argv.includes("--list")) {
  for (const s of steps) console.log(s.name);
  process.exit(0);
}

const only = process.argv.indexOf("--only");
const chosen = only < 0 ? steps : steps.filter((s) => s.name.split(" ")[0] === process.argv[only + 1]);
if (chosen.length === 0) {
  console.error(`gate: no step "${process.argv[only + 1] ?? ""}" (--list shows them)`);
  process.exit(2);
}
for (const s of chosen) {
  const start = Date.now();
  const r = s.check();
  const secs = ((Date.now() - start) / 1000).toFixed(1);
  if (!r.ok) {
    console.error(r.out.trim());
    console.error(`gate: FAILED at ${s.name} (${secs} s)`);
    process.exit(1);
  }
  if (r.out.trim() && s.name === "privacy") console.log(r.out.trim());
  console.log(`gate: ${s.name} ok (${secs} s)`);
}
console.log(only < 0 ? "gate: all steps passed" : "gate: that step passed (the rest did not run)");
