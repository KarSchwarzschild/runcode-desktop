# Playwright Sidecar JSONL 协议（任意 HTTP(S) 升级）

Go 宿主与 Node sidecar 之间：**一行一条 JSON**，UTF-8，stdin/stdout。stderr 仅日志，不得承载业务应答。

## 进程生命周期

| 事件 | 行为 |
|---|---|
| 启动 | 宿主 `exec` 固定路径的 `node` + 固定脚本；cwd 为 sidecar 安装目录；**禁止**工作区路径解析 |
| 就绪 | sidecar 先向 stdout 写一行 `{"type":"ready","protocolVersion":1}` |
| 请求 | 宿主写一行 request；必须含唯一 `id` |
| 应答 | sidecar 写一行 response，`id` 与请求相同 |
| 关闭 | 宿主发 `{"id":"…","op":"shutdown"}`，等应答或超时后杀进程树 |
| 崩溃 | 宿主将本会话 BrowserSession 标为 dead；后续工具返回明确中文错误；不自动静默重启后重放 click |

环境变量（示例）：

- `RUNCODE_PW_USER_DATA`：隔离 profile 目录（每会话一代一份）
- `RUNCODE_PW_HEADLESS=0`：一期默认有界面
- `RUNCODE_PW_ORIGIN`：已废弃，sidecar 不再读取

## Request 公共字段

```json
{
  "id": "req_1",
  "op": "navigate|snapshot|click|type|shutdown",
  "args": {}
}
```

## Ops

### `navigate`

```json
{
  "id": "1",
  "op": "navigate",
  "args": { "url": "http://127.0.0.1:8765/form.html" }
}
```

成功：

```json
{
  "id": "1",
  "ok": true,
  "result": {
    "url": "http://127.0.0.1:8765/form.html",
    "title": "Pilot Form"
  }
}
```

失败（非 http(s)、非法 URL 或 userinfo）：

```json
{
  "id": "1",
  "ok": false,
  "error": {
    "code": "ORIGIN_DENIED",
    "message": "只允许 http/https，拒绝 file:"
  }
}
```

约束：

- 仅 `http:` / `https:`
- 任意 host/port 均可
- 禁止 URL userinfo
- 跟随重定向时允许跨 host；每个 document navigation 仍须满足 http(s)
- `file:`、`about:`、`data:` 和自定义 scheme 不得作为页面导航
- 页面子资源继续遵循浏览器兼容语义；`file:` 子资源会中止

### `snapshot`

```json
{
  "id": "2",
  "op": "snapshot",
  "args": { "maxNodes": 200 }
}
```

成功：

```json
{
  "id": "2",
  "ok": true,
  "result": {
    "snapshotId": "snap_3",
    "url": "http://127.0.0.1:8765/form.html",
    "title": "Pilot Form",
    "truncated": false,
    "nodes": [
      {
        "ref": "e1",
        "role": "textbox",
        "name": "昵称",
        "value": "",
        "enabled": true
      },
      {
        "ref": "e2",
        "role": "button",
        "name": "提交",
        "enabled": true
      }
    ]
  }
}
```

约束：

- `ref` 仅在本 `snapshotId` 内有效
- 新 snapshot / navigate / 成功 click|type 后旧 ref **全部作废**
- `maxNodes` 超限时 `truncated=true`，并在文本说明中告知模型
- 节点文本截断（建议 name≤80 字、value 永不回传用户已输入的敏感内容；一期样例可回短 value）
- **不把整页 HTML 回给模型**

### `click`

```json
{
  "id": "3",
  "op": "click",
  "args": { "snapshotId": "snap_3", "ref": "e2" }
}
```

- `snapshotId`+`ref` 必须匹配当前帧；否则 `STALE_REF`
- 定位不唯一 / 不可见 / disabled → 失败，不猜同名按钮

### `type`

```json
{
  "id": "4",
  "op": "type",
  "args": {
    "snapshotId": "snap_3",
    "ref": "e1",
    "text": "alice",
    "clear": true
  }
}
```

- 仅普通 textbox / searchbox 类角色；`password` / file → `UNSUPPORTED_CONTROL`
- 成功结果**不回显** `text`，只回 `{ "typedChars": 5 }`
- **不**自动按 Enter / 不连带 submit（提交靠单独 click）

### `shutdown`

```json
{ "id": "9", "op": "shutdown", "args": {} }
```

关闭 browser + context；退出码 0。

## 错误码（稳定字符串，供 Go 映射中文）

| code | 含义 |
|---|---|
| `ORIGIN_DENIED` | 非 http(s)、非法 URL 或 userinfo；名称因兼容保留 |
| `STALE_REF` | 快照/引用过期 |
| `NOT_FOUND` | ref 不存在 |
| `NOT_UNIQUE` | 定位不唯一 |
| `UNSUPPORTED_CONTROL` | 密码框/文件框等 |
| `TIMEOUT` | 导航或动作超时 |
| `CANCELLED` | 上下文取消 |
| `DEPENDENCY` | 浏览器/驱动不可用 |
| `INTERNAL` | 其它 |

## 超时建议（宿主强制）

| 操作 | 超时 |
|---|---|
| 进程 ready | 30s |
| navigate | 30s |
| snapshot | 15s |
| click / type | 15s |
| shutdown | 10s |

取消：`ctx` 取消时关闭当前请求；**不**自动重放；若不知页面是否已变，下一调用前必须先新 snapshot，且旧 ref 已作废。
