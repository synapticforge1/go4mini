// lib.ts: what gate.ts, bump.ts and release.ts share. A Go module has no version line: a release's version is
// its tag, and the top `## [vX.Y.Z]` heading of CHANGELOG.md is what arms a release (bump.ts stamps it, CI's
// `state` reads it). The design follows the workspace's release-process.md § 5 and loader-go's shape; no code
// is copied from loader-go (cmem/release.md).

import { existsSync, mkdirSync, readFileSync, rmSync } from "node:fs";
import { join, resolve } from "node:path";

export const ROOT = resolve(import.meta.dir, "..");
export const MODULE = "github.com/synapticforge1/go4mini";
export const COMPAT = join(ROOT, "out", "compat");

export type Level = "patch" | "minor" | "major";
export const LEVELS: Level[] = ["patch", "minor", "major"];
export const rank = (l: Level) => LEVELS.indexOf(l);

export function run(cmd: string[], opts: { cwd?: string; env?: Record<string, string> } = {}): { code: number; out: string } {
  const p = Bun.spawnSync(cmd, { cwd: opts.cwd ?? ROOT, env: { ...process.env, ...opts.env }, stdout: "pipe", stderr: "pipe" });
  return { code: p.exitCode ?? 1, out: p.stdout.toString() + p.stderr.toString() };
}

export function git(args: string[]): string {
  const r = run(["git", ...args]);
  if (r.code !== 0) throw new Error(`git ${args.join(" ")} failed: ${r.out.trim()}`);
  return r.out;
}

export function parseVersion(v: string): [number, number, number] {
  const m = v.match(/^v(\d+)\.(\d+)\.(\d+)$/);
  if (!m) throw new Error(`not a vMAJOR.MINOR.PATCH version: ${v}`);
  return [Number(m[1]), Number(m[2]), Number(m[3])];
}

export function compareVersions(a: string, b: string): number {
  const [x, y] = [parseVersion(a), parseVersion(b)];
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i]! - y[i]!;
  return 0;
}

export function bumpVersion(v: string, level: Level): string {
  const [x, y, z] = parseVersion(v);
  if (level === "major") return `v${x + 1}.0.0`;
  if (level === "minor") return `v${x}.${y + 1}.0`;
  return `v${x}.${y}.${z + 1}`;
}

export function levelOf(from: string, to: string): Level {
  if (compareVersions(from, to) >= 0) throw new Error(`${to} is not above ${from}`);
  const [a, b] = [parseVersion(from), parseVersion(to)];
  return b[0] !== a[0] ? "major" : b[1] !== a[1] ? "minor" : "patch";
}

/** README's `### ⚠️ Breaking Changes` table has a row whose first cell starts with `label`. */
export function breakingRow(label: string): boolean {
  const readme = readFileSync(join(ROOT, "README.md"), "utf8");
  const table = readme.split(/^### ⚠️ Breaking Changes\s*$/m)[1]?.split(/^#{1,3} /m)[0] ?? "";
  return table.split("\n").some((l) => l.startsWith(`| ${label}`));
}

/**
 * The compatibility gate for releasing `version` from this tree (workspace layout-and-packaging.md, Rules 2, 3
 * and 6): the step from the previous release must meet the surface floor; a major floor needs README's Breaking
 * Changes row (`rowLabel`); for a patch or minor step the previous release's programs must still pass here.
 */
export function stepCheck(version: string, rowLabel: string): { ok: boolean; lines: string[] } {
  const lines: string[] = [];
  const prev = releaseTags().find((t) => compareVersions(t, version) < 0);
  if (!prev) return { ok: true, lines: [`${version} is the first release: no floor, no previous programs`] };
  const step = levelOf(prev, version);
  const { floor, reasons } = floorOf(surfaceAt(prev), surfaceNow());
  lines.push(`${prev} -> ${version} is a ${step} step; the surface floor is ${floor}`, ...reasons.map((r) => `  ${r}`));
  let ok = true;
  let declaredBreak = false;
  if (floor === "major" && !breakingRow(rowLabel)) {
    lines.push(`BLOCKED: the floor is major and README's Breaking Changes table has no "| ${rowLabel}" row`);
    ok = false;
  }
  if (rank(step) < rank(floor)) {
    declaredBreak = parseVersion(prev)[0] === 0 && step === "minor" && floor === "major" && breakingRow(rowLabel);
    if (declaredBreak) lines.push("Rule 6: a 0.y minor where the floor is major, with its Breaking Changes row");
    else {
      lines.push(`BLOCKED: a ${step} step is below the floor (${floor})`);
      ok = false;
    }
  }
  if (step !== "major") {
    const r = previousPrograms(prev);
    lines.push(`${prev}'s programs on this tree: ${r.ok ? "GREEN" : "RED"} (${r.passed} passed, ${r.failed} failed)`);
    if (!r.ok && !declaredBreak) {
      lines.push(r.out, `BLOCKED: a compatible ${step} step requires ${prev}'s programs to pass`);
      ok = false;
    }
  }
  return { ok, lines };
}

/** Release tags reachable from HEAD, highest first. */
export function releaseTags(): string[] {
  return git(["tag", "--merged", "HEAD", "--list", "v*"])
    .split("\n")
    .map((t) => t.trim())
    .filter((t) => /^v\d+\.\d+\.\d+$/.test(t))
    .sort((a, b) => compareVersions(b, a));
}

/** The top `## [vX.Y.Z]` heading of a CHANGELOG (`## [Unreleased]` is skipped), or null. */
export function topVersion(changelog: string): string | null {
  for (const line of changelog.split(/\r?\n/)) {
    const m = line.match(/^## \[(v\d+\.\d+\.\d+)\]/);
    if (m) return m[1]!;
  }
  return null;
}

function surfaceLines(text: string): string[] {
  return text.split(/\r?\n/).filter((l) => l.trim() !== "");
}

/** The committed surface at a tag (the bump refused a stale one, so the tag's file is the tag's surface). */
export function surfaceAt(ref: string): string[] | null {
  const r = run(["git", "show", `${ref}:api-surface.txt`]);
  return r.code === 0 ? surfaceLines(r.out) : null;
}

export function surfaceNow(): string[] {
  return surfaceLines(readFileSync(join(ROOT, "api-surface.txt"), "utf8"));
}

/** The level a step must at least have: a surface line removed or changed is major, one added is minor. */
export function floorOf(prev: string[] | null, next: string[]): { floor: Level; reasons: string[] } {
  if (prev === null) return { floor: "patch", reasons: ["the previous release has no api-surface.txt; no floor"] };
  const p = new Set(prev);
  const n = new Set(next);
  const reasons: string[] = [];
  let floor: Level = "patch";
  for (const l of p) if (!n.has(l)) { floor = "major"; reasons.push(`major: removed or changed: ${l}`); }
  for (const l of n) if (!p.has(l)) { if (floor === "patch") floor = "minor"; reasons.push(`minor: added: ${l}`); }
  return { floor, reasons };
}

/**
 * The previous release's behaviour against this tree: the tag's tests/programs/ replace this tree's, in a copy,
 * and this tree's compat test runs them (each built by Go and by TinyGo, run on this VM, compared). The verdict
 * needs a PASS line per program, not only exit 0.
 */
export function previousPrograms(tag: string): { ok: boolean; passed: number; failed: number; out: string } {
  const dir = join(COMPAT, "prev");
  rmSync(dir, { recursive: true, force: true });
  mkdirSync(dir, { recursive: true });
  try {
    // tar is given a RELATIVE path: GNU tar reads `C:/…` as host:path (a remote archive) on Windows.
    const tar = join(COMPAT, "tree.tar");
    git(["archive", "--format=tar", "-o", tar, "HEAD"]);
    let x = run(["tar", "-xf", "../tree.tar"], { cwd: dir });
    if (x.code !== 0) throw new Error(`tar: ${x.out}`);
    rmSync(join(dir, "tests", "programs"), { recursive: true, force: true });
    git(["archive", "--format=tar", "-o", tar, tag, "tests/programs"]);
    x = run(["tar", "-xf", "../tree.tar"], { cwd: dir });
    if (x.code !== 0) throw new Error(`tar: ${x.out}`);
    rmSync(tar);
    const r = run(["go", "test", "./tests", "-count=1", "-v", "-run", "TestTinyGoOnVM"], { cwd: dir, env: { GO4MINI_REQUIRE_TINYGO: "1" } });
    const passed = [...r.out.matchAll(/^\s*--- PASS: TestTinyGoOnVM\//gm)].length;
    const failed = [...r.out.matchAll(/^\s*--- FAIL: /gm)].length;
    return { ok: r.code === 0 && failed === 0 && passed > 0, passed, failed, out: r.out };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

export function readChangelog(): string {
  const p = join(ROOT, "CHANGELOG.md");
  return existsSync(p) ? readFileSync(p, "utf8") : "";
}


// The records that may change between a finished review and the release: the release notes (U2) and project
// memory. The gate's privacy step scans both again on the release's own run.
export const AFTER_REVIEW = (f: string) => f === "CHANGELOG.md" || f.startsWith("cmem/");

// reviewVerdict is release.ts's review check (cmem/review-process.md § 7). issues is the text of the gitignored
// cmem/review-issues.md (null: there is none); its last `Review complete: <commit>` line names the commit the five
// required reviews cleared. changedSince(commit) lists the files changed from that commit to the release's base
// (HEAD^, before the bump commit), or gives null when the commit is not the base or an ancestor of it.
export function reviewVerdict(issues: string | null, changedSince: (commit: string) => string[] | null): { ok: boolean; msg: string } {
  if (issues === null) return { ok: false, msg: "no cmem/review-issues.md: run the review set first (cmem/review-process.md)" };
  const lines = [...issues.matchAll(/^Review complete: ([0-9a-f]{40})[ \t]*$/gm)];
  if (lines.length === 0) {
    return { ok: false, msg: 'cmem/review-issues.md has no "Review complete: <40-hex commit>" line: the review is not finished' };
  }
  const commit = lines[lines.length - 1]![1]!;
  const changed = changedSince(commit);
  if (changed === null) return { ok: false, msg: `the reviewed commit ${commit.slice(0, 7)} is not the release's base or an ancestor of it` };
  const late = changed.filter((f) => !AFTER_REVIEW(f));
  if (late.length > 0) {
    return { ok: false, msg: `changed since the review of ${commit.slice(0, 7)} (they need a review): ${late.join(", ")}` };
  }
  return { ok: true, msg: `review complete at ${commit.slice(0, 7)}; since then ${changed.length ? changed.join(", ") : "nothing"} changed` };
}
