package protocol

// 模型调用 use_vault_env：请用户确认后把已存凭据注入本会话 Bash ToolEnv。
// 确认事件与工具结果均不含明文。

// EventVaultEnvRequest 是一次「注入本会话环境变量」确认。
const EventVaultEnvRequest = "vault:env_request"

// EventVaultEnvDone 撤回一次注入确认。
const EventVaultEnvDone = "vault:env_done"

// VaultEnvRequest 发给前端（无明文）。
type VaultEnvRequest struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	URL       string `json:"url,omitempty"`
	Username  string `json:"username,omitempty"`
	EnvKey    string `json:"envKey"`
	// UsernameEnvKey 非空时，宿主还会注入该变量承载用户名元数据。
	UsernameEnvKey string `json:"usernameEnvKey,omitempty"`
}

// VaultEnvDone 撤回一次请求。
type VaultEnvDone struct {
	ID string `json:"id"`
}
