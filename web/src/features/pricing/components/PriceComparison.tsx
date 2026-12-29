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
import { ArrowUpRight, Scale } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { formatBillingCurrencyFromUSD as money } from '@/lib/currency'
import { formatNumber } from '@/lib/format'

import { usePromotion } from '../hooks/use-promotion'
import { unitPrice, referencePrices } from '../lib/catalog-value'
import type { PricingModel } from '../types'

export function PriceComparison({
  model,
  group,
}: {
  model: PricingModel
  group?: string
}) {
  const { t, i18n } = useTranslation()
  const { references } = usePromotion()
  const ref = referencePrices(references).get(model.model_name)
  const local = unitPrice(model, group)
  if (!ref) return null
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <section className='border-border/80 from-muted/65 to-muted/20 space-y-3 rounded-2xl border bg-linear-to-br px-3.5 py-4 text-sm @lg/details:px-5'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <strong className='inline-flex items-center gap-1.5 font-semibold'>
          <Scale
            aria-hidden
            className='text-brand-accent-ink size-4 shrink-0'
          />
          {t('Official reference')} · 1M tokens
        </strong>
        <a
          className='text-muted-foreground hover:text-brand-accent-ink focus-visible:ring-ring inline-flex items-center gap-0.5 rounded text-xs underline-offset-4 hover:underline focus-visible:ring-2 motion-safe:transition-colors'
          href={ref.source}
          rel='noopener noreferrer'
          target='_blank'
        >
          {ref.offPeak && t('Off-peak')} {ref.date}{' '}
          <ArrowUpRight aria-hidden className='size-3.5' />
        </a>
      </div>
      <div className='[&>:nth-child(-n+4)]:text-muted-foreground grid grid-cols-[1.05fr_1fr_1fr_auto] items-center gap-x-2 gap-y-2.5 text-xs wrap-anywhere tabular-nums @lg/details:grid-cols-4 @lg/details:text-sm [&>:nth-child(-n+4)]:text-xs'>
        <span />
        <span>{t('Official reference')}</span>
        <span>{t('Example price')}</span>
        <span>{t('Difference')}</span>
        {(['input', 'output', 'cache'] as const).map((key, i) => {
          const price = ref[key],
            value = local?.[key]
          if (price == null) return null
          const delta =
            value != null && price > 0 ? ((value - price) * 100) / price : null
          return (
            <div className='contents' key={key}>
              <span>{[t('Input'), t('Output'), t('Cache read')][i]}</span>
              <span>{money(price)}</span>
              <strong>{value == null ? '—' : money(value)}</strong>
              <span
                className={
                  delta != null && delta < 0
                    ? 'text-emerald-700 dark:text-emerald-300'
                    : ''
                }
              >
                {delta == null
                  ? '—'
                  : `${delta > 0 ? '+' : ''}${formatNumber(delta, locale)}%`}
              </span>
            </div>
          )
        })}
      </div>
    </section>
  )
}
