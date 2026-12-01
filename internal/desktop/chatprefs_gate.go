package desktop

// 聊天偏好「能不能装进这次请求」的闸门。
//
// 产品承诺（见 personal-memory 执行方案）：候选在本机产生、内容在本机保存，
// 只有经确认的本机模型推理链路才能使用。本文件只回答那一问——不读写偏好库、
// 不拼提示词。装载与注入在 chatprefs_inject（切片 C）。
//
// # 为什么认 PassportModel.Local，不认 127.0.0.1
//
// 「推理是否在内网完成」是基座事实，由模型清单的 Local 字段下发（见
// protocol.PassportModel）。客户端猜 URL / 名称会漂：自填 localhost 可能只是
// 转发到云端的代理；通行证 BaseURL 也可能是本机 Bridge 再出网。与 OA 闸门同一
// 条红线：只认清单标记；查不到或标记为假 → 不注入。
//
// # 禁止路径（判断失败同样拒绝）
//
// 子代理、标题生成等辅助调用、OA 锁定会话、非通行证连接、清单里非 Local 的
// 通行证模型、上下文审核已开启（测试版完整落盘请求时首期不注入）。

// chatPrefRequestKind 区分「这次请求是干什么的」。主回合以外一律不带偏好。
type chatPrefRequestKind string

const (
	chatPrefKindMainTurn chatPrefRequestKind = "main"
	chatPrefKindSubagent chatPrefRequestKind = "subagent"
	chatPrefKindTitle    chatPrefRequestKind = "title"
	chatPrefKindAux      chatPrefRequestKind = "aux"
)

// chatPrefGateInput 是闸门所需的已解析事实。调用方负责查清单 / OA 锁 / 审核开关；
// 本函数不做 I/O，便于单测锁死每条拒绝理由。
type chatPrefGateInput struct {
	Kind chatPrefRequestKind
	// PersonalizedEnabled 是用户总开关；关闭后既不建议也不装载。
	PersonalizedEnabled bool
	// Passport 为真表示这条连接走通行证（TokenSource / usingPassport）。
	Passport bool
	// ModelID 仅用于拒绝说明；不参与放行启发式。
	ModelID string
	// ModelLocalKnown 为假表示清单查询失败或找不到该模型——按「判断失败」拒绝。
	ModelLocalKnown bool
	// ModelLocal 为真表示清单上该模型标了 Local（内网推理）。
	ModelLocal bool
	// OALocked 为真表示本会话已读过 OA、钉在本地模型上——产品首期仍不带偏好。
	OALocked bool
	// ContextAuditEnabled：测试版上下文审核会完整记录请求；首期开启时不注入。
	ContextAuditEnabled bool
}

// chatPrefGateDecision 是闸门结论。Allowed 为假时 Reason 是给日志 / 管理页用的中文说明，
// 不得包含偏好正文。
type chatPrefGateDecision struct {
	Allowed bool
	Reason  string
}

// evaluateChatPrefGate 决定这次请求能不能带上「我的聊天偏好」。
//
// 顺序故意先拦范围再拦目的地：子代理即使跑在 Local 模型上也不能继承私人偏好
// （引擎 BasePrompt 会把 SystemPromptAppend 传给子代理——切片 C 不得靠那条通道注入）。
func evaluateChatPrefGate(in chatPrefGateInput) chatPrefGateDecision {
	if !in.PersonalizedEnabled {
		return chatPrefGateDecision{Reason: "个性化已关闭"}
	}
	switch in.Kind {
	case chatPrefKindMainTurn:
		// ok
	case chatPrefKindSubagent:
		return chatPrefGateDecision{Reason: "子代理请求不装载聊天偏好"}
	case chatPrefKindTitle:
		return chatPrefGateDecision{Reason: "标题生成不装载聊天偏好"}
	case chatPrefKindAux:
		return chatPrefGateDecision{Reason: "辅助调用不装载聊天偏好"}
	default:
		return chatPrefGateDecision{Reason: "未知请求类型，拒绝装载聊天偏好"}
	}
	if in.OALocked {
		return chatPrefGateDecision{Reason: "OA 锁定会话不装载聊天偏好"}
	}
	if in.ContextAuditEnabled {
		return chatPrefGateDecision{Reason: "上下文审核开启时不装载聊天偏好（避免完整请求落盘）"}
	}
	if !in.Passport {
		return chatPrefGateDecision{Reason: "非通行证连接不能使用聊天偏好（自填端点/自定义模型不认定为本机推理）"}
	}
	if !in.ModelLocalKnown {
		return chatPrefGateDecision{Reason: "无法确认模型是否为本机推理，拒绝装载聊天偏好"}
	}
	if !in.ModelLocal {
		return chatPrefGateDecision{Reason: "当前通行证模型未标记为本地推理，拒绝装载聊天偏好"}
	}
	return chatPrefGateDecision{Allowed: true}
}
