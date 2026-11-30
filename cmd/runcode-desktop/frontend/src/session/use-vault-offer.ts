// 模型 offer_vault_save 触发的确认队列（与 askpass 同形）。
import { useCallback, useEffect, useState } from 'react'
import { answerVaultOffer, cancelVaultOffer, onEvent, type VaultOfferRequest } from '@/core/bridge'

export interface VaultOfferAcceptFields {
  url: string
  username: string
  notes: string
  name?: string
}

export interface VaultOfferController {
  current: VaultOfferRequest | null
  remaining: number
  accept: (id: string, fields: VaultOfferAcceptFields) => void
  reject: (id: string) => void
}

export function useVaultOffer(): VaultOfferController {
  const [queue, setQueue] = useState<VaultOfferRequest[]>([])

  useEffect(() => {
    const offReq = onEvent('vault:offer_request', (r) =>
      setQueue((q) => [...q.filter((x) => x.id !== r.id), r]),
    )
    const offDone = onEvent('vault:offer_done', (d) => setQueue((q) => q.filter((x) => x.id !== d.id)))
    return () => {
      offReq()
      offDone()
    }
  }, [])

  const drop = useCallback((id: string) => setQueue((q) => q.filter((x) => x.id !== id)), [])

  const accept = useCallback((id: string, fields: VaultOfferAcceptFields) => {
    drop(id)
    void answerVaultOffer({
      id,
      url: fields.url,
      username: fields.username,
      notes: fields.notes,
      name: fields.name,
    }).catch(() => {})
  }, [drop])

  const reject = useCallback((id: string) => {
    drop(id)
    void cancelVaultOffer(id).catch(() => {})
  }, [drop])

  return { current: queue[0] ?? null, remaining: Math.max(0, queue.length - 1), accept, reject }
}
