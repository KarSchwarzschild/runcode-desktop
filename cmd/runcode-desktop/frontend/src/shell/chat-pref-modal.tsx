import { useState } from 'react'
import { BTN, BTN_PRIMARY } from '@/ui/tokens'
import { Banner } from '@/ui/feedback'
import { ChatPrefScopes, errText, saveChatPref, type ChatPrefScope } from '@/core/bridge'

/** 确认把一条本人提问记为聊天偏好。绑定发起时的 session / question / workspace；取消不写库。 */
export function ChatPrefModal({
  sessionId, questionId, workspace, initialText, onClose, onSaved,
}: {
  sessionId: string
  questionId: string
  workspace: string
  initialText: string
  onClose: () => void
  onSaved?: () => void
}) {
  const [text, setText] = useState(initialText.trim())
  const [scope, setScope] = useState<ChatPrefScope>(ChatPrefScopes.Project)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  async function confirm() {
    setSaving(true)
    setError('')
    try {
      await saveChatPref({ sessionId, questionId, workspace, text, scope })
      onSaved?.()
      onClose()
    } catch (e) {
      setError(errText(e))
      setSaving(false)
    }
  }

  return (
    <div className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise" onClick={onClose}>
      <div className="w-[440px] max-w-[92vw] bg-surface rounded-2xl p-[22px] shadow-modal flex flex-col gap-3" onClick={(e) => e.stopPropagation()}>
        <h3 className="m-0 text-[16px] font-bold text-ink">记为聊天偏好</h3>
        <p className="m-0 text-[13px] text-muted leading-relaxed">
          只保存你确认的一句话。默认仅当前项目；也可选本机所有项目。关闭个性化或删除条目后，新聊天不再带入——不会改写旧聊天。
        </p>
        <label className="flex flex-col gap-1.5">
          <span className="text-[12px] text-faint">偏好表述</span>
          <textarea
            className="font-sans text-[13px] leading-relaxed bg-surface2 text-ink border border-line2 rounded-field px-3 py-2 outline-none focus:border-primary focus:shadow-focus min-h-[88px] resize-y"
            value={text}
            maxLength={200}
            onChange={(e) => setText(e.target.value)}
            placeholder="例如：写周报时先给结论，再列风险"
          />
        </label>
        <fieldset className="m-0 p-0 border-0 flex flex-col gap-1.5">
          <legend className="text-[12px] text-faint px-0">范围</legend>
          <label className="flex items-start gap-2 text-[13px] text-ink">
            <input type="radio" className="mt-1" checked={scope === ChatPrefScopes.Project} onChange={() => setScope(ChatPrefScopes.Project)} />
            <span>仅当前项目（推荐）—— 换到其他工作区不会带上这条</span>
          </label>
          <label className="flex items-start gap-2 text-[13px] text-ink">
            <input type="radio" className="mt-1" checked={scope === ChatPrefScopes.User} onChange={() => setScope(ChatPrefScopes.User)} />
            <span>本机所有项目 —— 仍只存在本机用户目录，不是平台账号同步</span>
          </label>
        </fieldset>
        {error && <Banner tone="danger">{error}</Banner>}
        <div className="mt-1 flex justify-end gap-2.5">
          <button type="button" className={`${BTN} px-5`} disabled={saving} onClick={onClose}>取消</button>
          <button type="button" className={`${BTN} ${BTN_PRIMARY} px-5`} disabled={saving || !text.trim()} onClick={() => void confirm()}>
            {saving ? '保存中…' : '确认保存'}
          </button>
        </div>
      </div>
    </div>
  )
}
