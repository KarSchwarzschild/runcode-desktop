import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { VaultToolOfferModal } from './vault-tool-offer-modal'

function render(autoInject: boolean) {
  return renderToStaticMarkup(
    <VaultToolOfferModal
      req={{
        id: 'req-1',
        sessionId: 's-1',
        name: 'DB_LOGIN',
        url: 'https://db.test/',
        secret: 'secret',
        autoInject,
      }}
      onAccept={() => {}}
      onReject={() => {}}
    />,
  ).replace(/<[^>]+>/g, '')
}

describe('VaultToolOfferModal', () => {
  it('says the credential will be injected when auto-inject is on', () => {
    const visible = render(true)
    expect(visible).toContain('会注入本会话 Bash 环境')
    expect(visible).not.toContain('不会注入终端')
  })

  it('says the credential will only be stored when auto-inject is off', () => {
    const visible = render(false)
    expect(visible).toContain('只写入本机保险箱')
    expect(visible).not.toContain('会注入本会话 Bash 环境')
  })
})
