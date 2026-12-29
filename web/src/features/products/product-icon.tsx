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
import { Cpu, Monitor, Sparkles } from 'lucide-react'

import agentArtwork from '@/assets/products/agent.webp'
import aigcArtwork from '@/assets/products/aigc.webp'
import { cn } from '@/lib/utils'

export function ProductIcon(props: { icon: string; className?: string }) {
  let Icon = Cpu
  if (props.icon === 'desktop') Icon = Monitor
  if (props.icon === 'aigc') Icon = Sparkles
  return (
    <Icon className={props.className} strokeWidth={1.75} aria-hidden='true' />
  )
}

export function ProductArtwork(props: {
  slug: string
  icon?: string
  className?: string
}) {
  let artwork: string | undefined
  if (props.slug === 'desktop') artwork = agentArtwork
  if (props.slug === 'aigc') artwork = aigcArtwork

  return (
    <span
      aria-hidden='true'
      className={cn(
        'bg-muted grid shrink-0 place-items-center overflow-hidden bg-cover bg-center dark:brightness-90',
        !artwork && 'orbis-dot-grid text-brand-accent-ink',
        props.className
      )}
      style={artwork ? { backgroundImage: `url(${artwork})` } : undefined}
    >
      {!artwork && (
        <ProductIcon icon={props.icon ?? 'gateway'} className='size-1/3' />
      )}
    </span>
  )
}
