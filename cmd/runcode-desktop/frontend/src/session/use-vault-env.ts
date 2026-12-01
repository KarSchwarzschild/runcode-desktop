import { useCallback, useEffect, useState } from 'react'
import { answerVaultEnv, cancelVaultEnv, onEvent, type VaultEnvRequest } from '@/core/bridge'

export function useVaultEnv() {
  const [queue, setQueue] = useState<VaultEnvRequest[]>([])

  useEffect(() => {
    const offReq = onEvent('vault:env_request', (r) =>
      setQueue((q) => [...q.filter((x) => x.id !== r.id), r]),
    )
    const offDone = onEvent('vault:env_done', (d) => setQueue((q) => q.filter((x) => x.id !== d.id)))
    return () => {
      offReq()
      offDone()
    }
  }, [])

  const drop = useCallback((id: string) => setQueue((q) => q.filter((x) => x.id !== id)), [])

  const accept = useCallback((id: string) => {
    drop(id)
    void answerVaultEnv(id).catch(() => {})
  }, [drop])

  const reject = useCallback((id: string) => {
    drop(id)
    void cancelVaultEnv(id).catch(() => {})
  }, [drop])

  return { current: queue[0] ?? null, remaining: Math.max(0, queue.length - 1), accept, reject }
}
