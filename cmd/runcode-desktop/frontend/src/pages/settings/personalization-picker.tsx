import { Icon } from '@/ui/icons'
import { InlineError } from '@/ui/feedback'
import { Popover } from '@/ui/popover'
import type {
  PersonalizationOptionValue,
  PersonalizationRowSpec,
} from './personalization-options'

export function PersonalizationPicker({
  row,
  value,
  open,
  onOpenChange,
  onSelect,
  disabled = false,
  error = '',
}: {
  row: PersonalizationRowSpec
  value: PersonalizationOptionValue
  open: boolean
  onOpenChange: (open: boolean) => void
  onSelect: (value: PersonalizationOptionValue) => void
  disabled?: boolean
  error?: string
}) {
  const current = row.options.find((option) => option.value === value) ?? row.options[0]

  return (
    <div className="relative flex-none min-w-[152px]">
      <button
        type="button"
        className="w-full inline-flex items-center justify-between gap-2 border border-line2 bg-surface2 text-ink rounded-field px-3 py-2 text-[13px] outline-none hover:border-primary focus:border-primary focus:shadow-focus disabled:opacity-60 disabled:cursor-default"
        aria-haspopup="listbox"
        aria-expanded={open}
        disabled={disabled}
        onClick={() => onOpenChange(!open)}
      >
        <span className="truncate">{current.label}</span>
        <Icon name="chevron-down" size={14} className="flex-none text-faint" />
      </button>
      <Popover
        open={open}
        onClose={() => onOpenChange(false)}
        placement={row.menuPlacement}
        variant="menu"
        className="min-w-[220px] text-[13px] text-ink"
      >
        <div role="listbox" aria-label={`${row.label}选项`}>
          {row.options.map((option) => {
            const selected = option.value === value
            return (
              <button
                key={option.value}
                type="button"
                role="option"
                aria-selected={selected}
                className="w-full text-left px-3.5 py-2 hover:bg-surface2"
                onClick={() => {
                  onSelect(option.value)
                  onOpenChange(false)
                }}
              >
                <span className="flex items-center justify-between gap-3">
                  <span className={selected ? 'font-medium text-ink' : 'text-ink'}>{option.label}</span>
                  {selected && <span className="text-primaryink" aria-hidden>✓</span>}
                </span>
                <span className="block text-[12px] text-faint mt-0.5">{option.description}</span>
              </button>
            )
          })}
        </div>
      </Popover>
      {error && <InlineError variant="text" className="mt-1.5">{error}</InlineError>}
    </div>
  )
}
