// 模型 offer_vault_save 确认窗：对话已有密时密码仅掩码占位；缺密时由用户输入。
// 事件载荷从不携带明文。
import { useEffect, useState, type ReactNode } from 'react'
import { BTN, BTN_PRIMARY } from '@/ui/tokens'
import { FIELD_CLS } from '@/ui/fields'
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

export type VaultOfferAcceptFields = {
  url: string
  username: string
  notes: string
  envKey?: string
  name?: string
  password?: string
}

export function VaultToolOfferModal({
  req,
  remaining = 0,
  onAccept,
  onReject,
}: {
  req: VaultOfferRequest
  remaining?: number
  onAccept: (fields: VaultOfferAcceptFields) => void
  onReject: () => void
}) {
  const [url, setUrl] = useState(req.url || '')
  const [username, setUsername] = useState(req.username || '')
  const [notes, setNotes] = useState(req.notes || '')
  const [envKey, setEnvKey] = useState(req.envKey || '')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    setUrl(req.url || '')
    setUsername(req.username || '')
    setNotes(req.notes || '')
    setEnvKey(req.envKey || '')
    setPassword('')
    setBusy(false)
  }, [req.id, req.url, req.username, req.notes, req.envKey, req.needsPassword])

  const canSave =
    url.trim().length > 0 &&
    !busy &&
    (!req.needsPassword || password.length > 0)

  const save = () => {
    if (!canSave) return
    setBusy(true)
    onAccept({
      url: url.trim(),
      username: username.trim(),
      notes: notes.trim(),
      envKey: envKey.trim() || undefined,
      name: req.name,
      password: req.needsPassword ? password : undefined,
    })
  }

  return (
    <div className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise">
      <div className="w-[400px] max-w-[92vw] bg-surface rounded-xl p-3.5 shadow-modal flex flex-col gap-2">
        <h3 className="m-0 text-[15px] font-bold flex items-center gap-2">
          <span className="w-[8px] h-[8px] rounded-[3px] bg-amber" />存入本机保险箱？
        </h3>
        <p className="m-0 text-[12px] text-muted leading-snug">
          {req.reason?.trim()
            ? req.reason
            : req.autoInject
              ? '确认后会注入本会话 Bash 环境，关闭会话后清除；后续发送会尽量用标记替换同一明文。'
              : '确认后只写入本机保险箱，不注入终端；后续发送会尽量用标记替换同一明文。'}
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
            autoFocus={!req.needsPassword}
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
          {req.needsPassword ? (
            <input
              className={`${FIELD} font-mono`}
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="在此输入密码"
              autoFocus
              onKeyDown={(e) => {
                if (isComposingKey(e)) return
                if (e.key === 'Enter') { e.preventDefault(); save() }
                if (e.key === 'Escape') { e.preventDefault(); onReject() }
              }}
            />
          ) : (
            <input
              className={`${FIELD} font-mono`}
              type="password"
              readOnly
              value="••••••••"
              tabIndex={-1}
              title="已从对话捕获，不会回显明文"
            />
          )}
        </FieldRow>

        <FieldRow label="环境变量">
          <input
            className={`${FIELD} font-mono`}
            value={envKey}
            onChange={(e) => setEnvKey(e.target.value)}
            placeholder="可选，如 SSH_PASSWORD"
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
