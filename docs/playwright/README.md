# Playwright × runcode（分支 `playwright-1130`）

本目录是 Playwright 隔离浏览器自动化的设计与执行依据。当前实现已从一期“单 loopback origin 试点”升级为“任意合法 HTTP(S)”。

| 文档 | 用途 |
|---|---|
| [sidecar-协议.md](./sidecar-协议.md) | 当前 JSONL 协议 |

## 当前能力

- `browser_navigate` / `browser_snapshot` / `browser_click` / `browser_type` 四工具不变。
- 任意 `http://` / `https://` host、port、内网地址和跨 origin redirect。
- 拒绝 `file:`、`about:`、`data:` 页面导航、非法 URL 和 URL userinfo。
- 每个 `sessionId + generation` 使用独立 sidecar 和 persistent profile。
- 默认 headed；可通过 `RUNCODE_PW_HEADLESS=1` 使用 headless。
- 密码框、file input、登录墙、CAPTCHA 仍停止自动操作。

## 启用

测试版：

```powershell
./scripts/build-desktop.sh --brand zhikai-guokai --test
```

测试版默认开启，无需 origin。正式版：

```powershell
$env:RUNCODE_BROWSER_AUTO="1"
# 可选无头：$env:RUNCODE_PW_HEADLESS="1"
```

`RUNCODE_BROWSER_AUTO=0` 在所有构建中强制关闭。旧 `RUNCODE_BROWSER_ORIGIN` 和 `RUNCODE_PW_ORIGIN` 不再参与授权。

## 代码落点

- `internal/desktop/browser_auto_config.go` — 开关
- `internal/desktop/browser_auto.go` + `app.go` — per-session registry、ExtraTools、Close
- `internal/browserautotool/` — 四工具、Driver、URL 边界、`EnsureSidecar` 自动配置
- `internal/browserautotool/sidecar/` — Node Playwright JSONL（源码嵌入二进制；缺失时写出到 `%AppData%\runcode\browser-sidecar` 并 `npm ci`）
