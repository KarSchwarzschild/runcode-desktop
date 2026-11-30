// 密码保险箱详情：URL + 用户名 + 密码 + 备注；无站点图标；布局紧凑。
import { useEffect, useState } from 'react'
import { BTN, BTN_DANGER, BTN_PRIMARY } from '@/ui/tokens'
import { FIELD_CLS } from '@/ui/fields'
import { InlineError } from '@/ui/feedback'
import { Icon } from '@/ui/icons'
import { errText, peekVaultSecret, type VaultEntryView } from '@/core/bridge'

export type VaultEntryDraft = {
  id: string
  url: string
  username: string
  notes: string
  value: string
}

export function emptyVaultDraft(): VaultEntryDraft {
  return { id: '', url: '', username: '', notes: '', value: '' }
}

export function draftFromEntry(e: VaultEntryView): VaultEntryDraft {
  return {
    id: e.id,
    url: (e.url || e.name || '').trim(),
    username: e.username ?? '',
    notes: e.notes ?? '',
    value: '',
  }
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
  const [peek, setPeek] = useState('')
  const [peekErr, setPeekErr] = useState('')
  const [showPlain, setShowPlain] = useState(false)

  useEffect(() => {
    setPeek('')
    setPeekErr('')
    setShowPlain(false)
  }, [draft.id, editing])

  const canSave =
    draft.url.trim().length > 0 &&
    (isNew ? draft.value.length > 0 : true) &&
    !busy

  const passwordDisplay = editing
    ? draft.value
    : showPlain
      ? peek
      : draft.id
        ? '••••••••'
        : ''

  const startPeek = async () => {
    if (!draft.id || editing) {
      setShowPlain(true)
      return
    }
    setPeekErr('')
    try {
      const r = await peekVaultSecret({ id: draft.id })
      setPeek(r?.value ?? '')
      setShowPlain(true)
    } catch (e) {
      setPeekErr(errText(e))
    }
  }

  const endPeek = () => {
    setShowPlain(false)
    setPeek('')
  }

  return (
    <div
      className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise"
      onClick={onClose}
    >
      <div
        className="w-[440px] max-w-[92vw] bg-surface rounded-2xl p-5 shadow-modal flex flex-col gap-3"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="min-w-0">
          <div className="text-[12px] text-muted mb-1">网站或服务器</div>
          {editing || isNew ? (
            <input
              className={FIELD_CLS}
              placeholder="https://example.com 或 host:port"
              value={draft.url}
              onChange={(e) => onChange({ ...draft, url: e.target.value })}
              autoFocus={isNew}
            />
          ) : (
            <div className="text-[15px] font-medium text-ink break-all leading-snug">{draft.url || '—'}</div>
          )}
        </div>

        <label className="block min-w-0">
          <span className="text-[12px] text-muted">用户名</span>
          <input
            className={`${FIELD_CLS} mt-1`}
            disabled={!editing && !isNew}
            value={draft.username}
            onChange={(e) => onChange({ ...draft, username: e.target.value })}
            placeholder="可选"
          />
        </label>

        <label className="block min-w-0">
          <span className="text-[12px] text-muted">密码</span>
          <div className="relative mt-1">
            <input
              className={`${FIELD_CLS} pr-10`}
              type={editing || isNew ? (showPlain ? 'text' : 'password') : showPlain ? 'text' : 'password'}
              autoComplete="new-password"
              disabled={!editing && !isNew}
              value={editing || isNew ? draft.value : passwordDisplay}
              onChange={(e) => onChange({ ...draft, value: e.target.value })}
              placeholder={isNew ? '必填' : editing ? '留空则保留原密码' : ''}
              readOnly={!editing && !isNew}
            />
            <button
              type="button"
              className="absolute right-2 top-1/2 -translate-y-1/2 text-[12px] text-muted hover:text-ink px-1"
              title="按住查看"
              onMouseDown={() => void startPeek()}
              onMouseUp={endPeek}
              onMouseLeave={endPeek}
              onTouchStart={(e) => {
                e.preventDefault()
                void startPeek()
              }}
              onTouchEnd={endPeek}
            >
              <Icon name="eye" size={14} />
            </button>
          </div>
          {peekErr && <InlineError variant="text">{peekErr}</InlineError>}
        </label>

        <label className="block min-w-0">
          <span className="text-[12px] text-muted">备注</span>
          <textarea
            className={`${FIELD_CLS} mt-1 min-h-[72px] resize-y`}
            disabled={!editing && !isNew}
            value={draft.notes}
            onChange={(e) => onChange({ ...draft, notes: e.target.value })}
            placeholder="未添加任何备注"
          />
        </label>

        <div className="flex items-center justify-between gap-2 pt-1">
          <div className="flex items-center gap-2">
            {!isNew && !editing && (
              <button type="button" className={`${BTN} px-4`} disabled={busy} onClick={onBeginEdit}>
                修改
              </button>
            )}
            {!isNew && onDelete && (
              <button type="button" className={`${BTN} ${BTN_DANGER} px-4`} disabled={busy} onClick={() => void onDelete()}>
                删除
              </button>
            )}
          </div>
          <div className="flex items-center gap-2">
            {(editing || isNew) && (
              <button
                type="button"
                className={`${BTN} ${BTN_PRIMARY} px-5`}
                disabled={!canSave}
                onClick={() => void onSave()}
              >
                {busy ? '保存中…' : isNew ? '保存' : '保存修改'}
              </button>
            )}
            <button
              type="button"
              className={`${BTN} ${!editing && !isNew ? BTN_PRIMARY : ''} px-5`}
              disabled={busy}
              onClick={() => {
                if (editing && !isNew) {
                  void onSave()
                  return
                }
                onClose()
              }}
            >
              完成
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
