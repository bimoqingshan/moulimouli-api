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
import { Link } from '@tanstack/react-router'
import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  ArrowUpDown,
  Plus,
  CircleMinus,
  Sparkles,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { formatDateTimeObject } from '@/lib/time'
import { cn } from '@/lib/utils'

import type { CatalogChange, CatalogUpdates } from '../api'
import {
  catalogPriceMovements,
  isCatalogPriceUnset,
  type PriceMovement,
} from '../lib/catalog-price-change'
import { taskPriceLabel } from '../lib/task-price-display'
import { ModelDetailsIcon } from './model-details-icon'
import { ModelPriceCell } from './model-price-cell'

function PriceMovementBadge({ movement }: { movement: PriceMovement }) {
  const { t, i18n } = useTranslation()
  const { item, up, percent, tier, provider } = movement
  const Arrow = up ? ArrowUp : ArrowDown
  const sign = up ? '+' : '−'
  const source = provider === '' ? t('Default price') : provider
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const label =
    item?.labelKind === 'schema'
      ? taskPriceLabel(item.description, item.shortLabel, i18n.language)
      : item && t(item.shortLabel)
  return (
    <Badge
      variant='secondary'
      className={cn(
        'h-auto max-w-full flex-wrap gap-x-1 gap-y-0 rounded-lg px-2 py-1 text-xs font-semibold whitespace-normal',
        up
          ? 'border-rose-500/15 bg-rose-50 text-rose-700 dark:bg-rose-500/15 dark:text-rose-300'
          : 'border-emerald-500/15 bg-emerald-50 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300'
      )}
    >
      {label && (
        <span>{[source, tier, label].filter(Boolean).join(' · ')}</span>
      )}
      <Arrow aria-hidden strokeWidth={2.75} />
      <span>{up ? t('Price increase') : t('Price drop')}</span>
      {percent != null && Number.isFinite(percent) && (
        <span dir='ltr' className='tabular-nums'>
          {percent < 0.01 ? '<' : sign}
          {formatNumber(Math.max(0.01, percent), locale)}%
        </span>
      )}
    </Badge>
  )
}

export function CatalogChangeCard(props: {
  change: CatalogChange
  ratios: CatalogUpdates['group_ratio']
  onClose: () => void
}) {
  const { t } = useTranslation()
  const { before, after, published_at } = props.change
  const previous = before && { ...before, group_ratio: props.ratios }
  const current = after && { ...after, group_ratio: props.ratios }
  const movements =
    previous && current ? catalogPriceMovements(previous, current) : []
  const added =
    previous &&
    current &&
    isCatalogPriceUnset(previous) &&
    !isCatalogPriceUnset(current)
  const mixed = movements.some((change) => change.up !== movements[0].up)
  const badges = (
    <div className='flex min-w-0 flex-wrap items-start gap-1.5'>
      {movements.map((movement) => (
        <PriceMovementBadge key={movement.key} movement={movement} />
      ))}
    </div>
  )
  const model = after ?? before
  const name = model?.model_name
  const date = new Date(published_at * 1000)
  let label = (
    <Badge
      variant='secondary'
      className='bg-brand-accent/10 text-brand-accent-ink'
    >
      <Sparkles />
      {t('Listed')}
    </Badge>
  )
  if (!after) {
    label = (
      <Badge
        variant='secondary'
        className='text-muted-foreground bg-muted/80 rounded-full'
      >
        <CircleMinus aria-hidden className='text-rose-500 dark:text-rose-400' />
        {t('Delisted')}
      </Badge>
    )
  } else if (before) {
    if (added) {
      label = (
        <Badge
          variant='secondary'
          className='bg-sky-500/10 text-sky-700 dark:text-sky-300'
        >
          <Plus aria-hidden />
          {t('Pricing added')}
        </Badge>
      )
    } else if (isCatalogPriceUnset(after)) {
      label = <Badge variant='secondary'>{t('Unset price')}</Badge>
    } else if (mixed) {
      label = (
        <Badge
          variant='secondary'
          className='bg-brand-accent/10 text-brand-accent-ink'
        >
          <ArrowUpDown aria-hidden />
          {t('Mixed price changes')}
        </Badge>
      )
    } else if (movements.length) {
      label = badges
    } else {
      label = <Badge variant='secondary'>{t('Price change')}</Badge>
    }
  }
  return (
    <article
      aria-label={name}
      className={cn(
        'bg-card border-border/80 flex min-w-0 flex-col gap-3 rounded-2xl border p-3 wrap-anywhere motion-safe:animate-in motion-safe:fade-in motion-safe:duration-200 sm:p-3.5',
        after &&
          'hover:border-brand-accent/40 focus-within:border-brand-accent/50 hover:shadow-sm motion-safe:transition-[border-color,box-shadow]',
        !mixed &&
          movements.length > 0 &&
          (movements[0].up ? 'border-rose-500/25' : 'border-emerald-500/30')
      )}
    >
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <div className='grid min-w-0 flex-1 basis-44 grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2.5 gap-y-1 sm:gap-x-3 [&>[aria-hidden]]:row-span-2'>
          {model && <ModelDetailsIcon model={model} size='compact' />}
          <h3 className='col-start-2 text-sm font-semibold tracking-tight sm:text-[15px]'>
            {after ? (
              <Link
                className='hover:text-brand-accent-ink focus-visible:ring-ring rounded-sm underline-offset-4 focus-visible:ring-2 motion-safe:transition-colors'
                to='/pricing'
                search={{ model: after.model_name }}
                onClick={props.onClose}
              >
                {name}
              </Link>
            ) : (
              name
            )}
          </h3>
          <div className='text-muted-foreground col-start-2 row-start-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs'>
            {Number.isFinite(date.getTime()) && (
              <time className='tabular-nums' dateTime={date.toISOString()}>
                {formatDateTimeObject(date).slice(0, 16)}
              </time>
            )}
          </div>
        </div>
        {label}
      </div>
      {mixed && badges}
      {previous && current && !added ? (
        <div className='bg-muted/55 relative grid min-w-0 grid-cols-2 gap-x-8 rounded-xl p-3'>
          <div className='min-w-0'>
            <span className='text-muted-foreground mb-1.5 block text-xs font-medium'>
              {t('Previous price')}
            </span>
            <ModelPriceCell
              model={previous}
              comparison='previous'
              showExpression={false}
            />
          </div>
          <span
            aria-hidden
            className='bg-border absolute inset-y-3 left-1/2 grid w-px place-items-center'
          >
            <ArrowRight className='bg-card text-muted-foreground ring-border absolute size-5 rounded-full p-1 ring-1' />
          </span>
          <div className='min-w-0'>
            <span className='text-brand-accent-ink mb-1.5 block text-xs font-semibold'>
              {t('Updated price')}
            </span>
            <ModelPriceCell
              model={current}
              comparison='updated'
              showExpression={false}
            />
          </div>
        </div>
      ) : (
        current && (
          <div className='text-foreground min-w-0 px-3'>
            <ModelPriceCell compact model={current} showExpression={false} />
          </div>
        )
      )}
      {after && (
        <Link
          to='/pricing'
          search={{ search: after.model_name }}
          className={cn(
            buttonVariants({ variant: 'ghost', size: 'sm' }),
            'text-brand-accent-ink hover:bg-brand-accent-wash hover:text-brand-accent-ink group/link h-9 self-end rounded-xl'
          )}
          aria-label={t('View pricing for {{model}}', {
            model: after.model_name,
          })}
          onClick={props.onClose}
        >
          {t('View Pricing')}{' '}
          <ArrowRight
            aria-hidden='true'
            className='motion-safe:transition-transform motion-safe:group-hover/link:translate-x-0.5'
          />
        </Link>
      )}
    </article>
  )
}
