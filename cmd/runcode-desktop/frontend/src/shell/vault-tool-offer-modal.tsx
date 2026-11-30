// 模型 offer_vault_save 后的确认窗：存入保险箱或拒绝。按住眼睛窥视明文。
import { useEffect, useState } from 'react'
import { BTN, BTN_PRIMARY } from '@/ui/tokens'
import { FIELD_CLS } from '@/ui/fields'
import { Icon } from '@/ui/icons'
import { isComposingKey } from '@/ui/keys'
import type { VaultOfferRequest } from '@/core/bridge'

function maskValue(value: string): string {
  if (value.length <= 4) return '••••'
  return `${value.slice(0, 2)}${'•'.repeat(Math.min(12, value.length - 4))}${value.slice(-2)}`
}

export function VaultToolOfferModal({
  req,
  remaining = 0,
  onAccept,
  onReject,
}: {
  req: VaultOfferRequest
  remaining?: number
  onAccept: (name: string, label: string) => void
  onReject: () => void
}) {
  const [name, setName] = useState(req.name || 'SECRET')
  const [label, setLabel] = useState(req.label || '')
  const [busy, setBusy] = useState(false)
  const [peeking, setPeeking] = useState(false)

  useEffect(() => {
    setName(req.name || 'SECRET')
    setLabel(req.label || '')
    setBusy(false)
    setPeeking(false)
  }, [req.id, req.name, req.label, req.secret])

  useEffect(() => {
    if (!peeking) return
    const hide = () => setPeeking(false)
    window.addEventListener('blur', hide)
    return () => window.removeEventListener('blur', hide)
  }, [peeking])

  const save = () => {
    if (busy || !name.trim()) return
    setBusy(true)
    onAccept(name.trim(), label)
  }

  const stopPeek = () => setPeeking(false)

  return (
    <div className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise">
      <div className="w-[520px] max-w-[92vw] bg-surface rounded-2xl p-[22px] shadow-modal">
        <h3 className="m-0 mb-3.5 text-[16px] font-bold flex items-center gap-2.5">
          <span className="w-[9px] h-[9px] rounded-[3px] bg-amber" />存入本机保险箱？
        </h3>
        <p className="m-0 mb-3 text-[13px] text-ink">
          模型提议将对话中的凭据保存到本机保险箱。确认后<strong>不会</strong>注入终端或授权代登录；后续发送会尽量用标记替换同一明文。
        </p>
        {remaining > 0 && (
          <p className="m-0 mb-3 text-[12px] text-muted">还有 {remaining} 个待确认</p>
        )}
        <div className="text-[12px] text-muted mb-1.5">掩码预览</div>
        <div className="relative mb-3">
          <pre className="m-0 font-mono text-[12px] text-ink bg-surface2 border border-line2 rounded-lg pl-3 pr-10 py-2.5 whitespace-pre-wrap break-all max-h-28 overflow-auto">
            {peeking ? req.secret : maskValue(req.secret)}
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
            if (e.key === 'Escape') { e.preventDefault(); onReject() }
          }}
        />
        <label className="block text-[13px] text-ink mb-1.5">备注（可选）</label>
        <input className={`${FIELD_CLS} mb-3`} value={label} onChange={(e) => setLabel(e.target.value)} placeholder="仅本机可见" />
        <div className="flex flex-wrap justify-end gap-2">
          <button type="button" className={`${BTN} px-4`} disabled={busy} onClick={onReject}>
            拒绝
          </button>
          <button type="button" className={`${BTN} ${BTN_PRIMARY} px-5`} disabled={busy || !name.trim()} onClick={save}>
            {busy ? '保存中…' : '存入保险箱'}
          </button>
        </div>
      </div>
    </div>
  )
}
