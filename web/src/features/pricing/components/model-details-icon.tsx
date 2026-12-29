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
import { IconBadge } from '@/components/ui/icon-badge'
import { getLobeIcon } from '@/lib/lobe-icon'
import { resolveModelProvider } from '@/lib/model-provider'
import { cn } from '@/lib/utils'

import type { PricingModel } from '../types'

const sizes = {
  compact: { frame: 'size-9 rounded-xl', mark: 'size-6', pixels: 24 },
  card: { frame: 'size-12 rounded-[14px]', mark: 'size-8', pixels: 32 },
  detail: {
    frame: 'size-12 rounded-2xl sm:size-14',
    mark: 'size-7 sm:size-8',
    pixels: 32,
  },
}

export function ModelDetailsIcon(props: {
  model: PricingModel
  name?: string
  size?: keyof typeof sizes
}) {
  const name = props.name ?? props.model.model_name ?? ''
  const icon =
    props.model.icon ||
    props.model.vendor_icon ||
    resolveModelProvider(name)?.icon
  const size = sizes[props.size ?? 'card']

  return (
    <IconBadge
      className={cn(
        'border-border/80 overflow-hidden border text-base font-semibold shadow-xs',
        icon
          ? 'bg-white text-zinc-900'
          : 'bg-brand-accent-wash text-brand-accent-ink',
        size.frame
      )}
    >
      {icon ? (
        <span
          className={cn(
            'grid place-items-center [&>img]:size-full [&>img]:object-contain [&>svg]:size-full!',
            size.mark
          )}
        >
          {getLobeIcon(icon, size.pixels)}
        </span>
      ) : (
        name.charAt(0).toUpperCase() || '?'
      )}
    </IconBadge>
  )
}
