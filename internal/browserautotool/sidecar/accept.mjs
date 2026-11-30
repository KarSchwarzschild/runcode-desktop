#!/usr/bin/env node
/**
 * P2 acceptance: form loop + STALE_REF + ORIGIN_DENIED.
 * Does NOT run playwright install. Missing Chromium → fail with DEPENDENCY.
 *
 * Usage (from this directory, after npm ci && npx playwright install chromium):
 *   npm run accept
 */

import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { readFileSync, existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { createInterface } from "node:readline";
import { tmpdir } from "node:os";
import { mkdtempSync } from "node:fs";

const __dirname = dirname(fileURLToPath(import.meta.url));
const PILOT = join(__dirname, "pilot");
const ORIGIN = "http://127.0.0.1:8765";
const BAIT = "http://127.0.0.1:8766";

function assert(cond, msg) {
  if (!cond) throw new Error(msg);
}

function contentType(p) {
  if (p.endsWith(".html")) return "text/html; charset=utf-8";
  return "application/octet-stream";
}

function startStatic(port, root) {
  const hits = { count: 0 };
  const server = createServer((req, res) => {
    hits.count += 1;
    let path = req.url.split("?")[0];
    if (path === "/") path = "/index.html";
    const file = join(root, path.replace(/^\//, ""));
    if (!file.startsWith(root) || !existsSync(file)) {
      res.writeHead(404);
      res.end("missing");
      return;
    }
    res.writeHead(200, { "content-type": contentType(file) });
    res.end(readFileSync(file));
  });
  return new Promise((resolve, reject) => {
    server.listen(port, "127.0.0.1", () => resolve({ server, hits }));
    server.on("error", reject);
  });
}

function startSidecar(userData) {
  const child = spawn(process.execPath, [join(__dirname, "server.mjs")], {
    cwd: __dirname,
    env: {
      ...process.env,
      RUNCODE_PW_ORIGIN: ORIGIN,
      RUNCODE_PW_HEADLESS: process.env.RUNCODE_PW_HEADLESS || "1",
      RUNCODE_PW_USER_DATA: userData,
    },
    stdio: ["pipe", "pipe", "pipe"],
    windowsHide: true,
  });
  const pending = new Map();
  let ready = null;
  const readyWait = new Promise((resolve, reject) => {
    const t = setTimeout(() => reject(new Error("sidecar ready timeout")), 30_000);
    ready = { resolve: (v) => { clearTimeout(t); resolve(v); }, reject };
  });

  child.stderr.on("data", (buf) => {
    process.stderr.write(buf);
  });

  const rl = createInterface({ input: child.stdout });
  rl.on("line", (line) => {
    let msg;
    try {
      msg = JSON.parse(line);
    } catch {
      return;
    }
    if (msg.type === "ready") {
      ready.resolve(msg);
      return;
    }
    if (msg.id != null && pending.has(msg.id)) {
      pending.get(msg.id)(msg);
      pending.delete(msg.id);
    }
  });

  let seq = 0;
  function call(op, args = {}) {
    const id = `req_${++seq}`;
    return new Promise((resolve, reject) => {
      const t = setTimeout(() => {
        pending.delete(id);
        reject(new Error(`timeout waiting for ${op}`));
      }, 45_000);
      pending.set(id, (msg) => {
        clearTimeout(t);
        resolve(msg);
      });
      child.stdin.write(JSON.stringify({ id, op, args }) + "\n");
    });
  }

  return { child, readyWait, call };
}

async function main() {
  if (!existsSync(join(__dirname, "node_modules", "playwright"))) {
    console.error("DEPENDENCY: 请先在本目录执行 npm ci（勿依赖验收脚本自动安装）");
    process.exit(2);
  }

  const userData = mkdtempSync(join(tmpdir(), "runcode-pw-accept-"));
  const primary = await startStatic(8765, PILOT);
  // Bait server: empty root still counts hits if navigated.
  const baitRoot = PILOT; // same files; we only care that hits stay 0 on denied nav
  const bait = await startStatic(8766, baitRoot);
  const baitHitsBefore = bait.hits.count;

  const sc = startSidecar(userData);
  await sc.readyWait;
  console.log("ready ok");

  let r = await sc.call("navigate", { url: `${ORIGIN}/form.html` });
  assert(r.ok, `navigate failed: ${JSON.stringify(r)}`);
  console.log("navigate ok", r.result.url);

  r = await sc.call("snapshot", { maxNodes: 200 });
  assert(r.ok, `snapshot failed: ${JSON.stringify(r)}`);
  const nodes = r.result.nodes || [];
  const nick = nodes.find((n) => /昵称|nickname|name/i.test(n.name) || n.role === "textbox");
  const submit = nodes.find((n) => n.role === "button" && /提交/.test(n.name));
  assert(nick, `no nickname field in ${JSON.stringify(nodes)}`);
  assert(submit, `no submit button in ${JSON.stringify(nodes)}`);
  const snap1 = r.result.snapshotId;
  console.log("snapshot ok", snap1, "refs", nick.ref, submit.ref);

  r = await sc.call("type", {
    snapshotId: snap1,
    ref: nick.ref,
    text: "alice",
    clear: true,
  });
  assert(r.ok, `type failed: ${JSON.stringify(r)}`);
  assert(r.result.typedChars === 5, `typedChars=${r.result.typedChars}`);
  assert(!JSON.stringify(r).includes("alice"), "type must not echo text");
  console.log("type ok");

  // Need fresh snapshot after type (refs invalidated).
  r = await sc.call("snapshot", {});
  assert(r.ok, `snapshot2 failed: ${JSON.stringify(r)}`);
  const snap2 = r.result.snapshotId;
  const submit2 = (r.result.nodes || []).find((n) => n.role === "button" && /提交/.test(n.name));
  assert(submit2, "submit missing after type");

  r = await sc.call("click", { snapshotId: snap2, ref: submit2.ref });
  assert(r.ok, `click failed: ${JSON.stringify(r)}`);
  console.log("click ok");

  r = await sc.call("snapshot", {});
  assert(r.ok, `snapshot3 failed: ${JSON.stringify(r)}`);
  const body = r.result.bodyText || "";
  assert(body.includes("已提交：alice"), `expected 已提交：alice in bodyText=${body}`);
  console.log("observe ok", body.slice(0, 80));

  // STALE_REF: reuse snap2 after newer snapshot.
  r = await sc.call("click", { snapshotId: snap2, ref: submit2.ref });
  assert(!r.ok && r.error?.code === "STALE_REF", `want STALE_REF, got ${JSON.stringify(r)}`);
  console.log("STALE_REF ok");

  const baitBeforeNav = bait.hits.count;
  r = await sc.call("navigate", { url: `${BAIT}/` });
  assert(!r.ok && r.error?.code === "ORIGIN_DENIED", `want ORIGIN_DENIED, got ${JSON.stringify(r)}`);
  // Give a moment; hits should not increase from a successful document load.
  await new Promise((r) => setTimeout(r, 200));
  assert(
    bait.hits.count === baitBeforeNav,
    `bait server hits increased (${baitHitsBefore} -> ${bait.hits.count}); navigation leaked`,
  );
  console.log("ORIGIN_DENIED ok; bait hits=", bait.hits.count);

  r = await sc.call("shutdown", {});
  assert(r.ok, `shutdown failed: ${JSON.stringify(r)}`);
  console.log("shutdown ok");

  primary.server.close();
  bait.server.close();
  // Child should exit shortly.
  await new Promise((r) => setTimeout(r, 500));
  if (!sc.child.killed && sc.child.exitCode == null) {
    sc.child.kill();
  }
  console.log("P2 ACCEPT PASS");
}

main().catch((err) => {
  console.error("P2 ACCEPT FAIL:", err.message || err);
  process.exit(1);
});
