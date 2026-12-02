// MemoryPage: project instructions (AGENT.md) + agent memory (user/project).
// Memory rows: compact view; pencil enters edit; lists show 3 rows then scroll.
import { useEffect, useRef, useState } from 'react'
import { BTN, BTN_PRIMARY } from '@/ui/tokens'
import { errText, MemoryScopes, readMemory, readProjectContext, saveMemory, saveProjectContext, type MemoryInfo, type MemoryScope, type ProjectContextInfo } from '@/core/bridge'
import { InlineError } from '@/ui/feedback'
import { Icon } from '@/ui/icons'
import { PageShell, Placeholder } from '@/ui/layout'
import { isComposingKey } from '@/ui/keys'

/** ~3 compact rows (row≈28px + gap) before the list scrolls. */
const MEMORY_LIST_MAX_H = 'max-h-[92px]'

export function MemoryPage() {
  const [ctx, setCtx] = useState<ProjectContextInfo | null>(null)
  const [content, setContent] = useState('')
  const [mem, setMem] = useState<MemoryInfo>({ user: [], project: [] })
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const [memBusy, setMemBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    void (async () => {
      try {
        const [c, m] = await Promise.all([readProjectContext(), readMemory()])
        setCtx(c)
        setContent(c?.content ?? '')
        setMem({ user: m?.user ?? [], project: m?.project ?? [] })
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

  async function persistScope(scope: MemoryScope, entries: string[]) {
    setMemBusy(true)
    setError('')
    try {
      const next = await saveMemory({ scope, entries })
      setMem({ user: next?.user ?? [], project: next?.project ?? [] })
    } catch (e) {
      setError(errText(e))
    } finally {
      setMemBusy(false)
    }
  }

  const hasWorkspace = !!ctx && ctx.path !== ''
  const dirty = !!ctx && content !== ctx.content

  return (
    <PageShell title="记忆与项目指令" hint="项目指令随每次对话注入给模型;记忆可在此编辑，模型也会通过记忆工具写入。">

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
              <div className="text-[14px] font-semibold text-ink">记忆</div>
              <MemorySection
                title="用户记忆"
                note="全局 · 跨项目"
                scope={MemoryScopes.User}
                entries={mem.user ?? []}
                busy={memBusy}
                onPersist={persistScope}
              />
              <MemorySection
                title="项目记忆"
                note="仅本工作区"
                scope={MemoryScopes.Project}
                entries={mem.project ?? []}
                busy={memBusy || !hasWorkspace}
                onPersist={persistScope}
              />
              <div className="text-[12px] text-faint">记忆由模型通过记忆工具维护；也可在此编辑或删除。超过 3 条时在列表内滚动查看。</div>
            </section>
          </>
        )}
    </PageShell>
  )
}

function MemorySection({
  title, note, scope, entries, busy, onPersist,
}: {
  title: string
  note: string
  scope: MemoryScope
  entries: string[]
  busy: boolean
  onPersist: (scope: MemoryScope, entries: string[]) => Promise<void>
}) {
  return (
    <div>
      <div className="flex items-baseline gap-2 mb-1.5">
        <span className="text-[13px] font-semibold text-ink">{title}</span>
        <span className="text-[12px] text-faint">{entries.length}</span>
        <span className="text-[12px] text-faint ml-auto">{note}</span>
      </div>
      {entries.length === 0 ? (
        <div className="text-faint text-[13px] py-2">暂无</div>
      ) : (
        <ul
          className={`flex flex-col gap-1 m-0 p-0 list-none overflow-y-auto overscroll-y-contain outline-none focus:outline-none ${MEMORY_LIST_MAX_H}`}
          tabIndex={-1}
        >
          {entries.map((text, index) => (
            <MemoryRow
              key={`${scope}-${index}-${text.slice(0, 24)}`}
              text={text}
              disabled={busy}
              onCommit={(next) => {
                const copy = entries.slice()
                const trimmed = next.trim()
                if (!trimmed) {
                  copy.splice(index, 1)
                } else {
                  copy[index] = trimmed
                }
                void onPersist(scope, copy)
              }}
              onDelete={() => {
                const copy = entries.slice()
                copy.splice(index, 1)
                void onPersist(scope, copy)
              }}
            />
          ))}
        </ul>
      )}
    </div>
  )
}

function MemoryRow({
  text, disabled, onCommit, onDelete,
}: {
  text: string
  disabled: boolean
  onCommit: (next: string) => void
  onDelete: () => void
}) {
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(text)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!editing) setDraft(text)
  }, [text, editing])

  useEffect(() => {
    if (editing) inputRef.current?.focus()
  }, [editing])

  function finishEdit(save: boolean) {
    if (!editing) return
    setEditing(false)
    if (!save) {
      setDraft(text)
      return
    }
    if (draft.trim() !== text.trim()) onCommit(draft)
    else setDraft(text)
  }

  return (
    <li className="flex items-center gap-0.5 text-[13px] text-ink bg-surface2 border border-line2 rounded-md pl-2.5 pr-0.5 py-0.5 leading-snug min-h-[28px]">
      {editing ? (
        <input
          ref={inputRef}
          className="flex-1 min-w-0 bg-transparent border-0 outline-none shadow-none ring-0 focus:outline-none focus:ring-0 text-[13px] text-ink leading-snug py-0.5"
          value={draft}
          disabled={disabled}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={() => finishEdit(true)}
          onKeyDown={(e) => {
            if (isComposingKey(e)) return
            if (e.key === 'Enter') {
              e.preventDefault()
              finishEdit(true)
            } else if (e.key === 'Escape') {
              e.preventDefault()
              finishEdit(false)
            }
          }}
        />
      ) : (
        <div className="flex-1 min-w-0 truncate py-0.5" title={text}>{text}</div>
      )}
      <button
        type="button"
        className="flex-none text-faint hover:text-ink p-1 rounded-md disabled:opacity-40 outline-none focus:outline-none"
        title={editing ? '完成编辑' : '编辑这条记忆'}
        disabled={disabled}
        onMouseDown={(e) => {
          // Keep focus handoff from blur-saving before toggle.
          if (editing) e.preventDefault()
        }}
        onClick={() => {
          if (editing) finishEdit(true)
          else setEditing(true)
        }}
      >
        <Icon name="pencil" size={13} />
        <span className="sr-only">编辑</span>
      </button>
      <button
        type="button"
        className="flex-none text-faint hover:text-red p-1 rounded-md disabled:opacity-40 outline-none focus:outline-none"
        title="删除这条记忆"
        disabled={disabled}
        onClick={onDelete}
      >
        <Icon name="trash" size={13} />
        <span className="sr-only">删除</span>
      </button>
    </li>
  )
}
