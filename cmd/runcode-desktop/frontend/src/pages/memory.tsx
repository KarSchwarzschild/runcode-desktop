// MemoryPage：项目指令（可编辑）+ 我的聊天偏好（用户确认库）+ 代理记忆（只读旧库）。
// 三块文案必须分开——新开关只管理「我的聊天偏好」，不统管引擎 Remember / memory.md。
import { useEffect, useState } from 'react'
import { BTN, BTN_PRIMARY, BTN_DANGER } from '@/ui/tokens'
import {
  errText, readMemory, readProjectContext, saveProjectContext,
  listChatPrefs, updateChatPref, deleteChatPref, setChatPrefsPersonalized,
  ChatPrefScopes,
  type MemoryInfo, type ProjectContextInfo, type ChatPrefEntry, type ChatPrefsView,
} from '@/core/bridge'
import { InlineError, Banner } from '@/ui/feedback'
import { PageShell, Placeholder, InsetRow } from '@/ui/layout'
import { Toggle } from '@/ui/toggle'
import { ConfirmDialog } from '@/ui/confirm-dialog'

export function MemoryPage() {
  const [ctx, setCtx] = useState<ProjectContextInfo | null>(null)
  const [content, setContent] = useState('')
  const [mem, setMem] = useState<MemoryInfo>({ user: [], project: [] })
  const [prefs, setPrefs] = useState<ChatPrefsView>({ personalizedEnabled: false, entries: [] })
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState('')
  const [pendingDelete, setPendingDelete] = useState<ChatPrefEntry | null>(null)

  async function reloadPrefs() {
    const p = await listChatPrefs()
    setPrefs({ personalizedEnabled: !!p?.personalizedEnabled, entries: p?.entries ?? [] })
  }

  useEffect(() => {
    void (async () => {
      try {
        const [c, m, p] = await Promise.all([readProjectContext(), readMemory(), listChatPrefs()])
        setCtx(c)
        setContent(c?.content ?? '')
        setMem({ user: m?.user ?? [], project: m?.project ?? [] })
        setPrefs({ personalizedEnabled: !!p?.personalizedEnabled, entries: p?.entries ?? [] })
      } catch (e) {
        setError(errText(e))
      } finally {
        setLoading(false)
      }
    })()
  }, [])

  async function save() {
    setSaving(true)
    setError('')
    try {
      await saveProjectContext(content)
      setCtx((c) => (c ? { ...c, content, exists: true } : c))
      setSaved(true)
      setTimeout(() => setSaved(false), 2000)
    } catch (e) {
      setError(errText(e))
    } finally {
      setSaving(false)
    }
  }

  async function togglePersonalized(next: boolean) {
    setError('')
    try {
      const p = await setChatPrefsPersonalized(next)
      setPrefs({ personalizedEnabled: !!p?.personalizedEnabled, entries: p?.entries ?? [] })
    } catch (e) {
      setError(errText(e))
    }
  }

  async function toggleEntry(entry: ChatPrefEntry, enabled: boolean) {
    setError('')
    try {
      await updateChatPref({ id: entry.id, revision: entry.revision, enabled })
      await reloadPrefs()
    } catch (e) {
      setError(errText(e))
    }
  }

  async function confirmDelete() {
    if (!pendingDelete) return
    const target = pendingDelete
    setPendingDelete(null)
    setError('')
    try {
      await deleteChatPref({ id: target.id, revision: target.revision })
      await reloadPrefs()
    } catch (e) {
      setError(errText(e))
    }
  }

  const hasWorkspace = !!ctx && ctx.path !== ''
  const dirty = !!ctx && content !== ctx.content
  const entries = prefs.entries ?? []
  const memSection = (title: string, note: string, raw: string[] | null | undefined) => {
    const items = raw ?? []
    return (
    <div>
      <div className="flex items-baseline gap-2 mb-1.5">
        <span className="text-[13px] font-semibold text-ink">{title}</span>
        <span className="text-[12px] text-faint">{items.length}</span>
        <span className="text-[12px] text-faint ml-auto">{note}</span>
      </div>
      {items.length === 0 ? (
        <div className="text-faint text-[13px] py-2">暂无</div>
      ) : (
        <ul className="flex flex-col gap-1.5 m-0 p-0 list-none">
          {items.map((e, i) => (
            <li key={i} className="text-[13px] text-ink bg-surface2 border border-line2 rounded-lg px-3 py-2 leading-relaxed break-words">{e}</li>
          ))}
        </ul>
      )}
    </div>
    )
  }

  return (
    <PageShell title="记忆与项目指令" hint="项目指令与「我的聊天偏好」由你管理；下方代理记忆仍由模型自动维护，互不替代。">

        {error && <InlineError>{error}</InlineError>}

        {loading ? (
          <Placeholder>加载中…</Placeholder>
        ) : (
          <>
            <section className="bg-surface border border-line2 rounded-card p-5 flex flex-col gap-3 shadow-xs">
              <div className="flex items-center gap-2">
                <span className="text-[14px] font-semibold text-ink">项目指令</span>
                {ctx && <span className="font-mono text-[12px] text-faint bg-surface2 border border-line2 rounded px-1.5 py-0.5">{ctx.name}{!ctx.exists ? ' · 新建' : ''}</span>}
                <div className="ml-auto flex items-center gap-2">
                  {saved && <span className="text-[12px] text-green">已保存</span>}
                  <button className={`${BTN} ${BTN_PRIMARY} px-3 py-1.5 text-[13px]`} disabled={!hasWorkspace || !dirty || saving} onClick={save}>{saving ? '保存中…' : '保存'}</button>
                </div>
              </div>
              {hasWorkspace ? (
                <textarea
                  className="font-mono text-[13px] leading-relaxed bg-surface2 text-ink border border-line2 rounded-field px-3 py-2.5 outline-none focus:border-primary focus:shadow-focus min-h-[240px] resize-y"
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                  placeholder="# 项目说明&#10;&#10;写下让 AI 遵守的项目约定、技术栈、协作原则……每次对话都会带上这些。"
                  spellCheck={false}
                />
              ) : (
                <div className="text-faint text-[13px] py-4 text-center">启动一个会话后可编辑项目指令。</div>
              )}
            </section>

            <section className="bg-surface border border-line2 rounded-card p-5 flex flex-col gap-4 shadow-xs">
              <div className="flex items-center gap-2">
                <span className="text-[14px] font-semibold text-ink">我的聊天偏好</span>
                <span className="text-[12px] text-faint">{entries.length}</span>
              </div>
              <Banner tone="neutral">
                仅保存你在对话里确认过的短句，存在本机用户目录。默认关闭「个性化使用」；关闭不删数据。删除或关闭后，请新建聊天以使偏好不再带入（旧聊天可能已含原文）。
              </Banner>
              <InsetRow>
                <div className="flex flex-col gap-0.5 pr-3">
                  <span className="text-[13px] text-ink">个性化使用</span>
                  <span className="text-[12px] text-faint">开启后，合格的本机主聊天才会装载下方启用中的偏好</span>
                </div>
                <Toggle on={prefs.personalizedEnabled} onChange={(v) => void togglePersonalized(v)} />
              </InsetRow>
              {entries.length === 0 ? (
                <div className="text-faint text-[13px] py-2">暂无。在已发送的本人消息上点「记为偏好」即可添加。</div>
              ) : (
                <ul className="flex flex-col gap-2 m-0 p-0 list-none">
                  {entries.map((e) => (
                    <li key={e.id} className="flex flex-col gap-2 bg-surface2 border border-line2 rounded-lg px-3 py-2.5">
                      <div className="text-[13px] text-ink leading-relaxed break-words">{e.text}</div>
                      <div className="flex items-center gap-2 text-[12px] text-faint">
                        <span>{e.scope === ChatPrefScopes.User ? '本机所有项目' : '仅当前项目'}</span>
                        {!e.enabled && <span className="text-amberink">已停用</span>}
                        <div className="ml-auto flex items-center gap-2">
                          <Toggle on={e.enabled} onChange={(v) => void toggleEntry(e, v)} />
                          <button type="button" className={`${BTN} ${BTN_DANGER} px-2.5 py-1 text-[12px]`} onClick={() => setPendingDelete(e)}>删除</button>
                        </div>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className="bg-surface border border-line2 rounded-card p-5 flex flex-col gap-4 shadow-xs">
              <div className="text-[14px] font-semibold text-ink">代理记忆</div>
              {memSection('用户记忆', '全局 · 跨项目', mem.user)}
              {memSection('项目记忆', '仅本工作区', mem.project)}
              <div className="text-[12px] text-faint">由模型通过记忆工具自动维护；与上方「我的聊天偏好」不是同一套数据，上方开关不会关闭这里。</div>
            </section>
          </>
        )}

        {pendingDelete && (
          <ConfirmDialog
            title="删除这条偏好？"
            confirmLabel="删除"
            message="删除后新聊天不再带入；不会改写已经发出的旧对话。"
            onCancel={() => setPendingDelete(null)}
            onConfirm={() => void confirmDelete()}
          />
        )}
    </PageShell>
  )
}
