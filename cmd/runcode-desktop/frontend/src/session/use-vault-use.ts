import { useCallback } from 'react'
import { answerVaultUse, cancelVaultUse, errText, type VaultUseRequest } from '@/core/bridge'
import { useVaultQueue } from './use-vault-queue'

export function useVaultUse(onError?: (message: string) => void) {
  const { current, remaining, drop, restore } = useVaultQueue<VaultUseRequest>(
    'vault:use_request',
    'vault:use_done',
  )

  const accept = useCallback((id: string) => {
    const req = current?.id === id ? current : null
    void answerVaultUse(id)
      .then(() => drop(id))
      .catch((e) => {
        if (req) restore(req)
        onError?.(errText(e))
      })
  }, [current, drop, onError, restore])

  const reject = useCallback((id: string) => {
    const req = current?.id === id ? current : null
    void cancelVaultUse(id)
      .then(() => drop(id))
      .catch((e) => {
        if (req) restore(req)
        onError?.(errText(e))
      })
  }, [current, drop, onError, restore])

  return { current, remaining, accept, reject }
}
