// bump.ts: the version step of a release, gated (workspace release-process.md § 5 U1 to U3; layout-and-packaging.md,
// the compatibility gate). The level is a required argument; nothing defaults to patch.
//
//   bun scripts/bump.ts patch|minor|major [--dry-run]
//
// It refuses a dirty tree (untracked files count), a stale api-surface.txt, a step below the surface floor, a
// major floor without README's Breaking Changes row, and (for a patch or minor) the previous release's programs
// failing on this tree. Then it stamps CHANGELOG.md (`## [Unreleased]` keeps its place; `## [vX.Y.Z] - date` goes
// under it, taking the notes) and README's `| _next release_` Breaking Changes row, and commits
// `bump to vX.Y.Z` holding only those two files (U2: the bump is its own
// commit, made by the tooling; Rule 5: it never touches the surface snapshot). A Go module has no version line:
// that heading arms the release in CI. It never tags and never pushes: release.ts pushes main, CI tags.
// The first release steps from v0.0.0.

import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { LEVELS, type Level, MODULE, ROOT, bumpVersion, git, releaseTags, run, stepCheck } from "./lib.ts";

const args = process.argv.slice(2);
const dryRun = args.includes("--dry-run");
const positional = args.filter((a) => !a.startsWith("--"));
const level = positional[0] as Level | undefined;
if (positional.length !== 1 || !level || !LEVELS.includes(level) || args.some((a) => a.startsWith("--") && a !== "--dry-run")) {
  console.error("usage: bun scripts/bump.ts patch|minor|major [--dry-run]");
  process.exit(2);
}

function blocked(msg: string): never {
  console.error(`BLOCKED: ${msg}`);
  process.exit(1);
}

if (git(["status", "--porcelain"]).trim() !== "") blocked("the working tree is not clean (untracked files count)");
const surface = run(["go", "test", "./cmd/go4mini", "-run", "^TestSurface$", "-count=1"]);
if (surface.code !== 0) blocked(`api-surface.txt is not this tree's surface; re-baseline it in its own commit first\n${surface.out}`);

const prev = releaseTags()[0] ?? "v0.0.0";
const next = bumpVersion(prev, level);
console.log(`${prev} -> ${next} (${level})`);
const check = stepCheck(next, "_next release_");
for (const l of check.lines) console.log(l);
if (!check.ok) process.exit(1);

const clPath = join(ROOT, "CHANGELOG.md");
const cl = readFileSync(clPath, "utf8");
const parts = cl.split(/^## \[Unreleased\][^\n]*\n/m);
if (parts.length !== 2) blocked("CHANGELOG.md needs exactly one `## [Unreleased]` heading");
const notes = parts[1]!.split(/^## \[/m)[0]!.split("\n").filter((l) => !/^\[[^\]]+\]: /.test(l)).join("\n").trim();
if (notes === "") blocked("CHANGELOG.md's [Unreleased] section is empty: merge the release notes first (U2)");

if (dryRun) {
  console.log(`--dry-run: would stamp CHANGELOG.md for ${next} and commit "bump to ${next}"; nothing written`);
  process.exit(0);
}

const date = new Date().toISOString().slice(0, 10);
const link = `[${next}]: https://${MODULE}/releases/tag/${next}`;
let stamped = cl.replace(/^## \[Unreleased\][^\n]*\n/m, `## [Unreleased]\n\n## [${next}] - ${date}\n`);
stamped = stamped.trimEnd() + "\n" + (/\n\[v\d+\.\d+\.\d+\]: /.test(stamped) ? "" : "\n") + link + "\n";
writeFileSync(clPath, stamped);
if (!readFileSync(clPath, "utf8").includes(`## [${next}] - ${date}`)) blocked("read-back: CHANGELOG.md was not stamped");
const files = ["CHANGELOG.md"];
const rdPath = join(ROOT, "README.md");
const rd = readFileSync(rdPath, "utf8");
if (rd.includes("| _next release_")) {
  writeFileSync(rdPath, rd.replaceAll("| _next release_", `| ${next}`));
  files.push("README.md");
}

const tmp = mkdtempSync(join(tmpdir(), "go4mini-bump-"));
try {
  const msg = join(tmp, "msg.txt");
  writeFileSync(msg, `bump to ${next}\n`);
  git(["add", "--", ...files]);
  git(["commit", "-q", "-F", msg]);
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
const subject = git(["log", "-1", "--format=%s"]).trim();
const changed = git(["show", "--name-only", "--format=", "HEAD"]).trim().split("\n").filter(Boolean);
if (subject !== `bump to ${next}` || changed.sort().join() !== files.sort().join()) blocked(`read-back: HEAD is "${subject}" changing ${changed.join(", ")}`);
if (git(["status", "--porcelain"]).trim() !== "") blocked("read-back: the tree is not clean after the bump commit");
console.log(`committed "bump to ${next}" (${files.join(", ")}). Next: bun scripts/release.ts --dry-run, then bun scripts/release.ts`);
