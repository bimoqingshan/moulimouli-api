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
import {
  ArrowDownRight,
  ArrowUpRight,
  TrendingDown,
  TrendingUp,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Card } from '@/components/ui/card'
import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import type { RankingMover } from '../types'
import { ModelLink, VendorLink } from './entity-links'

type PulseSectionProps = {
  movers: RankingMover[]
  droppers: RankingMover[]
}

/**
 * Rank movement panel: gainers and losers calculated from the previous period.
 */
export function PulseSection(props: PulseSectionProps) {
  const { t } = useTranslation()

  return (
    <section className='grid min-w-0 grid-cols-1 gap-5 sm:gap-6 md:grid-cols-2'>
      <PulseCard
        title={t('Trending up')}
        description={t('Models climbing the leaderboard')}
        icon={
          <TrendingUp
            aria-hidden='true'
            className='size-5 text-emerald-700 dark:text-emerald-400'
          />
        }
      >
        {props.movers.length === 0 ? (
          <PulseEmpty label={t('No notable climbers right now')} />
        ) : (
          <ul className='divide-border/65 divide-y'>
            {props.movers.map((row) => (
              <MoverRow key={row.model_name} row={row} intent='up' />
            ))}
          </ul>
        )}
      </PulseCard>

      <PulseCard
        title={t('Trending down')}
        description={t('Models losing positions')}
        icon={
          <TrendingDown
            aria-hidden='true'
            className='size-5 text-rose-700 dark:text-rose-400'
          />
        }
      >
        {props.droppers.length === 0 ? (
          <PulseEmpty label={t('No notable drops right now')} />
        ) : (
          <ul className='divide-border/65 divide-y'>
            {props.droppers.map((row) => (
              <MoverRow key={row.model_name} row={row} intent='down' />
            ))}
          </ul>
        )}
      </PulseCard>
    </section>
  )
}

function PulseCard(props: {
  title: string
  description: string
  icon: React.ReactNode
  children: React.ReactNode
}) {
  return (
    <Card
      role='region'
      aria-label={props.title}
      data-card-hover='false'
      className='min-w-0 gap-0 rounded-3xl p-0 shadow-xs'
    >
      <header className='border-b p-4 sm:px-6 sm:py-5'>
        <h2 className='display-heading inline-flex items-center gap-2 text-xl'>
          {props.icon}
          {props.title}
        </h2>
        <p className='text-muted-foreground mt-1 text-sm'>
          {props.description}
        </p>
      </header>
      <div className='px-4 sm:px-6'>{props.children}</div>
    </Card>
  )
}

function PulseEmpty(props: { label: string }) {
  return (
    <div className='text-muted-foreground py-8 text-center text-sm'>
      {props.label}
    </div>
  )
}

function MoverRow(props: { row: RankingMover; intent: 'up' | 'down' }) {
  return (
    <li className='focus-within:bg-muted/45 hover:bg-muted/45 -mx-2 flex min-w-0 items-center gap-3 px-2 py-3 motion-safe:transition-colors'>
      {props.row.vendor_icon && (
        <span aria-hidden='true' className='shrink-0'>
          {getLobeIcon(props.row.vendor_icon, 20)}
        </span>
      )}
      <div className='min-w-0 flex-1'>
        <ModelLink
          modelName={props.row.model_name}
          className='text-foreground block w-fit text-sm font-semibold'
        >
          {props.row.model_name}
        </ModelLink>
        <p className='text-muted-foreground mt-0.5 text-xs'>
          #{props.row.current_rank} ·{' '}
          <VendorLink vendor={props.row.vendor}>{props.row.vendor}</VendorLink>
        </p>
      </div>
      <span
        className={cn(
          'inline-flex shrink-0 items-center gap-0.5 rounded-md px-2 py-1 text-xs font-semibold tabular-nums',
          props.intent === 'up'
            ? 'bg-emerald-500/10 text-emerald-800 dark:text-emerald-300'
            : 'bg-rose-500/10 text-rose-800 dark:text-rose-300'
        )}
      >
        {props.intent === 'up' ? (
          <ArrowUpRight className='size-3.5' aria-hidden='true' />
        ) : (
          <ArrowDownRight className='size-3.5' aria-hidden='true' />
        )}
        <span className='sr-only'>{props.row.rank_delta > 0 ? '+' : '−'}</span>
        {Math.abs(props.row.rank_delta)}
      </span>
    </li>
  )
}
