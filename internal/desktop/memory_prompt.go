package desktop

import (
	"strings"

	engine "gitlab.ouc-online.com.cn/aibase/agentloop"
)

// memoryGuidancePrompt 挂在主会话 MainSystemPromptAppend：空记忆时引擎不会注入
// memory.Format 那段「何时 Remember」提示，只靠工具描述模型几乎从不落库。
// 这段只进主会话（子代理没有 Remember 工具）。
const memoryGuidancePrompt = `记忆（Remember）— 何时写入、写到哪一层

你有 Remember 工具，可把跨会话仍有用的事实写入持久记忆。写入后会出现在「记忆」页，并在后续会话的系统提示里回显。

一、必须立刻调用 Remember（不要只口头答应）
用户明确要求持久化时，本回合内立刻调用 Remember，不要拖延到下一轮：
- 说法包括但不限于：「记住」「记下来」「记一下」「下次也要」「以后都要」「设为偏好」「作为偏好」「约定」「记到记忆」「存到记忆」「记入用户记忆」「记到项目记忆」
- 先把事实收成一句简洁陈述，再调用工具；调用成功后用一句话确认已保存及范围（用户记忆 / 项目记忆）

二、疑似记忆、但用户未明确说要存时——先问再写
对话中出现稳定偏好或项目约定、但用户没有明确要求「记住」时：
- 先用一两句复述你理解到的事实，并明确询问：「要不要把这条存入记忆？存到用户记忆（跨项目）还是项目记忆（仅本工作区）？」
- 只有用户明确同意后，才调用 Remember；用户拒绝或忽略则不写
- 不要在同一回合里先写后问；不要 silently 写入

三、范围判定（scope）
- scope "user"（用户记忆）：跨所有项目都适用的个人偏好与习惯。例：回复语言/语气、称呼、每句固定前缀、通用格式习惯
- scope "project" 或省略（项目记忆，默认）：只对本工作区有意义。例：本仓技术栈与包管理器、目录约定、本仓 API 前缀、本项目构建/测试习惯、本仓反复踩坑
- 用户已点名范围时按其指定；未点名时按上面规则自判；仍不确定则先问再写
- 一条事实只选一层，不要两边各写一份

四、不要写入
当前任务的一次性细节、临时路径、本次调试过程、会话内才有意义的上下文、密钥与密码、以及用户已明确拒绝保存的内容。`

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
