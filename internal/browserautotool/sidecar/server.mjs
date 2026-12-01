#!/usr/bin/env node
/**
 * runcode Playwright sidecar — JSONL over stdin/stdout.
 *
 * Path frozen at: internal/browserautotool/sidecar/
 * Protocol: docs/playwright/sidecar-协议.md (Desktop copy under playwright/)
 *
 * Env:
 *   RUNCODE_PW_USER_DATA   optional isolated profile dir
 *   RUNCODE_PW_HEADLESS    "1"/"true" = headless; default headed (0)
 *
 * Does NOT run `npx playwright install`. Missing browser → DEPENDENCY.
 */

import { createInterface } from "node:readline";
import { mkdirSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

const PROTOCOL_VERSION = 1;
const NAME_MAX = 80;
const VALUE_MAX = 80;

/** @type {import('playwright').Browser | null} */
let browser = null;
/** @type {import('playwright').BrowserContext | null} */
let context = null;
/** @type {import('playwright').Page | null} */
let page = null;

let snapshotId = null;
/** @type {Map<string, { role: string, name: string, kind: string }>} */
let refMap = new Map();
let snapSeq = 0;
let shuttingDown = false;

function log(...args) {
  console.error("[runcode-pw]", ...args);
}

function reply(id, body) {
  const line = JSON.stringify({ id, ...body });
  process.stdout.write(line + "\n");
}

function fail(id, code, message) {
  reply(id, { ok: false, error: { code, message } });
}

function assertURLAllowed(rawURL) {
  let u;
  try {
    u = new URL(rawURL);
  } catch {
    return { ok: false, code: "ORIGIN_DENIED", message: `无效 URL：${rawURL}` };
  }
  if (u.protocol !== "http:" && u.protocol !== "https:") {
    return {
      ok: false,
      code: "ORIGIN_DENIED",
      message: `只允许 http/https，拒绝 ${u.protocol}`,
    };
  }
  if (u.username || u.password) {
    return {
      ok: false,
      code: "ORIGIN_DENIED",
      message: "URL 不得包含嵌入式凭据",
    };
  }
  return { ok: true, url: u };
}

function headlessPreferred() {
  const v = (process.env.RUNCODE_PW_HEADLESS || "").trim().toLowerCase();
  return v === "1" || v === "true" || v === "yes" || v === "on";
}

function userDataDir() {
  const fromEnv = (process.env.RUNCODE_PW_USER_DATA || "").trim();
  if (fromEnv) return fromEnv;
  return join(tmpdir(), `runcode-pw-${process.pid}`);
}

async function loadPlaywright() {
  try {
    return await import("playwright");
  } catch (err) {
    const e = new Error(
      `Playwright 模块不可用（请在 internal/browserautotool/sidecar 执行 npm ci，勿在会话内 npx install）：${err?.message || err}`,
    );
    e.code = "DEPENDENCY";
    throw e;
  }
}

async function launchIsolatedContext(pw, dir) {
  const headless = headlessPreferred();
  const base = {
    headless,
    acceptDownloads: false,
    viewport: { width: 1024, height: 768 },
  };
  // Prefer Playwright's Chromium build. If missing (CDN blocked / not installed),
  // fall back to a system channel with the SAME isolated user-data dir — never the
  // user's daily profile path. Accept scripts still do not auto-download browsers.
  const attempts = [
    { label: "chromium", opts: { ...base } },
    { label: "msedge", opts: { ...base, channel: "msedge" } },
    { label: "chrome", opts: { ...base, channel: "chrome" } },
  ];
  let lastErr;
  for (const a of attempts) {
    try {
      log("launching", a.label, "userData=", dir);
      return await pw.chromium.launchPersistentContext(dir, a.opts);
    } catch (err) {
      lastErr = err;
      log("launch failed", a.label, err?.message || err);
    }
  }
  const msg = String(lastErr?.message || lastErr);
  const e = new Error(
    `无法启动隔离浏览器（已尝试 chromium/msedge/chrome）。请一次性执行 npx playwright install chromium，或安装 Edge/Chrome；验收脚本不会自动下载：${msg}`,
  );
  e.code = "DEPENDENCY";
  throw e;
}

async function ensureBrowser() {
  if (browser && context && page) return;
  const pw = await loadPlaywright();
  const dir = userDataDir();
  mkdirSync(dir, { recursive: true });
  context = await launchIsolatedContext(pw, dir);
  browser = context.browser();
  page = context.pages()[0] || (await context.newPage());

  // Re-check every top-level/frame document navigation, including redirects.
  await page.route("**/*", async (route) => {
    const req = route.request();
    if (req.isNavigationRequest() || req.resourceType() === "document") {
      const check = assertURLAllowed(req.url());
      if (!check.ok) {
        await route.abort("blockedbyclient");
        return;
      }
    }
    if (req.url().startsWith("file:")) {
      await route.abort("blockedbyclient");
      return;
    }
    await route.continue();
  });

  context.on("page", (p) => {
    // Extra windows are not part of the pilot contract — close them.
    if (p !== page) {
      p.close().catch(() => {});
    }
  });
}

function invalidateSnapshot(reason) {
  snapshotId = null;
  refMap = new Map();
  if (reason) log("snapshot invalidated:", reason);
}

function truncate(s, n) {
  s = String(s ?? "");
  if (s.length <= n) return s;
  return s.slice(0, n) + "…";
}

async function markAndCollect(maxNodes) {
  invalidateSnapshot("resnapshot");
  const collected = await page.evaluate((limit) => {
    document.querySelectorAll("[data-runcode-ref]").forEach((el) => {
      el.removeAttribute("data-runcode-ref");
    });
    const sel =
      "input:not([type=hidden]), textarea, select, button, a[href], [role=button], [role=textbox], [role=searchbox], [role=link], [role=checkbox], [role=radio], [contenteditable=true]";
    const els = Array.from(document.querySelectorAll(sel));
    const nodes = [];
    let i = 0;
    for (const el of els) {
      if (nodes.length >= limit) break;
      i += 1;
      const ref = "e" + i;
      el.setAttribute("data-runcode-ref", ref);
      const tag = el.tagName.toLowerCase();
      const type = (el.getAttribute("type") || "").toLowerCase();
      let role = el.getAttribute("role") || "";
      if (!role) {
        if (tag === "input") {
          if (type === "password") role = "textbox";
          else if (type === "file") role = "button";
          else if (type === "checkbox") role = "checkbox";
          else if (type === "radio") role = "radio";
          else if (type === "submit" || type === "button") role = "button";
          else if (type === "search") role = "searchbox";
          else role = "textbox";
        } else if (tag === "textarea") role = "textbox";
        else if (tag === "button") role = "button";
        else if (tag === "a") role = "link";
        else if (tag === "select") role = "combobox";
        else role = tag;
      }
      // Prefer visible labels over technical name=/id= attributes so models see
      // human-facing names (e.g. 「昵称」 not nickname).
      let name = el.getAttribute("aria-label") || "";
      if (!name && el.id) {
        try {
          const lab = document.querySelector(`label[for="${CSS.escape(el.id)}"]`);
          if (lab) name = lab.textContent || "";
        } catch {
          /* ignore */
        }
      }
      if (!name && el.parentElement?.tagName === "LABEL") {
        name = el.parentElement.textContent || "";
      }
      if (!name) name = el.getAttribute("placeholder") || "";
      if (!name) name = el.getAttribute("name") || "";
      if (!name) name = (el.textContent || "").trim();
      name = name.replace(/\s+/g, " ").trim();
      const enabled = !el.disabled && el.getAttribute("aria-disabled") !== "true";
      let value = "";
      if ("value" in el && type !== "password" && type !== "file") {
        value = String(el.value ?? "");
      }
      const kind =
        type === "password" ? "password" : type === "file" ? "file" : role === "searchbox" ? "searchbox" : role;
      nodes.push({ ref, role, name, value, enabled, kind, type });
    }
    const truncated = els.length > nodes.length;
    // Visible body text snippets for observe (not full HTML).
    const bodyText = (document.body?.innerText || "").replace(/\s+/g, " ").trim().slice(0, 500);
    return { nodes, truncated, bodyText };
  }, maxNodes);

  snapSeq += 1;
  snapshotId = `snap_${snapSeq}`;
  refMap = new Map();
  for (const n of collected.nodes) {
    refMap.set(n.ref, { role: n.role, name: n.name, kind: n.kind, type: n.type });
  }
  return collected;
}

function requireFreshRef(id, snapshotIdArg, ref) {
  if (!snapshotId || snapshotIdArg !== snapshotId) {
    fail(id, "STALE_REF", `引用只指向本实例当前快照；收到 snapshotId=${snapshotIdArg || "∅"}，当前=${snapshotId || "无"}。请先 browser_snapshot。`);
    return null;
  }
  if (!refMap.has(ref)) {
    fail(id, "NOT_FOUND", `当前快照不存在 ref=${ref}`);
    return null;
  }
  return refMap.get(ref);
}

async function liveControlMeta(locator) {
  return locator.evaluate((el) => {
    const tag = el.tagName.toLowerCase();
    const type = (el.getAttribute("type") || "").toLowerCase();
    let role = (el.getAttribute("role") || "").toLowerCase();
    if (!role) {
      if (tag === "input") {
        if (type === "password") role = "textbox";
        else if (type === "file") role = "button";
        else if (type === "checkbox") role = "checkbox";
        else if (type === "radio") role = "radio";
        else if (type === "submit" || type === "button") role = "button";
        else if (type === "search") role = "searchbox";
        else role = "textbox";
      } else if (tag === "textarea") {
        role = "textbox";
      } else if (tag === "button") {
        role = "button";
      } else if (tag === "a") {
        role = "link";
      } else if (tag === "select") {
        role = "combobox";
      } else {
        role = tag;
      }
    }
    return { tag, type, role };
  });
}

async function handleNavigate(id, args) {
  const check = assertURLAllowed(String(args?.url || ""));
  if (!check.ok) {
    fail(id, check.code, check.message);
    return;
  }
  try {
    await ensureBrowser();
  } catch (err) {
    fail(id, err.code || "DEPENDENCY", err.message);
    return;
  }
  invalidateSnapshot("navigate");
  try {
    const resp = await page.goto(check.url.href, {
      waitUntil: "domcontentloaded",
      timeout: 30_000,
    });
    const finalURL = page.url();
    const finalCheck = assertURLAllowed(finalURL);
    if (!finalCheck.ok) {
      fail(id, finalCheck.code, finalCheck.message);
      return;
    }
    reply(id, {
      ok: true,
      result: {
        url: finalURL,
        title: await page.title(),
        status: resp ? resp.status() : 0,
      },
    });
  } catch (err) {
    const msg = String(err?.message || err);
    if (/Timeout/i.test(msg)) {
      fail(id, "TIMEOUT", `导航超时：${msg}`);
      return;
    }
    if (/net::ERR_ABORTED|blockedbyclient/i.test(msg)) {
      fail(id, "ORIGIN_DENIED", `导航被来源限制中止：${msg}`);
      return;
    }
    fail(id, "INTERNAL", `导航失败：${msg}`);
  }
}

async function handleSnapshot(id, args) {
  let maxNodes = Number(args?.maxNodes ?? 200);
  if (!Number.isFinite(maxNodes) || maxNodes < 1) maxNodes = 200;
  if (maxNodes > 400) maxNodes = 400;
  try {
    await ensureBrowser();
  } catch (err) {
    fail(id, err.code || "DEPENDENCY", err.message);
    return;
  }
  if (!page) {
    fail(id, "INTERNAL", "尚无页面；请先 navigate");
    return;
  }
  try {
    const collected = await markAndCollect(maxNodes);
    const nodes = collected.nodes.map((n) => ({
      ref: n.ref,
      role: n.role,
      name: truncate(n.name, NAME_MAX),
      value: n.kind === "password" || n.kind === "file" ? "" : truncate(n.value, VALUE_MAX),
      enabled: n.enabled,
    }));
    reply(id, {
      ok: true,
      result: {
        snapshotId,
        url: page.url(),
        title: await page.title(),
        truncated: collected.truncated,
        bodyText: truncate(collected.bodyText, 500),
        nodes,
      },
    });
  } catch (err) {
    fail(id, "INTERNAL", `快照失败：${err?.message || err}`);
  }
}

async function handleClick(id, args) {
  const meta = requireFreshRef(id, args?.snapshotId, args?.ref);
  if (!meta) return;
  const ref = String(args.ref);
  try {
    const safe = page.locator(`[data-runcode-ref="${ref.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"]`);
    const count = await safe.count();
    if (count === 0) {
      fail(id, "NOT_FOUND", `页面上找不到 ref=${ref}（可能 DOM 已变）`);
      return;
    }
    if (count > 1) {
      fail(id, "NOT_UNIQUE", `ref=${ref} 对应 ${count} 个节点，拒绝猜测`);
      return;
    }
    const live = await liveControlMeta(safe);
    if (live.type === "file") {
      fail(id, "UNSUPPORTED_CONTROL", "拒绝操作文件选择控件；请用户手动处理，本轮停止自动操作");
      return;
    }
    await safe.click({ timeout: 15_000 });
    invalidateSnapshot("click");
    reply(id, { ok: true, result: { clicked: ref } });
  } catch (err) {
    const msg = String(err?.message || err);
    if (/Timeout/i.test(msg)) {
      fail(id, "TIMEOUT", `点击超时：${msg}`);
      return;
    }
    fail(id, "INTERNAL", `点击失败：${msg}`);
  }
}

async function handleType(id, args) {
  const meta = requireFreshRef(id, args?.snapshotId, args?.ref);
  if (!meta) return;
  const ref = String(args.ref);
  const text = args?.text == null ? "" : String(args.text);
  const clear = args?.clear !== false;
  try {
    const safe = page.locator(`[data-runcode-ref="${ref.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"]`);
    const count = await safe.count();
    if (count === 0) {
      fail(id, "NOT_FOUND", `页面上找不到 ref=${ref}`);
      return;
    }
    if (count > 1) {
      fail(id, "NOT_UNIQUE", `ref=${ref} 对应 ${count} 个节点`);
      return;
    }
    const live = await liveControlMeta(safe);
    if (live.type === "password") {
      fail(id, "UNSUPPORTED_CONTROL", "拒绝填写密码框；请用户手动处理，本轮停止自动操作");
      return;
    }
    if (live.type === "file") {
      fail(id, "UNSUPPORTED_CONTROL", "拒绝操作文件选择控件；请用户手动处理，本轮停止自动操作");
      return;
    }
    if (live.role !== "textbox" && live.role !== "searchbox") {
      fail(id, "UNSUPPORTED_CONTROL", `type 仅支持普通文本框，当前 role=${live.role}`);
      return;
    }
    if (clear) {
      await safe.fill(text, { timeout: 15_000 });
    } else {
      await safe.click({ timeout: 15_000 });
      await safe.type(text, { timeout: 15_000 });
    }
    invalidateSnapshot("type");
    // Never echo the typed text back.
    reply(id, { ok: true, result: { typedChars: [...text].length } });
  } catch (err) {
    const msg = String(err?.message || err);
    if (/Timeout/i.test(msg)) {
      fail(id, "TIMEOUT", `输入超时：${msg}`);
      return;
    }
    fail(id, "INTERNAL", `输入失败：${msg}`);
  }
}

async function handleShutdown(id) {
  shuttingDown = true;
  invalidateSnapshot("shutdown");
  try {
    if (context) await context.close();
  } catch (err) {
    log("context.close:", err?.message || err);
  }
  browser = null;
  context = null;
  page = null;
  reply(id, { ok: true, result: { closed: true } });
  // Allow the write to flush, then exit.
  setTimeout(() => process.exit(0), 10);
}

async function dispatch(msg) {
  const id = msg?.id;
  if (id == null || id === "") {
    log("drop message without id");
    return;
  }
  const op = msg?.op;
  const args = msg?.args || {};
  switch (op) {
    case "navigate":
      await handleNavigate(id, args);
      break;
    case "snapshot":
      await handleSnapshot(id, args);
      break;
    case "click":
      await handleClick(id, args);
      break;
    case "type":
      await handleType(id, args);
      break;
    case "shutdown":
      await handleShutdown(id);
      break;
    default:
      fail(id, "INTERNAL", `未知 op：${op}`);
  }
}

function main() {
  process.stdout.write(
    JSON.stringify({ type: "ready", protocolVersion: PROTOCOL_VERSION }) + "\n",
  );

  const rl = createInterface({ input: process.stdin, crlfDelay: Infinity });
  rl.on("line", (line) => {
    if (shuttingDown) return;
    line = line.trim();
    if (!line) return;
    let msg;
    try {
      msg = JSON.parse(line);
    } catch (err) {
      log("bad json:", err?.message || err);
      return;
    }
    Promise.resolve()
      .then(() => dispatch(msg))
      .catch((err) => {
        log("dispatch:", err);
        if (msg?.id != null) {
          fail(msg.id, "INTERNAL", String(err?.message || err));
        }
      });
  });

  rl.on("close", () => {
    if (!shuttingDown) {
      handleShutdown("stdin_closed").catch(() => process.exit(0));
    }
  });
}

// Avoid treating this file as a module side-effect when imported in tests later.
if (import.meta.url === pathToFileURL(process.argv[1]).href || process.argv[1]?.endsWith("server.mjs")) {
  main();
}
