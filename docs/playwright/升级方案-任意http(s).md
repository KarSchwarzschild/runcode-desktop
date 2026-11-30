# 升级方案：任意 http(s) 网页自动化（基本功能）

> **相对一期：** [方案.md](./方案.md) 绑定「单 loopback origin」试点  
> **目标仓 / 分支：** `runcode-desktop` / `playwright-1130`  
> **本文性质：** 升级设计依据；**先写方案、后改代码**。  
> **本期明确不做：** 审批策略增强、外泄防护、登录态/凭据、handoff、截图、设置页。只求「能导航并操作任意 http(s) 页面」的基本闭环。

---

## 0. 动机（一期哪里不够）

一期为可控验收，把隔离浏览器锁在**一个绑定来源**（默认 `http://127.0.0.1:8765`）：

- Go：`AllowURL(boundOrigin, url)` 比 scheme+host:port  
- Sidecar：`RUNCODE_PW_ORIGIN` + `assertURLAllowed`；页内跳转 / `page.route` 越界会 abort  
- 配置：缺 origin 则不注册工具（正式版）或测试版默认塞死 `8765`

结果：本地试点表单能跑通，但**不能**打开一般网站（百度、文档站、内网业务页等）。  
产品期望改为：**模型可对任意 `http://` / `https://` 做 navigate → snapshot → click/type**，仍用隔离 profile，默认有界面。

---

## 1. 升级后目标（基本功能）

### 1.1 做

| 项 | 说明 |
|---|---|
| URL 范围 | 任意合法 `http` / `https` URL（含公网、内网主机名、非 loopback IP） |
| 重定向 | 导航过程中跳到另一 http(s) 主机**允许**（最终 URL 仍须是 http/https） |
| 四工具不变 | `browser_navigate` / `browser_snapshot` / `browser_click` / `browser_type` |
| 隔离浏览器 | 继续 per-session 独立 user-data；不附着用户日常 Chrome/Edge 配置 |
| 有界面 | 默认 headed（`RUNCODE_PW_HEADLESS` 未设或 `0`） |
| 测试版默认开 | `--test` 仍默认可注册四工具；**不再依赖绑定 origin** |
| Sidecar 旁路 | 继续 `bin/sidecar` 捆绑；解析顺序不变 |

### 1.2 仍拒绝（底线，非「安全产品」，只是协议/实现边界）

| 拒绝 | 原因 |
|---|---|
| `file://`、`about:`、`data:`、自定义 scheme | 不是「网页」导航语义；易越权读盘 |
| URL 内嵌 userinfo（`https://user:pass@host`） | 一期已拒；避免把明文口令写进工具参数 |
| 无 scheme / 非法 URL | 明确报错 |

### 1.3 本期明确不做（记入文档，施工时禁止顺手做）

- 审批 / 换域弹窗策略改造（可继续沿用现有 `ClassMutating` 通用审批，**不**为本期设计新闸门）  
- 外泄、SSRF、企业代理策略、NO_PROXY 专项  
- 登录态复用、Cookie 导入、密码框自动填、handoff 后续跑  
- 下载 / 上传 / 多标签 / iframe 深度策略 / 截图工具  
- 改 `agentloop`、削弱 `open_browser`、设置页 UI  

> 说明：用户已确认本期**先不考虑**审批、外泄、登录态风险；方案与实现以「打得开、点得了、填得了」为准。后续若要上生产边界，另开「安全加固」升期。

---

## 2. 与一期契约的差异（对照表）

| 点 | 一期（现状） | 本升级 |
|---|---|---|
| 允许范围 | 单绑定 origin（host:port） | 任意 http(s) |
| `RUNCODE_BROWSER_ORIGIN` | 注册前置条件 / 测试版默认 `8765` | **废弃为可选**（可忽略；兼容期可读但不强制） |
| `RUNCODE_PW_ORIGIN` | sidecar 必填 | **不再必填**；或改为「无限制模式」哨兵 |
| `ORIGIN_DENIED` | 跨端口/跨站 | 仅 scheme 非法、嵌入凭据、非 http(s) |
| `page.route` 拦跨 origin | 有 | **拆除或改为只拦非 http(s)** |
| 试点页 `8765` | 验收主路径 | 降为**可选**回归样例；主验收改为公网或任意 https 页 |
| accept 脚本「8766 拒绝」 | 门禁 | **删除或改写**（跨端口应成功） |

---

## 3. 架构：改哪里（仍不改引擎）

```text
LLM
  → ExtraTools browser_*
  → browserautotool（放宽 AllowURL）
  → Driver / sidecar（放宽 navigate + route）
  → 隔离 Chromium/Edge（不变）
```

**不改：** agentloop、CLI、server、`open_browser` 本机回环语义、会话 Close 销毁 Driver。

### 3.1 建议改动清单

| 路径 | 动作 |
|---|---|
| `internal/browserautotool/session.go` | `AllowURL`：去掉 bound-host 比较；只校验 http(s)+无 userinfo。可改名 `AllowHTTPURL`；`boundOrigin` 字段可空或删除 |
| `internal/browserautotool/tools.go` | navigate 调用新校验；错误文案改成「非 http(s)」类 |
| `internal/browserautotool/driver.go` | 不再强制 `RUNCODE_PW_ORIGIN`；可停止向 sidecar 传 origin，或传空表示开放模式 |
| `internal/browserautotool/sidecar/server.mjs` | `assertURLAllowed` 只查 scheme；去掉「必须匹配 bound origin」；`handleNavigate` 不因缺 origin 失败；最终 URL / 重定向同样只验 http(s)；`page.route` 仅 abort 非 http(s)（或整段 route 去掉，仅靠 goto 前校验） |
| `internal/desktop/browser_auto_config.go` | 启用条件：**不再要求 origin**。测试版默认开；正式版仍 `RUNCODE_BROWSER_AUTO=1`。删除或旁路 `defaultBrowserOrigin` |
| `internal/desktop/browser_auto.go` | 提示词改为「可打开任意 http(s)；先 snapshot 再 click/type；敏感页仍建议停手」（敏感停手可保留文案，不做强制检测增强） |
| `internal/desktop/*_test.go` / `browserautotool/*_test.go` | 单测：公网 URL 通过；`file://` 拒绝；跨 host 不再 `ORIGIN_DENIED` |
| `sidecar/accept.mjs` | 新门禁：打开任意 https 样例页（或本地多端口两页）→ snapshot →（可选轻操作）；**去掉**「8766 必须拒绝」 |
| `docs/playwright/*` + Desktop `playwright/*` | README / 手册补「二期：任意 http(s)」；试点页文档标为可选 |

### 3.2 配置语义（升级后）

```text
RUNCODE_BROWSER_AUTO=1          # 正式版开启（测试版默认可不设）
RUNCODE_BROWSER_AUTO=0          # 强制关（含测试版）
RUNCODE_BROWSER_ORIGIN=...      # 兼容：有则可记日志/忽略；不再作为注册条件
RUNCODE_PW_HEADLESS=0|1         # 默认有界面
RUNCODE_PW_SIDECAR_DIR=...      # 仅 sidecar 不在 EXE 旁时需要
```

---

## 4. 协议与错误码

JSONL 方法名、四工具 schema **不变**。

| 码 | 一期含义 | 升级后 |
|---|---|---|
| `ORIGIN_DENIED` | 越绑定来源 | **收窄**：非 http(s)、非法 URL、嵌入凭据（可保留码名以免前端大改，或逐步改文案为「URL_DENIED」——实施时二选一，推荐**暂留码名、改 message**） |
| `STALE_REF` / `NOT_FOUND` / `DEPENDENCY` / `TIMEOUT` | 不变 | 不变 |

导航结果继续返回最终 `url` + `title`（可能与请求 URL 不同，因重定向）。

---

## 5. 推荐实施阶段（施工时可另开手册）

| 阶段 | 内容 | 门禁 |
|---|---|---|
| **U0** | 冻结本升级方案；确认「不做审批/外泄/登录态」 | 文档进 Desktop `playwright/` |
| **U1** | Go `AllowURL` 放宽 + 单测 | `go test ./internal/browserautotool/...` 绿；跨 host 不再拒 |
| **U2** | Sidecar 放宽 + 改/换 accept | `npm run accept` 对任意 http(s) 样例通过；旧「8766 拒绝」删除 |
| **U3** | `browser_auto_config` 去掉 origin 前置；提示词；桌面联调 | 测试版无 env 可打开例如 `https://example.com`，snapshot 有节点；默认有界面 |
| **U4** | 文档与 README 同步；可选再打测试包 | 目录说明「无需 8765」 |

每阶段仍遵守：不改 agentloop；不扩大到下载/上传/handoff。

---

## 6. 验收标准（基本功能）

1. **公网：** `browser_navigate` → `https://example.com/`（或同等稳定页）成功；`browser_snapshot` 返回可读节点。  
2. **另一域名：** 再 navigate 到另一 https 主机成功（证明无单 origin 锁）。  
3. **拒绝：** `file:///C:/Windows`（或等价）→ 明确失败，非静默。  
4. **闭环（可选）：** 任意带输入框的公开页或本地静态页：type + click 后 snapshot 可见变化。  
5. **可见性：** 未设 headless 时用户能看到隔离浏览器窗口。  
6. **生命周期：** 关会话后 sidecar/浏览器进程退出（沿用一期 Close）。

本地 `127.0.0.1:8765` 试点页**可以**继续用，但**不再是唯一合法目标**。

---

## 7. 风险与已知妥协（写明但不在本期修）

| 项 | 说明 |
|---|---|
| 无域名审批 | 模型可打开任意网站；本期接受 |
| 无登录态隔离产品化 | 隔离 profile 已空，但用户可在可见窗口里手动登录；本期不管理 |
| 无外泄专项 | 页面内容经 snapshot 进模型上下文；本期不截断策略升级 |
| 企业网 / 证书 / 代理 | 跟随系统/Playwright 默认；出问题另开 |

这些不阻塞 U1–U4 的「基本功能」交付。

---

## 8. 与现有文档关系

| 文档 | 关系 |
|---|---|
| [方案.md](./方案.md) | 一期冻结设计；本升级**覆盖**其「单 origin / 禁跨 origin」条款 |
| [分阶段执行手册.md](./分阶段执行手册.md) | P0–P6 已 DONE；本升级用 **U0–U4**，不回溯改写 P 门禁历史 |
| [sidecar-协议.md](./sidecar-协议.md) | 实施 U2 时同步改「origin 必填 / ORIGIN_DENIED」描述 |
| [试点页.md](./试点页.md) | 降为可选样例；主路径改为任意 http(s) |
| [README.md](./README.md) | 增加本文件链接与「二期状态」 |

---

## 9. 一句话结论

**在现有 ExtraTools + 隔离 Playwright sidecar 上，去掉「绑定单 origin」闸门，使 `browser_*` 可对任意 http(s) 导航与操作；审批/外泄/登录态留待后续升期。**
