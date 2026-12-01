import { useCallback, useEffect, useState } from 'react'
import { answerVaultCollect, cancelVaultCollect, onEvent, type VaultCollectRequest } from '@/core/bridge'

export interface VaultCollectAcceptFields {
  url: string
  username: string
  notes: string
  envKey: string
  password: string
}

export function useVaultCollect() {
  const [queue, setQueue] = useState<VaultCollectRequest[]>([])

  useEffect(() => {
    const offReq = onEvent('vault:collect_request', (r) =>
      setQueue((q) => [...q.filter((x) => x.id !== r.id), r]),
    )
    const offDone = onEvent('vault:collect_done', (d) => setQueue((q) => q.filter((x) => x.id !== d.id)))
    return () => {
      offReq()
      offDone()
    }
  }, [])

  const drop = useCallback((id: string) => setQueue((q) => q.filter((x) => x.id !== id)), [])

  const accept = useCallback((id: string, fields: VaultCollectAcceptFields) => {
    drop(id)
    void answerVaultCollect({
      id,
      url: fields.url,
      username: fields.username,
      notes: fields.notes,
      envKey: fields.envKey,
      password: fields.password,
    }).catch(() => {})
  }, [drop])

  const reject = useCallback((id: string) => {
    drop(id)
    void cancelVaultCollect(id).catch(() => {})
  }, [drop])

  return { current: queue[0] ?? null, remaining: Math.max(0, queue.length - 1), accept, reject }
}
