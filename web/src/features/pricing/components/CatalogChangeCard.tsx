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
  ArrowDownRight,
  ArrowRight,
  ArrowUpRight,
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
import { getDisplayGroupRatio } from '../lib/model-helpers'
import { CachedPriceCell } from './cached-price-cell'
import { ModelPriceCell } from './model-price-cell'

export function CatalogChangeCard(props: {
  change: CatalogChange
  ratios: CatalogUpdates['group_ratio']
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const { before, after, published_at } = props.change
  const name = after?.model_name ?? before?.model_name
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
  if (!after) label = <Badge variant='destructive'>{t('Delisted')}</Badge>
  else if (before) {
    label = <Badge variant='secondary'>{t('Price change')}</Badge>
  }
  let delta = null
  let reduced = false
  if (
    before &&
    after &&
    before.model_name === after.model_name &&
    !before.price_unset &&
    !after.price_unset &&
    before.quota_type === 1 &&
    after.quota_type === 1 &&
    !before.billing_expr &&
    !after.billing_expr &&
    !before.billing_plugin_variants?.length &&
    !after.billing_plugin_variants?.length &&
    before.model_price &&
    after.model_price != null &&
    after.model_price >= 0
  ) {
    const oldPrice =
      before.model_price *
      getDisplayGroupRatio({ ...before, group_ratio: props.ratios })
    const newPrice =
      after.model_price *
      getDisplayGroupRatio({ ...after, group_ratio: props.ratios })
    if (
      Number.isFinite(oldPrice) &&
      Number.isFinite(newPrice) &&
      oldPrice > 0 &&
      newPrice >= 0 &&
      oldPrice !== newPrice
    ) {
      const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
      const increase = newPrice > oldPrice
      reduced = newPrice < oldPrice
      if (reduced) {
        label = (
          <Badge className='bg-emerald-700 text-white'>{t('Price drop')}</Badge>
        )
      }
      delta = (
        <Badge
          variant={increase ? 'destructive' : 'secondary'}
          className={
            increase
              ? ''
              : 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
          }
        >
          {increase ? <ArrowUpRight /> : <ArrowDownRight />}
          {increase ? '+' : '−'}
          {formatNumber(Math.abs(newPrice / oldPrice - 1) * 100, locale)}%
        </Badge>
      )
    }
  }
  const cacheChanged =
    before &&
    after &&
    (before.cache_ratio !== after.cache_ratio ||
      before.create_cache_ratio !== after.create_cache_ratio)
  return (
    <article
      aria-label={name}
      className={cn(
        'bg-card flex min-w-0 flex-col gap-3 rounded-xl border p-4 wrap-anywhere',
        reduced && 'border-emerald-500/40'
      )}
    >
      <div className='flex flex-wrap items-center gap-2'>
        {label}
        {delta}
        {Number.isFinite(date.getTime()) && (
          <time
            className='text-muted-foreground ms-auto text-xs tabular-nums'
            dateTime={date.toISOString()}
          >
            {formatDateTimeObject(date).slice(0, 16)}
          </time>
        )}
      </div>
      <h3 className='text-[15px] font-semibold'>
        {after ? (
          <Link
            className='hover:text-brand-accent-ink underline-offset-4 hover:underline'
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
      {before && after && (
        <div className='text-muted-foreground min-w-0'>
          <span className='mb-1 block text-xs'>{t('Previous price')}</span>
          <del className='block min-w-0'>
            <ModelPriceCell
              model={{ ...before, group_ratio: props.ratios }}
              showExpression={false}
            />
            {cacheChanged && (
              <CachedPriceCell
                model={{ ...before, group_ratio: props.ratios }}
                options={{}}
              />
            )}
          </del>
        </div>
      )}
      {after && (
        <div className='text-primary min-w-0'>
          {before && (
            <span className='text-muted-foreground mb-1 block border-t pt-3 text-xs'>
              {t('Updated price')}
            </span>
          )}
          <ModelPriceCell
            model={{ ...after, group_ratio: props.ratios }}
            showExpression={false}
          />
          {cacheChanged && (
            <CachedPriceCell
              model={{ ...after, group_ratio: props.ratios }}
              options={{}}
            />
          )}
        </div>
      )}
      {after && (
        <Link
          to='/pricing'
          search={{ search: after.model_name }}
          className={cn(
            buttonVariants({ variant: reduced ? 'default' : 'outline' }),
            'mt-auto h-9 w-full'
          )}
          aria-label={t('View pricing for {{model}}', {
            model: after.model_name,
          })}
          onClick={props.onClose}
        >
          {t('View Pricing')} <ArrowRight aria-hidden='true' />
        </Link>
      )}
    </article>
  )
}
