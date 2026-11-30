// 发送前密钥启发式检测（纯函数）。
//
// 区间基于用户输入原文，先检测再拼附件；匹配有歧义时上层应返回编辑，
// 不自动发送残留的值。本模块不扫描附件/图片内容。

export type SecretHitKind = 'assignment' | 'prefix' | 'private_key'

export type SecretHit = {
  kind: SecretHitKind
  /** 半开区间 [start, end)，相对 input 原文。 */
  start: number
  end: number
  /** 命中的明文值（供存保险箱与脱敏替换；勿写入 toast）。 */
  value: string
  /** 建议的环境变量名。 */
  suggestedName: string
}

const MARKER_RE = /【本机凭据：[A-Za-z_][A-Za-z0-9_]*】/g

/** 赋值型：password= / api_key: / token= 等后的引号或非空白值。 */
const ASSIGNMENT_RE =
  /(?:^|[^A-Za-z0-9_])((?:password|passwd|pwd|passphrase|api[_-]?key|access[_-]?key|secret[_-]?key|secret|token|auth[_-]?token))\s*([:=])\s*(?:"([^"\n]+)"|'([^'\n]+)'|([^\s"'，。；;,\n]+))/gi

/** OpenAI 风格 sk-…（足够长才算）。 */
const SK_RE = /\bsk-[A-Za-z0-9_-]{16,}\b/g

/** AWS Access Key ID。 */
const AKIA_RE = /\bAKIA[0-9A-Z]{16}\b/g

/** PEM 私钥块。 */
const PEM_RE = /-----BEGIN[^\n]*PRIVATE KEY-----[\s\S]*?-----END[^\n]*PRIVATE KEY-----/g

function overlapsProtected(start: number, end: number, ranges: Array<{ start: number; end: number }>): boolean {
  return ranges.some((r) => start < r.end && end > r.start)
}

function collectMarkers(input: string): Array<{ start: number; end: number }> {
  const out: Array<{ start: number; end: number }> = []
  MARKER_RE.lastIndex = 0
  let m: RegExpExecArray | null
  while ((m = MARKER_RE.exec(input)) !== null) {
    out.push({ start: m.index, end: m.index + m[0].length })
  }
  return out
}

function looksMasked(value: string): boolean {
  const v = value.trim()
  if (!v) return true
  if (/^\*+$/.test(v)) return true
  if (/^x+$/i.test(v)) return true
  if (/^•+$/.test(v)) return true
  return false
}

function looksVarRef(value: string): boolean {
  const v = value.trim()
  return /^\$\{?[A-Za-z_][A-Za-z0-9_]*\}?$/.test(v) || /^%[A-Za-z_][A-Za-z0-9_]*%$/.test(v)
}

function looksPath(value: string): boolean {
  const v = value.trim()
  if (/^[A-Za-z]:[\\/]/.test(v)) return true
  if (v.startsWith('/') || v.startsWith('./') || v.startsWith('../')) return true
  if (v.includes('pasted/') || v.includes('\\pasted\\')) return true
  return false
}

function suggestedFromKey(key: string): string {
  const k = key.toLowerCase().replace(/-/g, '_')
  if (k.includes('password') || k === 'passwd' || k === 'pwd' || k === 'passphrase') return 'PASSWORD'
  if (k.includes('api') && k.includes('key')) return 'API_KEY'
  if (k.includes('access') && k.includes('key')) return 'ACCESS_KEY'
  if (k.includes('secret')) return 'SECRET'
  if (k.includes('token')) return 'TOKEN'
  return 'SECRET'
}

function pushHit(
  hits: SecretHit[],
  protectedRanges: Array<{ start: number; end: number }>,
  hit: SecretHit,
): void {
  if (hit.end <= hit.start) return
  if (overlapsProtected(hit.start, hit.end, protectedRanges)) return
  if (looksMasked(hit.value) || looksVarRef(hit.value) || looksPath(hit.value)) return
  // 已有完全相同区间则跳过
  if (hits.some((h) => h.start === hit.start && h.end === hit.end)) return
  hits.push(hit)
}

/**
 * 检测用户输入原文中的疑似密钥。
 * 返回按 start 排序的命中列表；空数组表示无命中。
 */
export function detectSecrets(input: string): SecretHit[] {
  if (!input) return []
  const protectedRanges = collectMarkers(input)
  const hits: SecretHit[] = []

  ASSIGNMENT_RE.lastIndex = 0
  let m: RegExpExecArray | null
  while ((m = ASSIGNMENT_RE.exec(input)) !== null) {
    const key = m[1]
    const value = m[3] ?? m[4] ?? m[5] ?? ''
    if (!value) continue
    // 值在整段匹配中的偏移：找到 value 在 m[0] 内的位置
    const full = m[0]
    const valueOffsetInFull = full.lastIndexOf(value)
    if (valueOffsetInFull < 0) continue
    const start = m.index + valueOffsetInFull
    const end = start + value.length
    pushHit(hits, protectedRanges, {
      kind: 'assignment',
      start,
      end,
      value,
      suggestedName: suggestedFromKey(key),
    })
  }

  for (const re of [SK_RE, AKIA_RE]) {
    re.lastIndex = 0
    while ((m = re.exec(input)) !== null) {
      const value = m[0]
      pushHit(hits, protectedRanges, {
        kind: 'prefix',
        start: m.index,
        end: m.index + value.length,
        value,
        suggestedName: value.startsWith('AKIA') ? 'AWS_ACCESS_KEY_ID' : 'API_KEY',
      })
    }
  }

  PEM_RE.lastIndex = 0
  while ((m = PEM_RE.exec(input)) !== null) {
    const value = m[0]
    pushHit(hits, protectedRanges, {
      kind: 'private_key',
      start: m.index,
      end: m.index + value.length,
      value,
      suggestedName: 'PRIVATE_KEY',
    })
  }

  hits.sort((a, b) => a.start - b.start || a.end - b.end)
  return hits
}

/** 是否存在多个不同明文值（S4：歧义时只允许回编辑或发原文）。 */
export function hasAmbiguousSecretValues(hits: SecretHit[]): boolean {
  if (hits.length <= 1) return false
  const first = hits[0].value
  return hits.some((h) => h.value !== first)
}

/**
 * 将所有与 primaryValue 相同的命中替换为标记；用于「保存并脱敏发送」。
 * 从后往前替换，避免偏移错乱。
 */
export function redactSecrets(
  input: string,
  hits: SecretHit[],
  name: string,
  primaryValue: string,
): string {
  const marker = `【本机凭据：${name}】`
  const targets = hits.filter((h) => h.value === primaryValue).slice().sort((a, b) => b.start - a.start)
  let out = input
  for (const h of targets) {
    out = out.slice(0, h.start) + marker + out.slice(h.end)
  }
  return out
}
