import { detectSecrets, hasAmbiguousSecretValues, type SecretHit } from './detect-secrets'

export type VaultOfferDecision =
  | { action: 'send' }
  | { action: 'offer'; hits: SecretHit[]; ambiguous: boolean }

/** 是否应在发送前弹出保险箱提示。 */
export function decideVaultOffer(offerSave: boolean, input: string): VaultOfferDecision {
  if (!offerSave) return { action: 'send' }
  const hits = detectSecrets(input)
  if (hits.length === 0) return { action: 'send' }
  return { action: 'offer', hits, ambiguous: hasAmbiguousSecretValues(hits) }
}
