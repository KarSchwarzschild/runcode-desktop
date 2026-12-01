// 模型 offer_vault_save 确认窗：与设置页详情同形（网站/用户名/密码/备注）。
import { useEffect, useState, type ReactNode } from 'react'
import { BTN, BTN_PRIMARY } from '@/ui/tokens'
import { FIELD_CLS } from '@/ui/fields'
import { Icon } from '@/ui/icons'
import { isComposingKey } from '@/ui/keys'
import type { VaultOfferRequest } from '@/core/bridge'

const FIELD = `${FIELD_CLS} w-full box-border`
const LABEL_W = 'w-[84px] flex-none text-[12px] text-muted leading-none pt-2.5'

function FieldRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-start gap-2 min-w-0">
      <div className={LABEL_W}>{label}</div>
      <div className="flex-1 min-w-0">{children}</div>
    </div>
  )
}

export function VaultToolOfferModal({
  req,
  remaining = 0,
  onAccept,
  onReject,
}: {
  req: VaultOfferRequest
  remaining?: number
  onAccept: (fields: { url: string; username: string; notes: string; name?: string }) => void
  onReject: () => void
}) {
  const [url, setUrl] = useState(req.url || '')
  const [username, setUsername] = useState(req.username || '')
  const [notes, setNotes] = useState(req.notes || req.label || '')
  const [busy, setBusy] = useState(false)
  const [peeking, setPeeking] = useState(false)

  useEffect(() => {
    setUrl(req.url || '')
    setUsername(req.username || '')
    setNotes(req.notes || req.label || '')
    setBusy(false)
    setPeeking(false)
  }, [req.id, req.url, req.username, req.notes, req.label, req.secret])

  useEffect(() => {
    if (!peeking) return
    const hide = () => setPeeking(false)
    window.addEventListener('blur', hide)
    return () => window.removeEventListener('blur', hide)
  }, [peeking])

  const canSave = url.trim().length > 0 && !busy

  const save = () => {
    if (!canSave) return
    setBusy(true)
    onAccept({
      url: url.trim(),
      username: username.trim(),
      notes: notes.trim(),
      name: req.name,
    })
  }

  const stopPeek = () => setPeeking(false)

  return (
    <div className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise">
      <div className="w-[400px] max-w-[92vw] bg-surface rounded-xl p-3.5 shadow-modal flex flex-col gap-2">
        <h3 className="m-0 text-[15px] font-bold flex items-center gap-2">
          <span className="w-[8px] h-[8px] rounded-[3px] bg-amber" />存入本机保险箱？
        </h3>
        <p className="m-0 text-[12px] text-muted leading-snug">
          {req.autoInject
            ? '确认后会注入本会话 Bash 环境，关闭会话后清除；后续发送会尽量用标记替换同一明文。'
            : '确认后只写入本机保险箱，不注入终端或授权代登录；后续发送会尽量用标记替换同一明文。'}
        </p>
        {remaining > 0 && (
          <p className="m-0 text-[12px] text-muted">还有 {remaining} 个待确认</p>
        )}

        <FieldRow label="网站或服务器">
          <input
            className={FIELD}
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://example.com 或 host:port"
            autoFocus
            onKeyDown={(e) => {
              if (isComposingKey(e)) return
              if (e.key === 'Escape') { e.preventDefault(); onReject() }
            }}
          />
        </FieldRow>

        <FieldRow label="用户名">
          <input
            className={FIELD}
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            placeholder="可选"
          />
        </FieldRow>

        <FieldRow label="密码">
          <div className="relative min-w-0">
            <input
              className={`${FIELD} pr-9 font-mono`}
              type={peeking ? 'text' : 'password'}
              readOnly
              value={peeking ? req.secret : '••••••••'}
              tabIndex={-1}
            />
            <button
              type="button"
              className="absolute right-1.5 top-1/2 -translate-y-1/2 text-muted hover:text-ink p-1"
              title="按住查看"
              disabled={busy}
              onMouseDown={() => setPeeking(true)}
              onMouseUp={stopPeek}
              onMouseLeave={stopPeek}
              onTouchStart={(e) => { e.preventDefault(); setPeeking(true) }}
              onTouchEnd={stopPeek}
            >
              <Icon name="eye" size={14} />
            </button>
          </div>
        </FieldRow>

        <FieldRow label="备注">
          <textarea
            className={`${FIELD} min-h-[52px] max-h-[120px] resize-y py-2`}
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="未添加任何备注"
            rows={2}
          />
        </FieldRow>

        <div className="flex items-center justify-end gap-1.5 pt-0.5">
          <button type="button" className={`${BTN} px-4 py-1.5 text-[12px]`} disabled={busy} onClick={onReject}>
            拒绝
          </button>
          <button
            type="button"
            className={`${BTN} ${BTN_PRIMARY} px-4 py-1.5 text-[12px]`}
            disabled={!canSave}
            onClick={save}
          >
            {busy ? '保存中…' : '存入保险箱'}
          </button>
        </div>
      </div>
    </div>
  )
}
