import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { VaultCollectModal } from './vault-collect-modal'

function render(autoInject: boolean) {
  return renderToStaticMarkup(
    <VaultCollectModal
      req={{
        id: 'req-1',
        sessionId: 's-1',
        url: 'https://db.test/',
        autoInject,
      }}
      onAccept={() => {}}
      onReject={() => {}}
    />,
  ).replace(/<[^>]+>/g, '')
}

describe('VaultCollectModal', () => {
  it('says the credential will be injected when auto-inject is on', () => {
    const visible = render(true)
    expect(visible).toContain('会注入本会话 Bash 环境')
    expect(visible).not.toContain('只保存在本机保险箱')
  })

  it('says the credential will only be stored when auto-inject is off', () => {
    const visible = render(false)
    expect(visible).toContain('只写入本机保险箱')
    expect(visible).not.toContain('会注入本会话 Bash 环境')
  })
})
