// Tests for ci-release.ts against one mock that serves GitHub's REST API (/api), the Go proxy (/proxy) and the
// checksum database (/sumdb). The script runs as a child with Bun.spawn (spawnSync would block this process's
// event loop, and the mock with it). Run: bun test scripts/ (the gate does).

import { afterEach, expect, test } from "bun:test";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const SCRIPT = join(import.meta.dir, "ci-release.ts");
const MOD = "github.com/synapticforge1/go4mini";
const REPO = "o/r";
const TAG = "v0.2.0";
const COMMIT = "a".repeat(40);
const OTHER = "b".repeat(40);
const TAGOBJ = "c".repeat(40);
const NEWOBJ = "d".repeat(40);
const CHANGELOG = `# Changelog\n\n## [Unreleased]\n\n## [${TAG}] - 2026-12-17\n\n### Added\n\n- a thing\n\n` +
  `## [v0.1.0] - 2026-12-01\n\nolder\n\n[${TAG}]: https://example.invalid/${TAG}\n`;

type Mock = {
  tagTo: string | null; // the commit the tag peels to; null: no tag
  annotated: boolean;
  page: any | null;
  pagePost: number;
  pageDraft: boolean;
  moveTagOnPost: boolean;
  tagPost: number;
  refElsewhere: boolean;
  changelog: string | null;
  stall: boolean;
  proxyMisses: number;
  proxyStatus: number;
  proxyHash: string;
  sumdb: boolean;
  reqs: { method: string; path: string; auth: string; body: any }[];
};

let server: ReturnType<typeof Bun.serve> | null = null;
let dir: string | null = null;
afterEach(() => {
  server?.stop(true);
  server = null;
  if (dir) rmSync(dir, { recursive: true, force: true });
  dir = null;
});

function mock(over: Partial<Mock> = {}): Mock {
  const m: Mock = {
    tagTo: COMMIT, annotated: true, page: null, pagePost: 201, pageDraft: false, moveTagOnPost: false, tagPost: 201,
    refElsewhere: false, changelog: CHANGELOG, stall: false, proxyMisses: 0, proxyStatus: 200, proxyHash: COMMIT,
    sumdb: true, reqs: [], ...over,
  };
  let infoCalls = 0;
  let created: string | null = null;
  server?.stop(true);
  server = Bun.serve({
    port: 0,
    async fetch(req) {
      const u = new URL(req.url);
      const p = u.pathname;
      const text = req.method === "GET" ? "" : await req.text();
      m.reqs.push({ method: req.method, path: p + u.search, auth: req.headers.get("authorization") ?? "", body: text ? JSON.parse(text) : null });
      if (m.stall) return new Promise<Response>(() => {});
      const gh = `/api/repos/${REPO}`;
      if (p === `${gh}/git/ref/tags/${TAG}`) {
        if (m.tagTo === null) return new Response("{}", { status: 404 });
        if (created) return Response.json({ object: { type: "tag", sha: created } });
        return Response.json({ object: m.annotated ? { type: "tag", sha: TAGOBJ } : { type: "commit", sha: m.tagTo } });
      }
      if (p === `${gh}/git/tags/${TAGOBJ}` || (created && p === `${gh}/git/tags/${created}`)) {
        return Response.json({ object: { type: "commit", sha: m.tagTo } });
      }
      if (req.method === "POST" && p === `${gh}/git/tags`) {
        return m.tagPost === 201 ? Response.json({ sha: NEWOBJ }, { status: 201 }) : new Response("{}", { status: m.tagPost });
      }
      if (req.method === "POST" && p === `${gh}/git/refs`) {
        created = JSON.parse(text).sha;
        m.tagTo = m.refElsewhere ? OTHER : COMMIT;
        return Response.json({}, { status: 201 });
      }
      if (p === `${gh}/contents/CHANGELOG.md`) return m.changelog === null ? new Response("{}", { status: 404 }) : new Response(m.changelog);
      if (req.method === "GET" && p === `${gh}/releases/tags/${TAG}`) return m.page ? Response.json(m.page) : new Response("{}", { status: 404 });
      if (req.method === "POST" && p === `${gh}/releases`) {
        if (m.pagePost !== 201) return new Response('{"message":"Validation Failed"}', { status: m.pagePost });
        const b = JSON.parse(text);
        m.page = { tag_name: b.tag_name, body: b.body, draft: m.pageDraft, html_url: "https://example.invalid/page" };
        if (m.moveTagOnPost) m.tagTo = OTHER;
        return Response.json(m.page, { status: 201 });
      }
      if (p === `/proxy/${MOD}/@v/${TAG}.info`) {
        if (infoCalls++ < m.proxyMisses) return new Response("not found: unknown revision", { status: 404 });
        if (m.proxyStatus !== 200) return new Response("bad", { status: m.proxyStatus });
        return Response.json({ Version: TAG, Origin: { VCS: "git", Hash: m.proxyHash, Ref: `refs/tags/${TAG}` } });
      }
      if (p === `/proxy/${MOD}/@v/${TAG}.mod`) return new Response(`module ${MOD}\n\ngo 1.27\n`);
      if (p === `/sumdb/lookup/${MOD}@${TAG}`) {
        return m.sumdb ? new Response(`1\n${MOD} ${TAG} h1:abc=\n${MOD} ${TAG}/go.mod h1:def=\n`) : new Response("no", { status: 404 });
      }
      return new Response(`unexpected ${req.method} ${p}`, { status: 500 });
    },
  });
  return m;
}

async function run(cmd: string, o: { dry?: boolean; token?: boolean; timeoutMs?: number; tag?: string | null; changelog?: string | null } = {}) {
  const env: Record<string, string> = {};
  for (const [k, v] of Object.entries(process.env)) if (v !== undefined && !/^(GITHUB_|RELEASE_|GOPROXY|GOSUMDB|PROXY_)/.test(k)) env[k] = v;
  const base = `http://127.0.0.1:${server!.port}`;
  if (dir) rmSync(dir, { recursive: true, force: true });
  dir = mkdtempSync(join(tmpdir(), "go4mini-ci-"));
  Object.assign(env, {
    GITHUB_REPOSITORY: REPO, RELEASE_SHA: COMMIT, GITHUB_API_URL: `${base}/api`, GOPROXY_URL: `${base}/proxy`,
    GOSUMDB_URL: `${base}/sumdb`, PROXY_WAIT_MS: "3000", PROXY_POLL_MS: "50", GITHUB_OUTPUT: join(dir, "out.txt"),
  });
  if (o.tag !== null) env.RELEASE_TAG = o.tag ?? TAG;
  if (o.token !== false) env.GITHUB_TOKEN = "t0k";
  if (o.timeoutMs) env.RELEASE_TIMEOUT_MS = String(o.timeoutMs);
  if (o.changelog !== null) writeFileSync(join(dir, "CHANGELOG.md"), o.changelog ?? CHANGELOG);
  const child = Bun.spawn(["bun", SCRIPT, cmd, ...(o.dry ? ["--dry-run"] : [])], { cwd: dir, env, stdout: "pipe", stderr: "pipe" });
  const [out, err, code] = await Promise.all([new Response(child.stdout).text(), new Response(child.stderr).text(), child.exited]);
  let outputs = "";
  try {
    outputs = readFileSync(join(dir, "out.txt"), "utf8");
  } catch {}
  return { code, out: out + err, outputs };
}

const writes = (m: Mock) => m.reqs.filter((r) => r.method !== "GET");

test("usage: an unknown command or argument exits 1", async () => {
  mock();
  expect((await run("publish")).code).toBe(1);
  expect((await run("state", { dry: true })).code).toBe(1);
});

test("state: the top version has no tag → new", async () => {
  mock({ tagTo: null });
  const r = await run("state", { tag: null });
  expect(r.code).toBe(0);
  expect(r.outputs).toContain("release=new");
  expect(r.outputs).toContain(`tag=${TAG}`);
});

test("state: tagged on this commit → rerun; on another → none", async () => {
  mock();
  expect((await run("state", { tag: null })).outputs).toContain("release=rerun");
  mock({ tagTo: OTHER });
  expect((await run("state", { tag: null })).outputs).toContain("release=none");
});

test("state: only [Unreleased] → none without a request; no CHANGELOG.md → exit 1", async () => {
  const m = mock();
  const r = await run("state", { tag: null, changelog: "# Changelog\n\n## [Unreleased]\n" });
  expect(r.outputs).toContain("release=none");
  expect(m.reqs).toHaveLength(0);
  expect((await run("state", { tag: null, changelog: null })).code).toBe(1);
});

test("tag: absent → annotated tag on the commit with the token, read back", async () => {
  const m = mock({ tagTo: null });
  const r = await run("tag");
  expect(r.code).toBe(0);
  const w = writes(m);
  expect(w.map((q) => q.path)).toEqual([`/api/repos/${REPO}/git/tags`, `/api/repos/${REPO}/git/refs`]);
  expect(w[0]!.auth).toBe("Bearer t0k");
  expect(w[0]!.body).toMatchObject({ tag: TAG, object: COMMIT, type: "commit" });
  expect(w[1]!.body).toEqual({ ref: `refs/tags/${TAG}`, sha: NEWOBJ });
  expect(r.out).toContain("read back");
});

test("tag: already on this commit → done; on another → refused; neither writes", async () => {
  const m = mock();
  expect((await run("tag")).out).toContain("nothing to do");
  m.tagTo = OTHER;
  const r = await run("tag");
  expect(r.code).toBe(1);
  expect(r.out).toContain("never moves");
  expect(writes(m)).toHaveLength(0);
});

test("tag: a ref that reads back elsewhere, or a refused POST → exit 1", async () => {
  mock({ tagTo: null, refElsewhere: true });
  expect((await run("tag")).out).toContain("read-back");
  const m = mock({ tagTo: null, tagPost: 422 });
  expect((await run("tag")).code).toBe(1);
  expect(writes(m).filter((q) => q.path.endsWith("/git/refs"))).toHaveLength(0);
});

test("tag: --dry-run and a missing token write nothing", async () => {
  const m = mock({ tagTo: null });
  expect((await run("tag", { dry: true })).code).toBe(0);
  expect((await run("tag", { token: false })).code).toBe(1);
  expect(writes(m)).toHaveLength(0);
});

test("page: install line on top, the version's CHANGELOG section at the commit, generated notes, read back", async () => {
  const m = mock();
  const r = await run("page");
  expect(r.code).toBe(0);
  const post = writes(m)[0]!;
  expect(post.body.generate_release_notes).toBe(true);
  expect(post.body.body.split("\n")[0]).toContain(`go install ${MOD}/cmd/go4mini@${TAG}`);
  expect(post.body.body).toContain("### Added\n\n- a thing");
  expect(post.body.body).not.toContain("older");
  expect(post.body.body).not.toContain("example.invalid");
  expect(m.reqs.some((q) => q.path === `/api/repos/${REPO}/contents/CHANGELOG.md?ref=${COMMIT}`)).toBe(true);
});

test("page: no tag, or the tag on another commit → refused, no write", async () => {
  const m = mock({ tagTo: null });
  expect((await run("page")).code).toBe(1);
  m.tagTo = OTHER;
  expect((await run("page")).code).toBe(1);
  expect(writes(m)).toHaveLength(0);
});

test("page: already there → done, no write", async () => {
  const m = mock({ page: { tag_name: TAG, draft: false, html_url: "u" } });
  expect((await run("page")).code).toBe(0);
  expect(writes(m)).toHaveLength(0);
});

test("page: a refused POST, a draft read-back, a tag moved by the POST → each exit 1", async () => {
  mock({ pagePost: 422 });
  expect((await run("page")).code).toBe(1);
  mock({ pageDraft: true });
  expect((await run("page")).out).toContain("draft");
  mock({ moveTagOnPost: true });
  expect((await run("page")).out).toContain("after the POST");
});

test("proxy: served from this commit with .mod and a sumdb line → exit 0, no write", async () => {
  const m = mock();
  const r = await run("proxy");
  expect(r.code).toBe(0);
  expect(r.out).toContain("h1:abc=");
  expect(writes(m)).toHaveLength(0);
});

test("proxy: misses, then served → polls and passes; never served → exit 1", async () => {
  const m = mock({ proxyMisses: 3 });
  expect((await run("proxy")).code).toBe(0);
  expect(m.reqs.filter((q) => q.path.endsWith(".info"))).toHaveLength(4);
  mock({ proxyMisses: 1_000_000 });
  const r = await run("proxy");
  expect(r.code).toBe(1);
  expect(r.out).toContain("does not serve");
});

test("proxy: another commit, no sumdb line, a 500 → each exit 1", async () => {
  mock({ proxyHash: OTHER });
  expect((await run("proxy")).out).toContain("Origin.Hash");
  mock({ sumdb: false });
  expect((await run("proxy")).out).toContain("sum.golang.org has no");
  mock({ proxyStatus: 500 });
  expect((await run("proxy")).code).toBe(1);
});

test("a stalled service fails at the time limit instead of hanging", async () => {
  mock({ stall: true });
  const start = Date.now();
  const r = await run("tag", { timeoutMs: 300 });
  expect(r.code).toBe(1);
  expect(r.out).toContain("timed out after 300 ms");
  expect(Date.now() - start).toBeLessThan(10_000);
}, 15_000);
