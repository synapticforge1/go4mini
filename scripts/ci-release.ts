// ci-release.ts: the CI half of a go4mini release, in the owner's order (workspace release-process.md § 5,
// 2026-11-10: "CI to check first, then push the tag, and then create the release page from the tag, then
// publish the package to the registry"). .github/workflows/release.yml runs one command per job:
//
//   bun ci-release.ts state    U5 checks:  is the pushed main commit a release? (new | rerun | none)
//   bun ci-release.ts tag      U6 tag:     CI's annotated tag vX.Y.Z on that commit, read back
//   bun ci-release.ts page     U7 release: the GitHub Release page FROM the tag, read back
//   bun ci-release.ts proxy    U8 publish: a Go module's publish is the proxy serving the tag; read it back
//   --dry-run (tag, page): every check and read, no write
//
// Environment: GITHUB_REPOSITORY (owner/repo); RELEASE_SHA (the run's commit); RELEASE_TAG (tag, page, proxy);
// GITHUB_TOKEN (contents: write, for the writes only); GITHUB_OUTPUT (state appends release= and tag=);
// GITHUB_API_URL, GOPROXY_URL, GOSUMDB_URL (defaults: the real services; the tests point them at a mock);
// RELEASE_TIMEOUT_MS (each request, to its last byte; default 30000); PROXY_WAIT_MS (300000), PROXY_POLL_MS (15000).
//
// `state` reads CHANGELOG.md from the working directory (the workflow fetches it at RELEASE_SHA). Its top
// `## [vX.Y.Z]` heading is the version being released: "new" when that tag is absent on GitHub, "rerun" when
// it peels to THIS commit, "none" otherwise. No GitHub CLI (workspace Tooling rule 9). It imports nothing from
// the repository: the write jobs fetch this one file at the commit and check nothing out.

import { appendFileSync, existsSync, readFileSync } from "node:fs";

const MODULE = "github.com/synapticforge1/go4mini";
const COMMANDS = ["state", "tag", "page", "proxy"];

const argv = process.argv.slice(2);
const cmd = argv[0] ?? "";
const dryRun = argv.includes("--dry-run");

function fail(msg: string): never {
  console.error(`ci-release: ${msg}`);
  process.exit(1);
}

if (!COMMANDS.includes(cmd)) fail(`usage: bun ci-release.ts ${COMMANDS.join("|")} [--dry-run]`);
for (const a of argv.slice(1)) if (a !== "--dry-run") fail(`unknown argument "${a}"`);
if (dryRun && (cmd === "state" || cmd === "proxy")) fail(`--dry-run applies to tag and page only (${cmd} writes nothing)`);

function env(name: string): string {
  const v = process.env[name];
  if (!v) fail(`${name} is not set`);
  return v;
}

function positive(name: string, def: number): number {
  const v = Number(process.env[name] ?? def);
  if (!Number.isFinite(v) || v <= 0) fail(`${name} "${process.env[name]}" is not a positive number`);
  return v;
}

const repo = env("GITHUB_REPOSITORY");
const sha = env("RELEASE_SHA");
const token = process.env.GITHUB_TOKEN ?? "";
const strip = (u: string) => u.replace(/\/+$/, "");
const api = strip(process.env.GITHUB_API_URL || "https://api.github.com");
const proxyURL = strip(process.env.GOPROXY_URL || "https://proxy.golang.org");
const sumdbURL = strip(process.env.GOSUMDB_URL || "https://sum.golang.org");
const limitMs = positive("RELEASE_TIMEOUT_MS", 30_000);

if (!/^[\w.-]+\/[\w.-]+$/.test(repo)) fail(`GITHUB_REPOSITORY "${repo}" is not owner/repo`);
if (!/^[0-9a-f]{40}$/.test(sha)) fail(`RELEASE_SHA "${sha}" is not a full commit id`);

type Reply = { status: number; json: any; text: string };

/** One request; the time limit covers the body too. */
async function request(url: string, init: RequestInit = {}): Promise<Reply> {
  const signal = AbortSignal.timeout(limitMs);
  const method = init.method ?? "GET";
  try {
    const res = await fetch(url, { ...init, signal });
    const text = await res.text();
    let json: any = null;
    try {
      json = text ? JSON.parse(text) : null;
    } catch {
      json = null;
    }
    return { status: res.status, json, text };
  } catch (e) {
    if (signal.aborted) fail(`${method} ${url}: timed out after ${limitMs} ms`);
    fail(`${method} ${url}: ${(e as Error).message}`);
  }
}

function github(method: string, path: string, body?: unknown, accept = "application/vnd.github+json"): Promise<Reply> {
  const headers: Record<string, string> = {
    Accept: accept,
    "X-GitHub-Api-Version": "2022-11-28",
    "User-Agent": `${repo} release workflow`,
  };
  if (token) headers.Authorization = `Bearer ${token}`;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  return request(`${api}${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
}

function releaseTag(): string {
  const tag = env("RELEASE_TAG");
  if (!/^v\d+\.\d+\.\d+$/.test(tag)) fail(`RELEASE_TAG "${tag}" is not vX.Y.Z`);
  return tag;
}

/** The commit a tag peels to on GitHub, following annotated tag objects; null when the tag does not exist. */
async function peel(tag: string): Promise<string | null> {
  const ref = await github("GET", `/repos/${repo}/git/ref/tags/${tag}`);
  if (ref.status === 404) return null;
  if (ref.status !== 200) fail(`GET the ref of ${tag}: HTTP ${ref.status} ${ref.text.slice(0, 200)}`);
  let obj = ref.json?.object as { type: string; sha: string } | undefined;
  for (let depth = 0; obj?.type === "tag"; depth++) {
    if (depth >= 5) fail(`tag ${tag} nests more than 5 tag objects`);
    const t = await github("GET", `/repos/${repo}/git/tags/${obj.sha}`);
    if (t.status !== 200) fail(`GET tag object ${obj.sha}: HTTP ${t.status}`);
    obj = t.json?.object;
  }
  if (obj?.type !== "commit" || !obj.sha) fail(`tag ${tag} does not point to a commit (${JSON.stringify(obj)})`);
  return obj.sha;
}

function topVersion(changelog: string): string | null {
  for (const line of changelog.split(/\r?\n/)) {
    const m = line.match(/^## \[(v\d+\.\d+\.\d+)\]/);
    if (m) return m[1]!;
  }
  return null;
}

/** A version's CHANGELOG section, its heading matched literally; link reference lines dropped. */
function section(changelog: string, version: string): string {
  const out: string[] = [];
  let inside = false;
  for (const line of changelog.split(/\r?\n/)) {
    if (!inside) {
      inside = line.startsWith(`## [${version}]`);
      continue;
    }
    if (line.startsWith("## [")) break;
    if (/^\[[^\]]+\]: /.test(line)) continue;
    out.push(line);
  }
  return out.join("\n").trim();
}

/** A module path as the proxy and the checksum database spell it: a capital becomes "!" and its lower case. */
const escapePath = (p: string) => p.replace(/[A-Z]/g, (c) => `!${c.toLowerCase()}`);

async function state() {
  if (!existsSync("CHANGELOG.md")) fail("CHANGELOG.md is not in the working directory");
  const tag = topVersion(readFileSync("CHANGELOG.md", "utf8"));
  let release: "new" | "rerun" | "none" = "none";
  if (tag === null) {
    console.log("CHANGELOG.md has no versioned heading: not a release");
  } else {
    const at = await peel(tag);
    release = at === null ? "new" : at === sha ? "rerun" : "none";
    console.log(
      release === "new" ? `${tag} has no tag on GitHub: a new release of ${sha}`
        : release === "rerun" ? `${tag} is tagged on this commit: a re-run of its release`
          : `${tag} is tagged on ${at}: an ordinary push, not a release`,
    );
  }
  const out = process.env.GITHUB_OUTPUT;
  if (out) appendFileSync(out, `release=${release}\ntag=${tag ?? ""}\n`);
  console.log(`release=${release} tag=${tag ?? ""}`);
}

async function tag() {
  const t = releaseTag();
  const at = await peel(t);
  if (at === sha) return console.log(`tag ${t} already peels to ${sha}: nothing to do`);
  if (at !== null) fail(`tag ${t} exists on ${at}, not ${sha}; refusing (a published tag never moves)`);
  if (dryRun) return console.log(`dry-run: would create the annotated tag ${t} on ${sha}`);
  if (!token) fail("GITHUB_TOKEN is not set; cannot create the tag");
  const obj = await github("POST", `/repos/${repo}/git/tags`, {
    tag: t,
    message: `${t}\n\nTagged by CI on ${sha}.`,
    object: sha,
    type: "commit",
  });
  if (obj.status !== 201 || !/^[0-9a-f]{40}$/.test(obj.json?.sha ?? "")) fail(`POST git/tags ${t}: HTTP ${obj.status} ${obj.text.slice(0, 200)}`);
  const ref = await github("POST", `/repos/${repo}/git/refs`, { ref: `refs/tags/${t}`, sha: obj.json.sha });
  if (ref.status !== 201) fail(`POST git/refs refs/tags/${t}: HTTP ${ref.status} ${ref.text.slice(0, 200)}`);
  const back = await peel(t);
  if (back !== sha) fail(`read-back: tag ${t} peels to ${back ?? "(missing)"}, not ${sha}`);
  console.log(`tag ${t} created (object ${obj.json.sha}) and read back: it peels to ${sha}`);
}

async function page() {
  const t = releaseTag();
  const at = await peel(t);
  if (at === null) fail(`tag ${t} does not exist on GitHub; refusing (creating the page would create the tag)`);
  if (at !== sha) fail(`tag ${t} is on ${at}; this run is for ${sha}; refusing`);
  const existing = await github("GET", `/repos/${repo}/releases/tags/${t}`);
  if (existing.status === 200) return console.log(`the Release page for ${t} exists, nothing to do: ${existing.json?.html_url}`);
  if (existing.status !== 404) fail(`GET release ${t}: HTTP ${existing.status} ${existing.text.slice(0, 200)}`);

  const cl = await github("GET", `/repos/${repo}/contents/CHANGELOG.md?ref=${sha}`, undefined, "application/vnd.github.raw+json");
  if (cl.status !== 200 && cl.status !== 404) fail(`GET CHANGELOG.md at ${sha}: HTTP ${cl.status}`);
  const notes = cl.status === 200 ? section(cl.text, t) : "";
  if (!notes) console.log(`no CHANGELOG.md section for ${t}; the generated notes stand alone`);
  const body = [`**Install:** \`go install ${MODULE}/cmd/go4mini@${t}\``, ...(notes ? ["", notes] : [])].join("\n");
  console.log(`----- the page's body (then GitHub's generated notes) -----\n${body}\n-----`);
  if (dryRun) return console.log(`dry-run: would POST /repos/${repo}/releases`);
  if (!token) fail("GITHUB_TOKEN is not set; cannot create the page");
  const made = await github("POST", `/repos/${repo}/releases`, {
    tag_name: t, name: t, body, generate_release_notes: true, draft: false, prerelease: false,
  });
  if (made.status !== 201) fail(`POST release ${t}: HTTP ${made.status} ${made.text.slice(0, 200)}`);
  const back = await github("GET", `/repos/${repo}/releases/tags/${t}`);
  if (back.status !== 200 || back.json?.tag_name !== t) fail(`read-back of the page for ${t}: HTTP ${back.status}`);
  if (back.json?.draft !== false) fail(`the page for ${t} reads back as a draft`);
  const after = await peel(t);
  if (after !== sha) fail(`after the POST, tag ${t} peels to ${after ?? "(missing)"}, not ${sha}`);
  console.log(`the Release page for ${t} is up: ${back.json?.html_url} (the tag still peels to ${sha})`);
}

async function proxy() {
  const t = releaseTag();
  const esc = escapePath(MODULE);
  const waitMs = positive("PROXY_WAIT_MS", 300_000);
  const pollMs = positive("PROXY_POLL_MS", 15_000);
  const deadline = Date.now() + waitMs;
  let info: Reply;
  for (let tries = 1; ; tries++) {
    info = await request(`${proxyURL}/${esc}/@v/${t}.info`);
    if (info.status === 200) break;
    if (info.status !== 404 && info.status !== 410) fail(`GET ${t}.info: HTTP ${info.status} ${info.text.slice(0, 200)}`);
    if (Date.now() + pollMs > deadline) {
      fail(`the proxy does not serve ${MODULE}@${t} after ${waitMs} ms and ${tries} tries (HTTP ${info.status}: ` +
        `${info.text.trim().slice(0, 160)}). If it says "unknown revision", the version was asked for before its tag ` +
        `existed and the proxy cached the miss: "Re-run failed jobs" once it serves the version; the tag and the page are done.`);
    }
    console.log(`proxy: ${t} not served yet (HTTP ${info.status}); again in ${pollMs} ms`);
    await Bun.sleep(pollMs);
  }
  if (info.json?.Version !== t) fail(`the proxy's .info names ${info.json?.Version}, not ${t}`);
  if (info.json?.Origin?.Hash !== sha) fail(`the proxy's Origin.Hash is ${info.json?.Origin?.Hash ?? "(none)"}, not ${sha}`);
  if (info.json?.Origin?.Ref !== `refs/tags/${t}`) fail(`the proxy's Origin.Ref is ${info.json?.Origin?.Ref ?? "(none)"}, not refs/tags/${t}`);
  const mod = await request(`${proxyURL}/${esc}/@v/${t}.mod`);
  if (mod.status !== 200 || !mod.text.includes(`module ${MODULE}`)) fail(`the proxy's .mod for ${t}: HTTP ${mod.status}`);
  const sum = await request(`${sumdbURL}/lookup/${esc}@${t}`);
  const want = `${MODULE} ${t} h1:`;
  const line = sum.text.split("\n").find((l) => l.startsWith(want));
  if (sum.status !== 200 || !line) fail(`sum.golang.org has no "${want}" line (HTTP ${sum.status})`);
  console.log(`the proxy serves ${MODULE}@${t} from ${sha}; sum.golang.org: ${line}`);
}

await ({ state, tag, page, proxy } as Record<string, () => Promise<void>>)[cmd]!();
