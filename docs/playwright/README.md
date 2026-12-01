# Playwright × runcode（分支 `playwright-1130`）

本目录是 **设计与实施依据**。实现仓库：

```text
C:\Users\yyzxc\Desktop\Client-Platform\runcode-desktop
分支：playwright-1130
```

| 文档 | 用途 |
|---|---|
| **[分阶段执行手册.md](./分阶段执行手册.md)** | 施工顺序 P0–P6 + 门禁 |
| [方案.md](./方案.md) | 一期总设计（单 origin 试点） |
| **[升级方案-任意http(s).md](./升级方案-任意http(s).md)** | 二期：放开任意 http(s)（基本功能） |
| [sidecar-协议.md](./sidecar-协议.md) | JSONL 协议 |
| [试点页.md](./试点页.md) | 试点页说明（升级后变为可选样例） |

## 实施状态（一期）

| 阶段 | 状态 |
|---|---|
| P0–P6 | **DONE**（2026-11-30） |

代码落点：

- `internal/desktop/browser_auto_config.go` — 开关/origin  
- `internal/browserautotool/` — 四工具 + FakeSession + Driver  
- `internal/browserautotool/sidecar/` — Node Playwright JSONL  
- `internal/desktop/browser_auto.go` + `app.go` — ExtraTools 挂接与 Close 清理  
- 前端 `tool-catalog.ts` / `tool-text.ts`  

启用：

- **测试版**（`./scripts/build-desktop.sh --test`）：默认开启，默认 origin `http://127.0.0.1:8765`，默认**有界面**。
- **正式版**：仍须显式环境变量（见下）。`RUNCODE_BROWSER_AUTO=0` 可在测试版强制关闭。

Sidecar 安装位置（`ResolveSidecarDir` 优先认这些，一般**无需**手设环境变量）：

| 形态 | 路径 |
|---|---|
| 松散产物 | `cmd/runcode-desktop/bin/sidecar/` |
| Windows 安装包 | `%INSTDIR%\sidecar\`（与 EXE 同级） |
| Linux / 麒麟 deb | `/opt/apps/<产品名>/sidecar/` |
| macOS `.app` | `Contents/MacOS/sidecar/` |

`build-desktop.sh` 在 **NSIS/nfpm 之前**就把 `internal/browserautotool/sidecar`（含 `node_modules`）拷进 `bin/sidecar` 并写入安装包。缺依赖时脚本会先 `npm ci`。

```powershell
# 正式版 / 覆盖默认时：
$env:RUNCODE_BROWSER_AUTO="1"
$env:RUNCODE_BROWSER_ORIGIN="http://127.0.0.1:8765"
# 无头（可选）：$env:RUNCODE_PW_HEADLESS="1"
# 仅当 sidecar 不在 EXE 旁时：$env:RUNCODE_PW_SIDECAR_DIR="...\internal\browserautotool\sidecar"
```

开发联调一次性依赖：`cd internal/browserautotool/sidecar && npm ci`。可选 `npx playwright install chromium`；否则回退本机 Edge/Chrome 隔离 profile。
