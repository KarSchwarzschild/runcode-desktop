import { describe, expect, it } from 'vitest'
import {
  detectSecrets,
  hasAmbiguousSecretValues,
  redactSecrets,
} from './detect-secrets'

describe('detectSecrets', () => {
  it('hits assignment password= with value', () => {
    const text = '登录用 password=vault-test-marker-NOT-REAL 即可'
    const hits = detectSecrets(text)
    expect(hits).toHaveLength(1)
    expect(hits[0].kind).toBe('assignment')
    expect(hits[0].value).toBe('vault-test-marker-NOT-REAL')
    expect(hits[0].suggestedName).toBe('PASSWORD')
    expect(text.slice(hits[0].start, hits[0].end)).toBe(hits[0].value)
  })

  it('hits quoted api_key and Chinese context', () => {
    const text = '请用这个密钥连接：api_key: "sk_live_abcdef0123456789"'
    const hits = detectSecrets(text)
    expect(hits.some((h) => h.value === 'sk_live_abcdef0123456789')).toBe(true)
  })

  it('hits sk- prefix tokens', () => {
    const text = 'key is sk-abcdefghijklmnopqrstuvwxyz'
    const hits = detectSecrets(text)
    expect(hits).toHaveLength(1)
    expect(hits[0].kind).toBe('prefix')
    expect(hits[0].suggestedName).toBe('API_KEY')
  })

  it('hits AKIA access key ids', () => {
    const text = 'AKIAIOSFODNN7EXAMPLE'
    const hits = detectSecrets(text)
    expect(hits).toHaveLength(1)
    expect(hits[0].suggestedName).toBe('AWS_ACCESS_KEY_ID')
  })

  it('hits private key PEM blocks', () => {
    const pem = `-----BEGIN RSA PRIVATE KEY-----
MIIEowIBAAKCAQEA0Z3VS5JJcds3xfn/ygWyF6PZGFw
-----END RSA PRIVATE KEY-----`
    const hits = detectSecrets(`请保管\n${pem}\n谢谢`)
    expect(hits).toHaveLength(1)
    expect(hits[0].kind).toBe('private_key')
    expect(hits[0].value).toContain('BEGIN RSA PRIVATE KEY')
  })

  it('detects the same value twice (duplicate spans)', () => {
    const secret = 'vault-test-marker-NOT-REAL'
    const text = `password=${secret} 以及 token=${secret}`
    const hits = detectSecrets(text)
    expect(hits.length).toBeGreaterThanOrEqual(2)
    expect(hasAmbiguousSecretValues(hits)).toBe(false)
  })

  it('flags ambiguous when values differ', () => {
    const text = 'password=aaa111222333 然后 api_key=bbb444555666'
    const hits = detectSecrets(text)
    expect(hits.length).toBeGreaterThanOrEqual(2)
    expect(hasAmbiguousSecretValues(hits)).toBe(true)
  })

  it('does not hit bare token word', () => {
    expect(detectSecrets('请给我一个 token 再继续')).toEqual([])
  })

  it('does not hit existing vault markers', () => {
    expect(detectSecrets('已处理 【本机凭据：DB_LOGIN】 请用它登录')).toEqual([])
  })

  it('does not hit $VAR or %VAR% references', () => {
    expect(detectSecrets('password=$DB_PASSWORD')).toEqual([])
    expect(detectSecrets('password=%DB_PASSWORD%')).toEqual([])
  })

  it('does not hit masked values', () => {
    expect(detectSecrets('password=********')).toEqual([])
  })

  it('does not hit ordinary paths', () => {
    expect(detectSecrets('password=C:\\Users\\me\\pasted\\file.txt')).toEqual([])
    expect(detectSecrets('secret=./relative/path.env')).toEqual([])
  })

  it('does not hit short sk- noise', () => {
    expect(detectSecrets('see sk-short')).toEqual([])
  })
})

describe('redactSecrets', () => {
  it('replaces every hit with the same value (not bare undiagnosed copies)', () => {
    const secret = 'vault-test-marker-NOT-REAL'
    const text = `password=${secret} 以及 token=${secret}`
    const hits = detectSecrets(text)
    expect(hits.length).toBeGreaterThanOrEqual(2)
    const out = redactSecrets(text, hits, 'DB_LOGIN', secret)
    expect(out).toContain('【本机凭据：DB_LOGIN】')
    expect(out).not.toContain(secret)
    expect(out.match(/【本机凭据：DB_LOGIN】/g)?.length).toBe(hits.filter((h) => h.value === secret).length)
  })
})
