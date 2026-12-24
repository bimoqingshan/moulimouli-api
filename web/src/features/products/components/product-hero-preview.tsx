/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { ReactNode } from 'react'

import { Badge } from '@/components/ui/badge'

export interface ProductHeroPreviewProps {
  icon: ReactNode
  title: string
  statusLabel: string
  sectionLabel: string
  sectionIcon: ReactNode
  items: readonly string[]
  footerLabel: string
}

export function ProductHeroPreview(props: ProductHeroPreviewProps) {
  return (
    <div
      aria-hidden='true'
      className='from-muted/70 via-muted/20 to-primary/10 relative flex min-h-64 items-center justify-center overflow-hidden bg-gradient-to-br p-6 sm:p-10'
    >
      <div className='border-border bg-background/95 w-full max-w-md overflow-hidden rounded-2xl border shadow-2xl'>
        <div className='border-border flex items-center gap-2 border-b px-4 py-3'>
          <div className='bg-primary text-primary-foreground flex size-7 items-center justify-center rounded-lg'>
            {props.icon}
          </div>
          <span className='text-sm font-semibold'>{props.title}</span>
          <Badge variant='secondary' className='ml-auto'>
            {props.statusLabel}
          </Badge>
        </div>
        <div className='grid grid-cols-[7rem_1fr] gap-3 p-4'>
          <div className='bg-muted/70 space-y-2 rounded-xl p-3'>
            <div className='bg-primary/20 h-2 w-full rounded-full' />
            <div className='bg-muted-foreground/15 h-2 w-4/5 rounded-full' />
            <div className='bg-muted-foreground/15 h-2 w-3/4 rounded-full' />
          </div>
          <div className='space-y-3'>
            <div className='flex items-center justify-between'>
              <span className='text-muted-foreground text-xs'>
                {props.sectionLabel}
              </span>
              {props.sectionIcon}
            </div>
            <div className='grid grid-cols-2 gap-2'>
              {props.items.map((item) => (
                <div
                  key={item}
                  className='border-border flex items-center gap-2 rounded-lg border px-2.5 py-2'
                >
                  <span className='bg-primary/15 size-2 rounded-full' />
                  <span className='truncate text-xs font-medium'>{item}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
        <div className='border-border bg-muted/30 flex items-center gap-2 border-t px-4 py-3'>
          <span className='bg-primary size-2 rounded-full' />
          <span className='text-muted-foreground text-xs'>
            {props.footerLabel}
          </span>
        </div>
      </div>
    </div>
  )
}
