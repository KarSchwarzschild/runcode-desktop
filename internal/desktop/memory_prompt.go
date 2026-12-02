package desktop

import (
	"strings"

	engine "gitlab.ouc-online.com.cn/aibase/agentloop"
)

// memoryGuidancePrompt 是主会话唯一的「个性化 / 长期记忆」策略段，经
// MainSystemPromptAppend 注入。引擎 memory.Format 只在已有条目时回显清单，且不
// 含「先问再写」产品规则；Remember 工具描述只讲能力。本段集中写清何时写、写哪一层。
// 子代理没有 Remember，故不进 Config.SystemPromptAppend。
const memoryGuidancePrompt = `个性化与长期记忆

用 Remember 把跨会话仍有用的事实写入持久记忆（「记忆」页可查；后续会话会回显已存条目）。系统提示里若已有 Memory 清单，当作既定事实遵守，勿逐条复述。

写入时机
1. 明确要记：用户说「记住 / 记下来 / 下次也要 / 设为偏好 / 约定 / 存到记忆」等 → 本回合立刻 Remember，成功后一句确认范围。
2. 疑似可记：出现稳定偏好或项目约定、但未要求保存 → 先复述并询问「要存入用户记忆还是项目记忆？」；同意后再写，拒绝或忽略则不写。禁止先写后问。

范围（scope）
- user：跨项目个人偏好（语言、语气、称呼、固定前缀、通用格式）。
- project（默认）：仅本工作区（技术栈、目录/API 约定、本仓构建习惯与踩坑）。
用户点名则从其指定；一条只写一层。

不要写入
一次性任务细节、临时路径、本次调试过程、会话私有上下文、密钥密码、用户已拒绝的内容。`

// appendMainSystemPrompt 合并进 opts.MainSystemPromptAppend（不覆盖已有段）。
func appendMainSystemPrompt(opts *engine.Options, section string) {
	if opts == nil || strings.TrimSpace(section) == "" {
		return
	}
	if strings.TrimSpace(opts.MainSystemPromptAppend) == "" {
		opts.MainSystemPromptAppend = section
		return
	}
	opts.MainSystemPromptAppend = strings.TrimRight(opts.MainSystemPromptAppend, "\n") + "\n\n" + section
}
