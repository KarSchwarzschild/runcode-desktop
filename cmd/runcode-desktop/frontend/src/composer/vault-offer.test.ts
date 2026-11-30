import { describe, expect, it } from 'vitest'
import { decideVaultOffer } from './vault-offer'

describe('decideVaultOffer', () => {
  it('skips when offerSave is false', () => {
    expect(decideVaultOffer(false, 'password=vault-test-marker-NOT-REAL')).toEqual({ action: 'send' })
  })

  it('skips when no hits', () => {
    expect(decideVaultOffer(true, '你好')).toEqual({ action: 'send' })
  })

  it('offers on hit', () => {
    const d = decideVaultOffer(true, 'password=vault-test-marker-NOT-REAL')
    expect(d.action).toBe('offer')
    if (d.action === 'offer') {
      expect(d.hits.length).toBe(1)
      expect(d.ambiguous).toBe(false)
    }
  })

  it('marks ambiguous for different values', () => {
    const d = decideVaultOffer(true, 'password=aaa111222333 api_key=bbb444555666')
    expect(d.action).toBe('offer')
    if (d.action === 'offer') expect(d.ambiguous).toBe(true)
  })
})
