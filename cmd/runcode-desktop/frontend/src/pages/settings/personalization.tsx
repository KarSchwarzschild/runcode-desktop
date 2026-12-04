import { useEffect, useState } from 'react'
import {
  errText,
  getPersonalizationSettings,
  readPersonalizationContents,
  savePersonalizationContents,
  savePersonalizationSettings,
  type MemoryScope,
  type PersonalizationContents,
  type PersonalizationSettings,
} from '@/core/bridge'
import { InlineError } from '@/ui/feedback'
import { Section } from './section'
import {
  PERSONALIZATION_ROWS,
  type PersonalizationOptionValue,
  type PersonalizationRowKey,
  type PersonalizationRowSpec,
} from './personalization-options'
import { PersonalizationPicker } from './personalization-picker'
import { PersonalizationContentSection } from './personalization-content-section'

const DEFAULT_PERSONALIZATION_SETTINGS: PersonalizationSettings = {
  style: 'default',
  friendliness: 'default',
  enthusiasm: 'default',
  emoji: 'default',
  visualization: 'default',
  headingsLists: 'default',
}

const EMPTY_PERSONALIZATION_CONTENTS: PersonalizationContents = {
  global: [],
  workspace: [],
}

export function updatePersonalizationSettings(
  settings: PersonalizationSettings,
  key: PersonalizationRowKey,
  value: PersonalizationOptionValue,
): PersonalizationSettings {
  return { ...settings, [key]: value }
}

export async function persistPersonalizationSelection(
  settings: PersonalizationSettings,
  row: PersonalizationRowSpec,
  value: PersonalizationOptionValue,
  save: (next: PersonalizationSettings) => Promise<PersonalizationSettings> = savePersonalizationSettings,
): Promise<{
  settings: PersonalizationSettings
  error: { key: PersonalizationRowKey; message: string } | null
}> {
  try {
    return {
      settings: await save(updatePersonalizationSettings(settings, row.key, value)),
      error: null,
    }
  } catch (error) {
    return {
      settings,
      error: { key: row.key, message: errText(error) },
    }
  }
}

export function PersonalizationSection({ workspace }: { workspace: string }) {
  const [settings, setSettings] = useState(DEFAULT_PERSONALIZATION_SETTINGS)
  const [contents, setContents] = useState(EMPTY_PERSONALIZATION_CONTENTS)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [openRow, setOpenRow] = useState<PersonalizationRowKey | null>(null)
  const [savingRow, setSavingRow] = useState<PersonalizationRowKey | null>(null)
  const [pickerError, setPickerError] = useState<{ key: PersonalizationRowKey; message: string } | null>(null)
  const [contentBusy, setContentBusy] = useState(false)
  const [contentError, setContentError] = useState('')

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setLoadError('')
    setContents(EMPTY_PERSONALIZATION_CONTENTS)
    void Promise.all([getPersonalizationSettings(), readPersonalizationContents()])
      .then(([nextSettings, nextContents]) => {
        if (cancelled) return
        setSettings(nextSettings)
        setContents(nextContents)
      })
      .catch((error) => {
        if (!cancelled) setLoadError(errText(error))
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [workspace])

  async function selectSetting(row: PersonalizationRowSpec, value: PersonalizationOptionValue) {
    const previous = settings
    setSettings(updatePersonalizationSettings(previous, row.key, value))
    setSavingRow(row.key)
    setPickerError(null)
    try {
      const result = await persistPersonalizationSelection(previous, row, value)
      setSettings(result.settings)
      setPickerError(result.error)
    } finally {
      setSavingRow(null)
    }
  }

  async function persistContents(scope: MemoryScope, entries: string[]) {
    setContentBusy(true)
    setContentError('')
    try {
      setContents(await savePersonalizationContents(scope, entries))
    } catch (error) {
      setContentError(errText(error))
    } finally {
      setContentBusy(false)
    }
  }

  return (
    <Section title="个性化" hint="用于新对话">
      <div className="flex flex-col gap-4">
        <div className="text-[13px] font-semibold text-ink">回复风格</div>
        {loadError && <InlineError variant="text">{loadError}</InlineError>}
        <div className="divide-y divide-line2">
          {PERSONALIZATION_ROWS.map((row) => (
            <div key={row.key} className="flex items-start justify-between gap-4 py-3 first:pt-0 last:pb-0">
              <div className="min-w-0">
                <div className="text-[13px] text-ink">{row.label}</div>
                <div className="text-[12px] text-muted mt-0.5">{row.description}</div>
              </div>
              <PersonalizationPicker
                row={row}
                value={settings[row.key]}
                open={openRow === row.key}
                onOpenChange={(open) => setOpenRow(open ? row.key : null)}
                onSelect={(value) => void selectSetting(row, value)}
                disabled={loading || savingRow !== null}
                error={pickerError?.key === row.key ? pickerError.message : ''}
              />
            </div>
          ))}
        </div>
        <div className="text-[12px] text-faint">
          <span className="font-medium text-muted">新对话生效</span>
          {' '}回复风格更改会在新建对话时生效；当前对话不会被强制重建。
        </div>
        <div className="border-t border-line2 pt-4">
          <PersonalizationContentSection
            workspace={workspace}
            contents={contents}
            busy={loading || contentBusy}
            error={contentError}
            onPersist={persistContents}
          />
        </div>
      </div>
    </Section>
  )
}
