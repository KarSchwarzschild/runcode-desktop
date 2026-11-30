// 密码保险箱：本机加密凭据管理。保存 ≠ 注入工具 / 代登录。
// 主路径：offer_vault_save 提议保存；use_vault_clipboard 复制到剪贴板（唯一用密）。
// 「提示保存」仅为发送前可选辅助。
// 视觉对齐智开设置页 Section + 自定义模型列表/虚线表单 + Toggle 行，不做 Chrome 仿制。
import { useCallback, useEffect, useMemo, useState } from 'react'
import { BTN, BTN_DANGER, BTN_PRIMARY } from '@/ui/tokens'
import { FIELD_CLS } from '@/ui/fields'
import { Toggle } from '@/ui/toggle'
import { Banner, InlineError } from '@/ui/feedback'
import {
  deleteAllVaultEntries,
  deleteVaultEntry,
  errText,
  getVaultSettings,
  listVaultEntries,
  saveVaultEntry,
  setVaultOfferSave,
  type VaultEntryView,
  type VaultSettingsView,
} from '@/core/bridge'
import { Section } from './section'
import { filterVaultEntries } from './vault-filter'

type Tab = 'passwords' | 'settings'

type Draft = {
  id: string
  name: string
  label: string
  value: string
}

const emptyDraft = (): Draft => ({ id: '', name: '', label: '', value: '' })

function draftFromEntry(e: VaultEntryView): Draft {
  return { id: e.id, name: e.name, label: e.label ?? '', value: '' }
}

export function VaultSection() {
  const [tab, setTab] = useState<Tab>('passwords')
  const [entries, setEntries] = useState<VaultEntryView[]>([])
  const [settings, setSettings] = useState<VaultSettingsView | null>(null)
  const [query, setQuery] = useState('')
  const [draft, setDraft] = useState<Draft>(emptyDraft)
  const [editing, setEditing] = useState(false)
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')
  const [error, setError] = useState('')

  const refresh = useCallback(async () => {
    const [list, s] = await Promise.all([listVaultEntries(), getVaultSettings()])
    setEntries(list?.entries ?? [])
    setSettings(s)
  }, [])

  useEffect(() => {
    refresh().catch((e) => setError(errText(e)))
  }, [refresh])

  const visible = useMemo(() => filterVaultEntries(entries, query), [entries, query])

  const resetForm = () => {
    setDraft(emptyDraft())
    setEditing(false)
    setError('')
  }

  const beginEdit = (e: VaultEntryView) => {
    setDraft(draftFromEntry(e))
    setEditing(true)
    setError('')
    setMsg('')
  }

  const beginAdd = () => {
    setDraft(emptyDraft())
    setEditing(true)
    setError('')
    setMsg('')
  }

  const save = async () => {
    setBusy(true)
    setError('')
    setMsg('')
    try {
      const list = await saveVaultEntry({
        id: draft.id || undefined,
        name: draft.name.trim(),
        label: draft.label,
        value: draft.value || undefined,
      })
      setEntries(list?.entries ?? [])
      resetForm()
      setMsg(draft.id ? '已更新' : '已添加')
      setTimeout(() => setMsg(''), 2000)
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const removeOne = async (e: VaultEntryView) => {
    if (!window.confirm(`确定删除凭据「${e.name}」？此操作不可恢复。`)) return
    setBusy(true)
    setError('')
    try {
      const list = await deleteVaultEntry({ id: e.id })
      setEntries(list?.entries ?? [])
      if (draft.id === e.id) resetForm()
    } catch (err) {
      setError(errText(err))
    } finally {
      setBusy(false)
    }
  }

  const removeAll = async () => {
    if (!window.confirm('确定删除保险箱中的全部凭据？此操作不可恢复。')) return
    setBusy(true)
    setError('')
    try {
      const list = await deleteAllVaultEntries()
      setEntries(list?.entries ?? [])
      resetForm()
      setMsg('已清空')
      setTimeout(() => setMsg(''), 2000)
    } catch (err) {
      setError(errText(err))
    } finally {
      setBusy(false)
    }
  }

  const toggleOffer = async (next: boolean) => {
    setBusy(true)
    setError('')
    try {
      setSettings(await setVaultOfferSave({ offerSave: next }))
    } catch (e) {
      setError(errText(e))
    } finally {
      setBusy(false)
    }
  }

  const canSave =
    draft.name.trim().length > 0 &&
    (draft.id ? true : draft.value.length > 0) &&
    !busy

  return (
    <Section title="密码保险箱" hint="本机加密 · 不注入工具">
      <p className="text-[12px] text-muted -mt-1.5">
        凭据仅加密保存在本机。当前版本保存后<strong>不会</strong>自动注入终端或授权模型代你登录；请勿将「已保存」理解为「工具已持有可用密码」。
      </p>

      <div className="flex gap-2">
        <button
          type="button"
          className={`${BTN} px-4 py-1.5 text-[13px] ${tab === 'passwords' ? BTN_PRIMARY : ''}`}
          onClick={() => setTab('passwords')}
        >
          密码
        </button>
        <button
          type="button"
          className={`${BTN} px-4 py-1.5 text-[13px] ${tab === 'settings' ? BTN_PRIMARY : ''}`}
          onClick={() => setTab('settings')}
        >
          设置
        </button>
      </div>

      {tab === 'passwords' && (
        <>
          <input
            className={FIELD_CLS}
            placeholder="搜索名称或备注"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />

          {visible.length > 0 ? (
            <div className="flex flex-col gap-1.5">
              {visible.map((e) => (
                <div
                  key={e.id}
                  className={`flex items-center justify-between rounded-field border bg-surface2 px-3 py-2 text-[13px] ${
                    draft.id === e.id ? 'border-primary' : 'border-line2'
                  }`}
                >
                  <span className="min-w-0 truncate">
                    <span className="font-mono text-[12px]">{e.name}</span>
                    {e.label ? <span className="text-muted"> · {e.label}</span> : null}
                    {e.updatedAt ? (
                      <span className="block text-[11px] text-faint truncate">{e.updatedAt}</span>
                    ) : null}
                  </span>
                  <span className="flex items-center gap-2 flex-none ml-2">
                    <button type="button" className="text-muted hover:text-primaryink" disabled={busy} onClick={() => beginEdit(e)}>
                      编辑
                    </button>
                    <button type="button" className="text-muted hover:text-red" disabled={busy} onClick={() => void removeOne(e)}>
                      删除
                    </button>
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <p className="text-[12px] text-muted">
              {entries.length === 0
                ? '尚无保存的凭据。可点下方添加，或在对话发送疑似密钥时按提示存入。'
                : '没有匹配的条目。'}
            </p>
          )}

          {!editing && (
            <button type="button" className={`${BTN} px-5`} onClick={beginAdd} disabled={busy}>
              添加凭据
            </button>
          )}

          {editing && (
            <div className="flex flex-col gap-2 rounded-btn border border-dashed border-line2 p-3">
              <div className="flex items-center justify-between">
                <span className="text-[12px] font-medium text-ink">{draft.id ? `编辑：${draft.name || draft.id}` : '添加凭据'}</span>
                <button type="button" className="text-[12px] text-muted hover:text-ink" onClick={resetForm}>
                  取消
                </button>
              </div>
              <input
                className={FIELD_CLS}
                placeholder="名称（环境变量标识符，如 DB_LOGIN）"
                value={draft.name}
                onChange={(e) => setDraft((d) => ({ ...d, name: e.target.value }))}
              />
              <input
                className={FIELD_CLS}
                placeholder="备注（仅本机可见）"
                value={draft.label}
                onChange={(e) => setDraft((d) => ({ ...d, label: e.target.value }))}
              />
              <input
                className={FIELD_CLS}
                type="password"
                autoComplete="new-password"
                placeholder={draft.id ? '密码/密钥（留空则保留原值）' : '密码/密钥（必填）'}
                value={draft.value}
                onChange={(e) => setDraft((d) => ({ ...d, value: e.target.value }))}
              />
              <div className="flex items-center gap-2">
                <button type="button" className={`${BTN} ${BTN_PRIMARY} px-5`} disabled={!canSave} onClick={() => void save()}>
                  {busy ? '保存中…' : draft.id ? '保存修改' : '添加'}
                </button>
                <button type="button" className={BTN} onClick={resetForm}>
                  取消
                </button>
              </div>
            </div>
          )}
        </>
      )}

      {tab === 'settings' && (
        <>
          {settings && !settings.secretStorage.ok && (
            <Banner tone="warning" title="本机无法安全保存凭据">
              {settings.secretStorage.reason}
              {settings.secretStorage.fix && (
                <span className="block mt-1.5">
                  解决办法：<code className="font-mono text-[12px] break-all">{settings.secretStorage.fix}</code>
                </span>
              )}
            </Banner>
          )}
          <label className="flex items-center justify-between gap-3 cursor-pointer">
            <span className="min-w-0">
              <span className="text-[13px]">发送前提示保存（可选）</span>
              <span className="block text-[12px] text-muted mt-0.5">
                默认关闭。开启后，发送前用启发式再提醒一次。主路径是模型识别后调用「提议存入保险箱」；关闭不影响该工具，也不影响本页手动添加。
              </span>
            </span>
            <Toggle
              on={settings?.offerSave ?? false}
              onChange={(v) => void toggleOffer(v)}
              disabled={busy || !settings}
            />
          </label>
          <div className="flex items-center justify-between gap-3">
            <span className="min-w-0">
              <span className="text-[13px]">删除全部凭据</span>
              <span className="block text-[12px] text-muted mt-0.5">清空保险箱中的全部条目，不可恢复。</span>
            </span>
            <button type="button" className={`${BTN} ${BTN_DANGER} px-4 flex-none`} disabled={busy || entries.length === 0} onClick={() => void removeAll()}>
              删除全部
            </button>
          </div>
        </>
      )}

      {error && <InlineError variant="text">{error}</InlineError>}
      {msg && <div className="text-[12px] text-muted -mt-1">{msg}</div>}
    </Section>
  )
}
