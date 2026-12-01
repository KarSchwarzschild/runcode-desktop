// 密码保险箱详情：URL + 用户名 + 密码 + 备注；无站点图标；标签列固定宽，输入框左缘对齐。
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { BTN, BTN_DANGER, BTN_PRIMARY } from '@/ui/tokens'
import { FIELD_CLS } from '@/ui/fields'
import { InlineError } from '@/ui/feedback'
import { Icon } from '@/ui/icons'
import { errText, peekVaultSecret, type VaultEntryView } from '@/core/bridge'
import { createHoldRevealController } from './vault-peek'

export type VaultEntryDraft = {
  id: string
  url: string
  username: string
  notes: string
  envKey: string
  value: string
}

export function emptyVaultDraft(): VaultEntryDraft {
  return { id: '', url: '', username: '', notes: '', envKey: '', value: '' }
}

export function draftFromEntry(e: VaultEntryView): VaultEntryDraft {
  return {
    id: e.id,
    url: (e.url || e.name || '').trim(),
    username: e.username ?? '',
    notes: e.notes ?? '',
    envKey: e.envKey ?? '',
    value: '',
  }
}

const FIELD = `${FIELD_CLS} w-full box-border`
/** 最长标签「网站或服务器」定宽，保证右侧输入框左缘齐平。 */
const LABEL_W = 'w-[84px] flex-none text-[12px] text-muted leading-none pt-2.5'

function FieldRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-start gap-2 min-w-0">
      <div className={LABEL_W}>{label}</div>
      <div className="flex-1 min-w-0">{children}</div>
    </div>
  )
}

export function VaultEntryModal({
  draft,
  editing,
  busy,
  onChange,
  onBeginEdit,
  onSave,
  onDelete,
  onClose,
}: {
  draft: VaultEntryDraft
  editing: boolean
  busy: boolean
  onChange: (d: VaultEntryDraft) => void
  onBeginEdit: () => void
  onSave: () => void | Promise<void>
  onDelete?: () => void | Promise<void>
  onClose: () => void
}) {
  const isNew = !draft.id
  const writable = editing || isNew
  const [peek, setPeek] = useState('')
  const [peekErr, setPeekErr] = useState('')
  const [showPlain, setShowPlain] = useState(false)
  const hold = useRef(createHoldRevealController()).current

  useEffect(() => {
    hold.end()
    setPeek('')
    setPeekErr('')
    setShowPlain(false)
  }, [draft.id, editing, hold])

  useEffect(() => {
    const hide = () => {
      hold.end()
      setShowPlain(false)
      setPeek('')
    }
    window.addEventListener('blur', hide)
    return () => window.removeEventListener('blur', hide)
  }, [hold])

  const canSave =
    draft.url.trim().length > 0 &&
    (isNew ? draft.value.length > 0 : true) &&
    !busy

  const passwordDisplay = writable
    ? draft.value
    : showPlain
      ? peek
      : draft.id
        ? '••••••••'
        : ''

  const startPeek = async () => {
    const token = hold.begin()
    if (!draft.id || writable) {
      setShowPlain(true)
      return
    }
    setPeekErr('')
    try {
      const r = await peekVaultSecret({ id: draft.id })
      if (hold.canApply(token)) {
        setPeek(r?.value ?? '')
        setShowPlain(true)
      }
    } catch (e) {
      if (hold.canApply(token)) {
        setPeekErr(errText(e))
      }
    }
  }

  const endPeek = () => {
    hold.end()
    setShowPlain(false)
    setPeek('')
  }

  return (
    <div
      className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise"
      onClick={onClose}
    >
      <div
        className="w-[400px] max-w-[92vw] bg-surface rounded-xl p-3.5 shadow-modal flex flex-col gap-2"
        onClick={(e) => e.stopPropagation()}
      >
        <FieldRow label="网站或服务器">
          {writable ? (
            <input
              className={FIELD}
              placeholder="https://example.com 或 host:port"
              value={draft.url}
              onChange={(e) => onChange({ ...draft, url: e.target.value })}
              autoFocus={isNew}
            />
          ) : (
            <div className={`${FIELD} break-all leading-snug`}>{draft.url || '—'}</div>
          )}
        </FieldRow>

        <FieldRow label="用户名">
          <input
            className={FIELD}
            disabled={!writable}
            value={draft.username}
            onChange={(e) => onChange({ ...draft, username: e.target.value })}
            placeholder="可选"
          />
        </FieldRow>

        <FieldRow label="密码">
          <div className="relative min-w-0">
            <input
              className={`${FIELD} pr-9`}
              type={showPlain ? 'text' : 'password'}
              autoComplete="new-password"
              disabled={!writable}
              value={passwordDisplay}
              onChange={(e) => onChange({ ...draft, value: e.target.value })}
              placeholder={isNew ? '必填' : editing ? '留空则保留原密码' : ''}
              readOnly={!writable}
            />
            <button
              type="button"
              className="absolute right-1.5 top-1/2 -translate-y-1/2 text-muted hover:text-ink p-1"
              title="按住查看"
              onPointerDown={(e) => {
                e.preventDefault()
                void startPeek()
              }}
              onPointerUp={endPeek}
              onPointerCancel={endPeek}
              onPointerLeave={endPeek}
            >
              <Icon name="eye" size={14} />
            </button>
          </div>
          {peekErr && <div className="mt-1"><InlineError variant="text">{peekErr}</InlineError></div>}
        </FieldRow>

        <FieldRow label="环境变量">
          <input
            className={FIELD}
            disabled={!writable}
            value={draft.envKey}
            onChange={(e) => onChange({ ...draft, envKey: e.target.value })}
            placeholder="可选，默认 VAULT_<名称>"
          />
        </FieldRow>

        <FieldRow label="备注">
          <textarea
            className={`${FIELD} min-h-[52px] max-h-[120px] resize-y py-2`}
            disabled={!writable}
            value={draft.notes}
            onChange={(e) => onChange({ ...draft, notes: e.target.value })}
            placeholder="未添加任何备注"
            rows={2}
          />
        </FieldRow>

        <div className="flex items-center justify-between gap-2 pt-0.5">
          <div className="flex items-center gap-1.5">
            {!isNew && !editing && (
              <button type="button" className={`${BTN} px-3 py-1.5 text-[12px]`} disabled={busy} onClick={onBeginEdit}>
                修改
              </button>
            )}
            {!isNew && onDelete && (
              <button type="button" className={`${BTN} ${BTN_DANGER} px-3 py-1.5 text-[12px]`} disabled={busy} onClick={() => void onDelete()}>
                删除
              </button>
            )}
          </div>
          <div className="flex items-center gap-1.5">
            {writable && (
              <button
                type="button"
                className={`${BTN} ${BTN_PRIMARY} px-4 py-1.5 text-[12px]`}
                disabled={!canSave}
                onClick={() => void onSave()}
              >
                {busy ? '保存中…' : '保存'}
              </button>
            )}
            <button
              type="button"
              className={`${BTN} ${!writable ? BTN_PRIMARY : ''} px-4 py-1.5 text-[12px]`}
              disabled={busy}
              onClick={onClose}
            >
              完成
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
