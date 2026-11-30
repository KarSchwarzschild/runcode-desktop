import { describe, expect, it } from 'vitest'
import { filterVaultEntries } from './vault-filter'
import type { VaultEntryView } from '@/core/bridge'

const sample: VaultEntryView[] = [
  { id: '1', name: 'DB_LOGIN', label: '测试库', hasValue: true },
  { id: '2', name: 'API_TOKEN', label: '上游', hasValue: true },
]

describe('filterVaultEntries', () => {
  it('returns all when query empty', () => {
    expect(filterVaultEntries(sample, '  ')).toHaveLength(2)
  })

  it('filters by name case-insensitively', () => {
    expect(filterVaultEntries(sample, 'db_').map((e) => e.id)).toEqual(['1'])
  })

  it('filters by label', () => {
    expect(filterVaultEntries(sample, '上游').map((e) => e.id)).toEqual(['2'])
  })
})
