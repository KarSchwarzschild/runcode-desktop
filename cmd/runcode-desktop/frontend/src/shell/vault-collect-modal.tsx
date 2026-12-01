// 缺密收密：用户可编辑密码，布局对齐设置详情（图二）。
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { BTN, BTN_PRIMARY } from '@/ui/tokens'
import { FIELD_CLS } from '@/ui/fields'
import { Icon } from '@/ui/icons'
import { isComposingKey } from '@/ui/keys'
import type { VaultCollectRequest } from '@/core/bridge'
import { createHoldRevealController } from './vault-peek'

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

export function VaultCollectModal({
  req,
  remaining = 0,
  onAccept,
  onReject,
}: {
  req: VaultCollectRequest
  remaining?: number
  onAccept: (fields: {
    url: string
    username: string
    notes: string
    envKey: string
    password: string
  }) => void
  onReject: () => void
}) {
  const [url, setUrl] = useState(req.url || '')
  const [username, setUsername] = useState(req.username || '')
  const [notes, setNotes] = useState(req.notes || '')
  const [envKey, setEnvKey] = useState(req.envKey || '')
  const [password, setPassword] = useState('')
  const [peeking, setPeeking] = useState(false)
  const [busy, setBusy] = useState(false)
  const hold = useRef(createHoldRevealController()).current

  useEffect(() => {
    hold.end()
    setUrl(req.url || '')
    setUsername(req.username || '')
    setNotes(req.notes || '')
    setEnvKey(req.envKey || '')
    setPassword('')
    setPeeking(false)
    setBusy(false)
  }, [req.id, req.url, req.username, req.notes, req.envKey, hold])

  useEffect(() => {
    const hide = () => {
      hold.end()
      setPeeking(false)
    }
    window.addEventListener('blur', hide)
    return () => window.removeEventListener('blur', hide)
  }, [hold])

  const startPeek = () => {
    hold.begin()
    setPeeking(true)
  }

  const endPeek = () => {
    hold.end()
    setPeeking(false)
  }

  const canSave = url.trim().length > 0 && password.length > 0 && !busy

  const save = () => {
    if (!canSave) return
    setBusy(true)
    onAccept({
      url: url.trim(),
      username: username.trim(),
      notes: notes.trim(),
      envKey: envKey.trim(),
      password,
    })
  }

  return (
    <div className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise">
      <div className="w-[400px] max-w-[92vw] bg-surface rounded-xl p-3.5 shadow-modal flex flex-col gap-2">
        <h3 className="m-0 text-[15px] font-bold flex items-center gap-2">
          <span className="w-[8px] h-[8px] rounded-[3px] bg-amber" />输入密码并存入保险箱
        </h3>
        <p className="m-0 text-[12px] text-muted leading-snug">
          {req.reason || '脚本需要访问服务器，但对话里没有密码。'}
          {req.autoInject
            ? '确认后会把明文安全保存到本机保险箱，并会注入本会话 Bash 环境。'
            : '确认后明文只写入本机保险箱，不注入本会话环境。'}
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
          <input className={FIELD} value={username} onChange={(e) => setUsername(e.target.value)} placeholder="可选" />
        </FieldRow>
        <FieldRow label="密码">
          <div className="relative min-w-0">
            <input
              className={`${FIELD} pr-9 font-mono`}
              type={peeking ? 'text' : 'password'}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="必填"
              autoComplete="new-password"
            />
            <button
              type="button"
              className="absolute right-1.5 top-1/2 -translate-y-1/2 text-muted hover:text-ink p-1"
              title="按住查看"
              onPointerDown={(e) => {
                e.preventDefault()
                startPeek()
              }}
              onPointerUp={endPeek}
              onPointerCancel={endPeek}
              onPointerLeave={endPeek}
            >
              <Icon name="eye" size={14} />
            </button>
          </div>
        </FieldRow>
        <FieldRow label="环境变量">
          <input
            className={FIELD}
            value={envKey}
            onChange={(e) => setEnvKey(e.target.value)}
            placeholder="可选，如 VAULT_SSH_PASS"
          />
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
          <button type="button" className={`${BTN} ${BTN_PRIMARY} px-4 py-1.5 text-[12px]`} disabled={!canSave} onClick={save}>
            {busy ? '保存中…' : '存入保险箱'}
          </button>
        </div>
      </div>
    </div>
  )
}
