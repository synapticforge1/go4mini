// release.ts: the local half of a release (workspace release-process.md § 5 U4). Run it after bump.ts made the
// `bump to vX.Y.Z` commit, with --dry-run first.
//
//   bun scripts/release.ts [--dry-run]
//
// It refuses unless the tree is clean (untracked files count), the branch is main, HEAD is GitHub's main plus
// exactly the bump commit, CHANGELOG.md's top version is the bumped one, and the tag is absent here, on GitHub
// and on the Go proxy, and the review set is finished: the gitignored cmem/review-issues.md names, in a line
// `Review complete: <commit>`, the base or an ancestor of it, and since then only CHANGELOG.md and cmem/ have
// changed (lib.ts reviewVerdict). Then it runs the whole gate (scripts/gate.ts) and the compatibility gate for the version,
// and pushes main ONLY, reading it back with `git ls-remote`. It never makes or pushes a tag: CI tags after its
// checks (U6), makes the Release page (U7) and reads the proxy back (U8). --dry-run runs every guard and the
// gate and pushes nothing. GOPROXY_URL overrides the proxy (a rehearsal's mock).

import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { MODULE, ROOT, git, readChangelog, reviewVerdict, run, stepCheck, topVersion } from "./lib.ts";

const args = process.argv.slice(2);
const dryRun = args.includes("--dry-run");
for (const a of args) {
  if (a !== "--dry-run") {
    console.error(`usage: bun scripts/release.ts [--dry-run]   (unknown argument "${a}")`);
    process.exit(2);
  }
}

function blocked(msg: string): never {
  console.error(`BLOCKED: ${msg}`);
  process.exit(1);
}

function remote(ref: string): string | null {
  const out = git(["ls-remote", "origin", ref]).trim();
  return out === "" ? null : out.split(/\s+/)[0]!;
}

// --- guards ---
if (git(["status", "--porcelain"]).trim() !== "") blocked("the working tree is not clean (untracked files count)");
const branch = git(["rev-parse", "--abbrev-ref", "HEAD"]).trim();
if (branch !== "main") blocked(`on branch "${branch}", not main`);
const head = git(["rev-parse", "HEAD"]).trim();
const subject = git(["log", "-1", "--format=%s"]).trim();
const m = subject.match(/^bump to (v\d+\.\d+\.\d+)$/);
if (!m) blocked(`HEAD is "${subject}", not a "bump to vX.Y.Z" commit: run bun scripts/bump.ts <level> first`);
const tag = m[1]!;
const remoteMain = remote("refs/heads/main");
if (remoteMain === null) blocked("origin has no main branch");
const parent = git(["rev-parse", "HEAD^"]).trim();
if (parent !== remoteMain) blocked(`HEAD must be origin's main (${remoteMain.slice(0, 7)}) plus the bump commit; its parent is ${parent.slice(0, 7)}`);
const top = topVersion(readChangelog());
if (top !== tag) blocked(`CHANGELOG.md's top version is ${top ?? "(none)"}; the bump commit says ${tag}`);
if (git(["tag", "--list", tag]).trim() !== "") blocked(`the tag ${tag} exists locally; CI makes the tag, so delete the local one`);
if (remote(`refs/tags/${tag}`) !== null) blocked(`the tag ${tag} already exists on origin`);

// The proxy's version LIST, never `@v/<tag>.info`: asking for a version before its tag exists makes the proxy
// cache the miss, and CI's read-back then times out on it (loader-go v0.3.4, 2026-11-10).
const proxy = (process.env.GOPROXY_URL || "https://proxy.golang.org").replace(/\/+$/, "");
const listURL = `${proxy}/${MODULE}/@v/list`;
let listed: string[] = [];
try {
  const res = await fetch(listURL, { signal: AbortSignal.timeout(30_000) });
  const text = await res.text();
  // 404/410: the module has never been fetched through the proxy, so no version of it is listed.
  if (res.status === 200) listed = text.split(/\s+/).filter(Boolean);
  else if (res.status !== 404 && res.status !== 410) blocked(`the proxy answered HTTP ${res.status} for ${listURL}`);
} catch (e) {
  blocked(`could not read the proxy's version list: ${(e as Error).message}`);
}
if (listed.includes(tag)) blocked(`the Go proxy already lists ${MODULE}@${tag}`);
console.log(`guards: clean; main = origin/main + "bump to ${tag}"; ${tag} absent here, on origin and on the proxy`);

// --- the review set (workspace review-process.md § 9): finished on the base, nothing reviewed changed since ---
const issuesFile = join(ROOT, "cmem", "review-issues.md");
const review = reviewVerdict(existsSync(issuesFile) ? readFileSync(issuesFile, "utf8") : null, (commit) => {
  if (run(["git", "merge-base", "--is-ancestor", commit, parent]).code !== 0) return null;
  return git(["diff", "--name-only", commit, parent]).split("\n").filter(Boolean);
});
if (!review.ok) blocked(review.msg);
console.log(`review: ${review.msg}`);

// --- the gate, then the compatibility gate for this version ---
const gate = run(["bun", "scripts/gate.ts"]);
console.log(gate.out.trim());
if (gate.code !== 0) blocked("the gate failed");
const check = stepCheck(tag, tag);
for (const l of check.lines) console.log(l);
if (!check.ok) blocked("the compatibility gate failed");
if (git(["status", "--porcelain"]).trim() !== "") blocked("the gate left the tree dirty");

if (dryRun) {
  console.log(`--dry-run: would push main (${head.slice(0, 7)}, "bump to ${tag}") to origin; nothing pushed`);
  process.exit(0);
}

// --- push main only, read it back ---
const push = run(["git", "push", "origin", "refs/heads/main:refs/heads/main"]);
if (push.code !== 0) {
  console.error(push.out);
  blocked("git push of main failed");
}
const after = remote("refs/heads/main");
if (after !== head) blocked(`read-back: origin's main is ${after}, not ${head}`);
if (remote(`refs/tags/${tag}`) !== null) blocked(`read-back: a tag ${tag} appeared on origin; this script never pushes one`);
console.log(`pushed main = ${head} (read back); no tag pushed.`);
console.log(`CI now checks ${head.slice(0, 7)}, tags ${tag}, makes the Release page and reads the Go proxy back.`);
