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
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { PricingVendor } from '@/features/pricing/types'
import { useMediaQuery } from '@/hooks/use-media-query'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

const textProtocols = [
  { name: 'OpenAI Chat', icon: 'OpenAI' },
  { name: 'OpenAI Responses', icon: 'OpenAI' },
  { name: 'Anthropic Messages', icon: 'Anthropic' },
  { name: 'Google Gemini', icon: 'Gemini' },
]

const pixelsPerSecond = 36
const rowClassName = 'flex w-max items-center gap-(--provider-gap)'

export function ProviderStrip(props: { vendors: PricingVendor[] }) {
  const { t } = useTranslation()
  const viewport = useRef<HTMLDivElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const [loopWidth, setLoopWidth] = useState(0)
  const reducedMotion = useMediaQuery('(prefers-reduced-motion: reduce)')
  const hasVendors = props.vendors.length > 0
  const scrolling = hasVendors && loopWidth > 0 && !reducedMotion

  useEffect(() => {
    const container = viewport.current
    const row = list.current
    if (!container || !row) return
    const observer = new ResizeObserver(() => {
      const width = row.offsetWidth
      setLoopWidth(width > container.clientWidth ? width : 0)
    })
    observer.observe(container)
    observer.observe(row)
    return () => observer.disconnect()
  }, [])

  const logos = (hasVendors ? props.vendors : textProtocols).map((vendor) => (
    <li
      key={'id' in vendor ? vendor.id : vendor.name}
      className='group/provider text-foreground/75 hover:text-foreground flex shrink-0 items-center gap-2.5 text-base font-semibold tracking-tight motion-safe:transition-colors sm:text-xl'
    >
      {vendor.icon && (
        <span
          aria-hidden='true'
          className='grayscale group-hover/provider:grayscale-0 motion-safe:transition-[filter]'
        >
          {getLobeIcon(vendor.icon, 28)}
        </span>
      )}
      {vendor.name}
    </li>
  ))

  return (
    <div className='bg-card/65 border-y'>
      <div
        role='region'
        aria-label={
          hasVendors ? t('Connected providers') : t('Supported protocols')
        }
        className='mx-auto max-w-[1280px] px-5 sm:px-8'
      >
        <div
          ref={viewport}
          tabIndex={loopWidth ? 0 : undefined}
          className={cn(
            'hover-scrollbar focus-visible:ring-ring/60 flex min-h-20 items-center overflow-x-auto focus-visible:ring-2 focus-visible:ring-inset sm:min-h-23',
            scrolling && 'gateway-providers'
          )}
        >
          {/* Clip the looping copy to one row so native scrolling keeps its range. */}
          <div className='mx-auto shrink-0 overflow-clip'>
            <div
              className={cn(
                'relative w-max [--provider-gap:2.25rem] sm:[--provider-gap:3.5rem]',
                scrolling && 'gateway-provider-track pr-(--provider-gap)'
              )}
              style={
                scrolling
                  ? { animationDuration: `${loopWidth / pixelsPerSecond}s` }
                  : undefined
              }
            >
              <ul ref={list} className={rowClassName}>
                {logos}
              </ul>
              {scrolling && (
                <ul
                  aria-hidden='true'
                  className={cn(rowClassName, 'absolute top-0 left-full')}
                >
                  {logos}
                </ul>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
