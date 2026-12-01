import { useCallback } from 'react'
import { answerVaultCollect, cancelVaultCollect, errText, type VaultCollectRequest } from '@/core/bridge'
import { useVaultQueue } from './use-vault-queue'

export interface VaultCollectAcceptFields {
  url: string
  username: string
  notes: string
  envKey: string
  password: string
}

export function useVaultCollect(onError?: (message: string) => void) {
  const { current, remaining, drop, restore } = useVaultQueue<VaultCollectRequest>(
    'vault:collect_request',
    'vault:collect_done',
  )

  const accept = useCallback((id: string, fields: VaultCollectAcceptFields) => {
    const req = current?.id === id ? current : null
    void answerVaultCollect({
      id,
      url: fields.url,
      username: fields.username,
      notes: fields.notes,
      envKey: fields.envKey,
      password: fields.password,
    })
      .then(() => drop(id))
      .catch((e) => {
        if (req) restore(req)
        onError?.(errText(e))
      })
  }, [current, drop, onError, restore])

  const reject = useCallback((id: string) => {
    const req = current?.id === id ? current : null
    void cancelVaultCollect(id)
      .then(() => drop(id))
      .catch((e) => {
        if (req) restore(req)
        onError?.(errText(e))
      })
  }, [current, drop, onError, restore])

  return { current, remaining, accept, reject }
}
