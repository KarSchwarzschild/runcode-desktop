import type { VaultEntryView } from '@/core/bridge'

/** 按名称/备注本地过滤（大小写不敏感）。 */
export function filterVaultEntries(entries: VaultEntryView[], query: string): VaultEntryView[] {
  const q = query.trim().toLowerCase()
  if (!q) return entries
  return entries.filter((e) => {
    const name = (e.name ?? '').toLowerCase()
    const label = (e.label ?? '').toLowerCase()
    return name.includes(q) || label.includes(q)
  })
}
