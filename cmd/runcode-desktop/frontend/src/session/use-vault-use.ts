import { useCallback, useEffect, useState } from 'react'
import { answerVaultUse, cancelVaultUse, onEvent, type VaultUseRequest } from '@/core/bridge'

export function useVaultUse() {
  const [queue, setQueue] = useState<VaultUseRequest[]>([])

  useEffect(() => {
    const offReq = onEvent('vault:use_request', (r) =>
      setQueue((q) => [...q.filter((x) => x.id !== r.id), r]),
    )
    const offDone = onEvent('vault:use_done', (d) => setQueue((q) => q.filter((x) => x.id !== d.id)))
    return () => { offReq(); offDone() }
  }, [])

  const drop = useCallback((id: string) => setQueue((q) => q.filter((x) => x.id !== id)), [])

  const accept = useCallback((id: string) => {
    drop(id)
    void answerVaultUse(id).catch(() => {})
  }, [drop])

  const reject = useCallback((id: string) => {
    drop(id)
    void cancelVaultUse(id).catch(() => {})
  }, [drop])

  return { current: queue[0] ?? null, remaining: Math.max(0, queue.length - 1), accept, reject }
}
