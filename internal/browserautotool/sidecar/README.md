# runcode browser sidecar

**冻结源码路径：** `internal/browserautotool/sidecar/`（P2 选定）。

**运行时路径：** 安装后与主程序同级的 `sidecar/`（Windows `INSTDIR\sidecar`、Linux `/opt/apps/<name>/sidecar`、macOS `Contents/MacOS/sidecar`）。由 `scripts/build-desktop.sh` 的 `bundle_browser_sidecar` 拷到 `bin/sidecar`，再由 NSIS / nfpm 写入安装包；Go 的 `ResolveSidecarDir` 优先认这些位置。

## 一次性准备（人工 / CI，不是会话内自动）

```powershell
cd internal/browserautotool/sidecar
npm install          # 生成/使用 package-lock.json；有 lock 后可用 npm ci
npx playwright install chromium   # 可选；CDN 不通时可依赖本机 Edge/Chrome channel 回退
```

验收脚本 **不会** 调用 `npx playwright install`。  
启动顺序：Playwright 自带 Chromium → 失败则 `msedge` → 再失败则 `chrome`；一律使用 `RUNCODE_PW_USER_DATA` 隔离目录，不附着日常配置。

## 验收（P2 门禁）

```powershell
npm run accept
```

覆盖：navigate → snapshot → type → click → 观测「已提交：alice」→ STALE_REF → ORIGIN_DENIED。

## 手工启动

```powershell
$env:RUNCODE_PW_ORIGIN="http://127.0.0.1:8765"
$env:RUNCODE_PW_HEADLESS="1"
node server.mjs
```

stdin/stdout 为 JSONL；见仓库 `docs/playwright/sidecar-协议.md`。
