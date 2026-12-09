// Tabs (Radix): arrow keys move between tabs, Tab moves into the panel.
// `value` is controlled so a page can keep the tab in its URL.
import { Tabs as RTabs } from 'radix-ui'
import type { ReactNode } from 'react'
import { cn } from './cn'

export type TabItem = { value: string; label: ReactNode; content: ReactNode }

export function Tabs({ label, items, value, onValueChange, className, compact = false }: { label: string; items: readonly TabItem[]; value: string; onValueChange: (value: string) => void; className?: string; compact?: boolean }) {
  return (
    <RTabs.Root value={value} onValueChange={onValueChange} className={className}>
      <RTabs.List aria-label={label} className="-mx-1 flex gap-1 overflow-x-auto border-b border-line px-1">
        {items.map((item) => (
          <RTabs.Trigger
            key={item.value}
            value={item.value}
            className={cn(
              '-mb-px inline-flex shrink-0 items-center gap-1.5 border-b-2 border-transparent font-medium whitespace-nowrap text-stone-500 hover:text-stone-800 data-[state=active]:border-accent data-[state=active]:text-stone-900 [&_svg]:size-4',
              compact ? 'h-10 px-2 text-xs md:h-9' : 'h-11 px-3 text-sm md:h-10'
            )}
          >
            {item.label}
          </RTabs.Trigger>
        ))}
      </RTabs.List>
      {items.map((item) => (
        <RTabs.Content key={item.value} value={item.value} className={cn('focus-visible:outline-offset-4', compact ? 'pt-3' : 'pt-5')}>
          {item.content}
        </RTabs.Content>
      ))}
    </RTabs.Root>
  )
}
