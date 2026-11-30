// 发送前保险箱提示：客户端不会把聊天里的密钥当作「已保存密码」；
// 可存入本机保险箱。密码/密钥只在本弹窗 state，提交后清空。
// 掩码预览旁的眼睛是「按住才可见」，不是开关式 Reveal，松手立即收回。
import { useEffect, useState } from 'react'
import { BTN, BTN_PRIMARY } from '@/ui/tokens'
import { FIELD_CLS } from '@/ui/fields'
import { Icon } from '@/ui/icons'
import { isComposingKey } from '@/ui/keys'
import type { SecretHit } from '@/composer/detect-secrets'

function maskValue(value: string): string {
  if (value.length <= 4) return '••••'
  return `${value.slice(0, 2)}${'•'.repeat(Math.min(12, value.length - 4))}${value.slice(-2)}`
}

export function VaultOfferModal({
  hits,
  ambiguous,
  onEdit,
  onSaveAndSend,
  onSendRaw,
}: {
  hits: SecretHit[]
  ambiguous: boolean
  onEdit: () => void
  onSaveAndSend: (name: string, label: string) => boolean | Promise<boolean>
  onSendRaw: () => void
}) {
  const primary = hits[0]
  const [name, setName] = useState(primary?.suggestedName || 'SECRET')
  const [label, setLabel] = useState('')
  const [busy, setBusy] = useState(false)
  const [peeking, setPeeking] = useState(false)

  useEffect(() => {
    setName(primary?.suggestedName || 'SECRET')
    setLabel('')
    setBusy(false)
    setPeeking(false)
  }, [primary?.suggestedName, primary?.value])

  useEffect(() => {
    if (!peeking) return
    const hide = () => setPeeking(false)
    window.addEventListener('blur', hide)
    return () => window.removeEventListener('blur', hide)
  }, [peeking])

  const save = () => {
    if (ambiguous || busy || !name.trim()) return
    setBusy(true)
    void Promise.resolve(onSaveAndSend(name.trim(), label)).then((ok) => {
      if (!ok) setBusy(false)
    }).catch(() => setBusy(false))
  }

  const stopPeek = () => setPeeking(false)

  return (
    <div className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise">
      <div className="w-[520px] max-w-[92vw] bg-surface rounded-2xl p-[22px] shadow-modal">
        <h3 className="m-0 mb-3.5 text-[16px] font-bold flex items-center gap-2.5">
          <span className="w-[9px] h-[9px] rounded-[3px] bg-amber" />检测到疑似密钥
        </h3>
        <p className="m-0 mb-3 text-[13px] text-ink">
          客户端<strong>不会</strong>把这段内容当作「已在聊天里保存的密码」。可以存入本机保险箱；当前版本保存后不会自动注入终端。
        </p>
        {ambiguous ? (
          <p className="m-0 mb-3 text-[12px] text-amberink">
            检测到多个不同密钥。请返回编辑只保留一个，或确认仍发送原文（原文会交给模型，并可能留在历史中）。
          </p>
        ) : (
          <>
            <div className="text-[12px] text-muted mb-1.5">掩码预览</div>
            <div className="relative mb-3">
              <pre className="m-0 font-mono text-[12px] text-ink bg-surface2 border border-line2 rounded-lg pl-3 pr-10 py-2.5 whitespace-pre-wrap break-all max-h-28 overflow-auto">
                {peeking ? (primary?.value ?? '') : maskValue(primary?.value ?? '')}
              </pre>
              <button
                type="button"
                className={`absolute right-1.5 top-1.5 inline-flex items-center justify-center w-7 h-7 rounded-field border-none bg-transparent cursor-pointer select-none ${peeking ? 'text-primaryink' : 'text-faint hover:text-ink2'}`}
                title="按住显示完整内容"
                aria-label="按住显示完整内容"
                aria-pressed={peeking}
                disabled={busy}
                onPointerDown={(e) => {
                  if (e.button !== 0) return
                  e.preventDefault()
                  e.currentTarget.setPointerCapture(e.pointerId)
                  setPeeking(true)
                }}
                onPointerUp={stopPeek}
                onPointerCancel={stopPeek}
                onLostPointerCapture={stopPeek}
                onContextMenu={(e) => e.preventDefault()}
                onKeyDown={(e) => {
                  if (isComposingKey(e)) return
                  if (e.key === ' ' || e.key === 'Enter') {
                    e.preventDefault()
                    setPeeking(true)
                  }
                }}
                onKeyUp={(e) => {
                  if (e.key === ' ' || e.key === 'Enter') setPeeking(false)
                }}
                onBlur={stopPeek}
              >
                <Icon name="eye" size={16} />
              </button>
            </div>
            <label className="block text-[13px] text-ink mb-1.5">凭据名称</label>
            <input
              className={`${FIELD_CLS} mb-2`}
              value={name}
              onChange={(e) => setName(e.target.value)}
              onKeyDown={(e) => {
                if (isComposingKey(e)) return
                if (e.key === 'Enter') { e.preventDefault(); save() }
                if (e.key === 'Escape') { e.preventDefault(); onEdit() }
              }}
            />
            <label className="block text-[13px] text-ink mb-1.5">备注（可选）</label>
            <input className={`${FIELD_CLS} mb-2`} value={label} onChange={(e) => setLabel(e.target.value)} placeholder="仅本机可见" />
          </>
        )}
        <div className="text-[12px] text-muted mb-3">
          「仍发送原文」会把密钥交给模型，并可能写入对话历史。
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          <button type="button" className={`${BTN} px-4`} disabled={busy} onClick={onEdit}>
            返回编辑
          </button>
          <button type="button" className={`${BTN} px-4`} disabled={busy} onClick={onSendRaw}>
            仍发送原文
          </button>
          {!ambiguous && (
            <button type="button" className={`${BTN} ${BTN_PRIMARY} px-5`} disabled={busy || !name.trim()} onClick={save}>
              {busy ? '保存中…' : '存入保险箱并发送'}
            </button>
          )}
        </div>
      </div>
    </div>
  )
}
