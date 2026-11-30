import { describe, expect, it } from 'vitest'
import { filterVaultEntries, vaultDisplayURL } from './vault-filter'
import type { VaultEntryView } from '@/core/bridge'

const sample: VaultEntryView[] = [
  { id: '1', name: 'DB_LOGIN', url: 'http://127.0.0.1:8765', username: 'admin', notes: '测试库', hasValue: true },
  { id: '2', name: 'API_TOKEN', url: 'https://api.example.com', notes: '上游', hasValue: true },
  { id: '3', name: 'TEST_LOGIN', url: 'TEST_LOGIN', hasValue: true },
]

describe('filterVaultEntries', () => {
  it('returns all when query empty', () => {
    expect(filterVaultEntries(sample, '  ')).toHaveLength(3)
  })

  it('filters by url', () => {
    expect(filterVaultEntries(sample, '8765').map((e) => e.id)).toEqual(['1'])
  })

  it('filters by username', () => {
    expect(filterVaultEntries(sample, 'admin').map((e) => e.id)).toEqual(['1'])
  })

  it('filters by notes', () => {
    expect(filterVaultEntries(sample, '上游').map((e) => e.id)).toEqual(['2'])
  })
})

describe('vaultDisplayURL', () => {
  it('prefers url', () => {
    expect(vaultDisplayURL(sample[0])).toBe('http://127.0.0.1:8765')
  })

  it('falls back to name when url empty', () => {
    expect(vaultDisplayURL({ id: 'x', name: 'ONLY_NAME', url: '', hasValue: true })).toBe('ONLY_NAME')
  })
})
