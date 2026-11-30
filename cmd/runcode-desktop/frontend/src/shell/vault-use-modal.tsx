// use_vault_clipboard 确认：仅展示凭据名，不展示明文。
import { BTN, BTN_PRIMARY } from '@/ui/tokens'
import type { VaultUseRequest } from '@/core/bridge'

export function VaultUseModal({
  req,
  remaining = 0,
  onAccept,
  onReject,
}: {
  req: VaultUseRequest
  remaining?: number
  onAccept: () => void
  onReject: () => void
}) {
  return (
    <div className="fixed inset-0 bg-[rgba(30,33,50,0.32)] backdrop-blur-[2px] flex items-center justify-center z-30 anim-rise">
      <div className="w-[480px] max-w-[92vw] bg-surface rounded-2xl p-[22px] shadow-modal">
        <h3 className="m-0 mb-3.5 text-[16px] font-bold flex items-center gap-2.5">
          <span className="w-[9px] h-[9px] rounded-[3px] bg-primary" />复制到剪贴板？
        </h3>
        <p className="m-0 mb-3 text-[13px] text-ink">
          模型请求将本机保险箱中的凭据 <strong className="font-mono">{req.name}</strong>
          {req.label ? `（${req.label}）` : ''} 复制到系统剪贴板，供你自行粘贴。
          明文不会交给模型，也不会注入终端。
        </p>
        {remaining > 0 && (
          <p className="m-0 mb-3 text-[12px] text-muted">还有 {remaining} 个待确认</p>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <button type="button" className={`${BTN} px-4`} onClick={onReject}>拒绝</button>
          <button type="button" className={`${BTN} ${BTN_PRIMARY} px-5`} onClick={onAccept}>复制到剪贴板</button>
        </div>
      </div>
    </div>
  )
}
