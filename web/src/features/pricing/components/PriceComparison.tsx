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

import { toIntlLocale } from '@/i18n/languages'
import { formatBillingCurrencyFromUSD as money } from '@/lib/currency'
import { formatNumber } from '@/lib/format'
import { memberGroupLabel } from '@/lib/member-group'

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
    <section className='bg-primary/5 space-y-3 rounded-xl border p-4 text-sm'>
      <div className='flex flex-wrap justify-between gap-2'>
        <strong>{t('Official reference')} · 1M tokens</strong>
        <a
          className='underline underline-offset-4'
          href={ref.source}
          rel='noopener noreferrer'
          target='_blank'
        >
          {ref.offPeak && t('Off-peak')} {ref.date} ↗
        </a>
      </div>
      <div className='grid grid-cols-4 gap-2 text-xs wrap-anywhere tabular-nums'>
        <span />
        <span>{t('Official reference')}</span>
        <span>{local && memberGroupLabel(local.group, t)}</span>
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
