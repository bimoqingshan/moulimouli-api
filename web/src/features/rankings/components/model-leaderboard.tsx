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
import { useTranslation } from 'react-i18next'

import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { formatTokens } from '../lib/format'
import type { ModelRanking } from '../types'
import { ModelLink, VendorLink } from './entity-links'
import { GrowthText } from './growth-text'

type ModelLeaderboardProps = {
  rows: ModelRanking[]
  /** Density variant. `compact` is used inside per-category sections; the
   * default fits the larger overall "Top Models" section. */
  variant?: 'default' | 'compact'
  /** Optional cap (rows beyond this are dropped). */
  limit?: number
}

export function ModelLeaderboard(props: ModelLeaderboardProps) {
  const { t } = useTranslation()
  const rows = props.limit ? props.rows.slice(0, props.limit) : props.rows
  const compact = props.variant === 'compact'
  if (!rows.length) return null
  return (
    <ol className='grid min-w-0 grid-cols-1 gap-x-8 md:grid-cols-2'>
      {rows.map((row) => (
        <li
          key={row.model_name}
          value={row.rank}
          className={cn(
            'border-border/65 focus-within:bg-muted/45 hover:bg-muted/45 -mx-2 flex min-w-0 items-center gap-2.5 border-t px-2 py-3 sm:gap-3 motion-safe:transition-colors',
            compact && 'py-2'
          )}
        >
          <span
            className={cn(
              'grid size-7 shrink-0 place-items-center rounded-lg text-xs font-semibold tabular-nums',
              row.rank === 1
                ? 'bg-brand-accent-wash text-brand-accent-ink ring-brand-accent/25 ring-1 ring-inset'
                : 'bg-muted text-muted-foreground'
            )}
          >
            {row.rank}
          </span>
          {row.vendor_icon && (
            <span aria-hidden='true' className='hidden shrink-0 sm:block'>
              {getLobeIcon(row.vendor_icon, compact ? 18 : 22)}
            </span>
          )}
          <div className='min-w-0 flex-1 space-y-0.5'>
            <ModelLink
              modelName={row.model_name}
              className={cn(
                'text-foreground block w-fit text-sm font-semibold',
                compact && 'text-xs'
              )}
            />
            <VendorLink
              vendor={row.vendor}
              className='text-muted-foreground block w-fit text-xs'
            />
          </div>
          <div className='shrink-0 text-right'>
            <div
              className={cn(
                'text-foreground text-sm font-semibold tabular-nums',
                compact && 'text-xs'
              )}
            >
              {formatTokens(row.total_tokens)}{' '}
              <span
                className={cn(
                  'text-muted-foreground text-xs font-normal',
                  compact ? 'sr-only' : 'max-sm:sr-only'
                )}
              >
                {t('tokens')}
              </span>
            </div>
            <GrowthText value={row.growth_pct} className='text-xs' />
          </div>
        </li>
      ))}
    </ol>
  )
}
