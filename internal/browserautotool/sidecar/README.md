# runcode browser sidecar

**冻结路径：** `internal/browserautotool/sidecar/`（P2 选定；Go 宿主后续按此路径 exec）。

## 准备方式

**桌面客户端（推荐）：** 首次调用 `browser_*` 时，宿主会：

1. 优先用 EXE 旁的 `sidecar/`（打包脚本拷贝的）  
2. 若缺失：把嵌入的 `server.mjs` / `package.json` / lock 写到 `%AppData%\runcode\browser-sidecar`（macOS/Linux：`UserConfigDir/runcode/browser-sidecar`）  
3. 自动执行 `npm ci` 拉 Playwright；需要本机已有 Node ≥20（或设置页安装的 Node 运行时）  
4. 浏览器仍回退本机 Edge/Chrome，不强制 `npx playwright install`

**开发 / CI 手工：**

```powershell
cd internal/browserautotool/sidecar
npm ci
npx playwright install chromium   # 可选；CDN 不通时可依赖本机 Edge/Chrome channel 回退
```

验收脚本 **不会** 调用 `npx playwright install`。  
启动顺序：Playwright 自带 Chromium → 失败则 `msedge` → 再失败则 `chrome`；一律使用 `RUNCODE_PW_USER_DATA` 隔离目录，不附着日常配置。

## 验收（P2 门禁）

```powershell
npm run accept
```

覆盖：navigate → snapshot → type → click → 观测「已提交：alice」→ 第二 HTTP origin → 跨 origin 302 → STALE_REF → 非法 scheme 拒绝。自动验收使用操作系统分配的临时端口，不依赖公网或固定 8765/8766。

## 手工启动

```powershell
$env:RUNCODE_PW_HEADLESS="1"
node server.mjs
```

stdin/stdout 为 JSONL；见仓库 `docs/playwright/sidecar-协议.md`。
