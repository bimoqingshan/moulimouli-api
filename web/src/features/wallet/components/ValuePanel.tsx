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
import { useQuery } from '@tanstack/react-query'
import { Calculator, ChartNoAxesCombined, ChevronDown } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { ComboboxInput } from '@/components/ui/combobox-input'
import { IconBadge } from '@/components/ui/icon-badge'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import { usePromotion } from '@/features/pricing/hooks/use-promotion'
import {
  compareUsage,
  estimateUnits,
  referencePrices,
  unitPrice,
} from '@/features/pricing/lib/catalog-value'
import { getUserLogStats, getUserLogs } from '@/features/usage-logs/api'
import { LOG_TYPE_ENUM } from '@/features/usage-logs/constants'
import type { UsageLog } from '@/features/usage-logs/data/schema'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { formatBillingCurrencyFromUSD as money } from '@/lib/currency'
import { formatNumber, formatQuota } from '@/lib/format'
import { getModuleAccessFromStatus } from '@/lib/nav-modules'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

export function PurchasingPower({ amount }: { amount: number }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { status } = useStatus()
  const user = useAuthStore((s) => s.auth.user)
  const [name, setName] = useState('')
  const enabled =
    !!user &&
    !!status &&
    amount > 0 &&
    getModuleAccessFromStatus(status, 'pricing').enabled
  const { models } = usePricingData(enabled)
  const model = models.find((m) => m.model_name === name)
  const quote = model && unitPrice(model)
  const perUnit = Number(status?.quota_per_unit)
  const exchangeRate = Number(status?.usd_exchange_rate)
  let budget = amount
  if (status?.quota_display_type === 'TOKENS') {
    budget = Math.floor(amount / perUnit)
  } else if (status?.quota_display_type === 'CNY') {
    budget = amount / (exchangeRate > 0 ? exchangeRate : 1)
  }
  const units = quote && estimateUnits(budget, quote)
  const usage = useQuery({
    queryKey: ['purchase-power', user?.id],
    enabled: enabled && !!model,
    staleTime: 60000,
    queryFn: async () => {
      const end = Math.floor(Date.now() / 1000)
      return (
        requireServerSuccess(
          await getUserLogStats({
            type: LOG_TYPE_ENUM.CONSUME,
            start_timestamp: end - 7 * 86400,
            end_timestamp: end,
          })
        ).data?.quota ?? null
      )
    },
  })
  if (!enabled || !models.length) return null
  return (
    <section className='bg-card space-y-4 rounded-3xl border p-4 sm:p-6'>
      <h3 className='flex flex-wrap items-center gap-2.5 text-base font-semibold'>
        <IconBadge tone='info' size='title' className='rounded-xl'>
          <Calculator />
        </IconBadge>
        {t('Estimated purchasing power')}
        <span className='console-page-title ms-auto text-xl wrap-anywhere tabular-nums'>
          {money(budget)}
        </span>
      </h3>
      <ComboboxInput
        aria-label={t('Model')}
        options={models.map((m) => ({
          label: m.model_name,
          value: m.model_name,
        }))}
        placeholder={t('Select model')}
        value={name}
        allowCustomValue={false}
        onValueChange={setName}
      />
      {model && (
        <div
          aria-live='polite'
          className='bg-muted/40 motion-safe:animate-in motion-safe:fade-in space-y-1.5 rounded-2xl p-4 text-sm leading-relaxed'
        >
          {quote && units != null ? (
            <>
              <strong className='console-page-title text-xl tabular-nums'>
                ≈ {formatNumber(units, locale)}{' '}
                {
                  {
                    text: t('Conversations'),
                    request: t('Requests'),
                    image: t('Images'),
                    second: t('Seconds'),
                  }[quote.unit]
                }
              </strong>
              {quote.unit === 'text' && (
                <p>
                  {t('Per chat: 1,000 input + 500 output tokens')} · ≈{' '}
                  {formatNumber(units * 1500, locale)} tokens
                </p>
              )}
            </>
          ) : (
            <p>{t('No comparable price')}</p>
          )}
          {usage.data != null && usage.data > 0 && perUnit > 0 && (
            <p>
              {t('Days at the last 7 days’ average')} ≈{' '}
              {formatNumber((budget * perUnit * 7) / usage.data, locale)}
            </p>
          )}
        </div>
      )}
    </section>
  )
}

export function SavingsStatement() {
  const { t, i18n } = useTranslation()
  const { status } = useStatus()
  const { references } = usePromotion()
  const user = useAuthStore((s) => s.auth.user)
  const [open, setOpen] = useState(false)
  const now = new Date()
  const month = new Date(now.getFullYear(), now.getMonth(), 1).getTime() / 1000
  const logs = useQuery({
    queryKey: ['my-comparison', user?.id, month],
    enabled: open && !!user,
    staleTime: 60000,
    queryFn: async () => {
      const response = requireServerSuccess(
        await getUserLogs({
          type: LOG_TYPE_ENUM.CONSUME,
          start_timestamp: month,
          end_timestamp: Math.floor(Date.now() / 1000),
          page_size: 100,
        })
      )
      return (response.data?.items ?? []) as UsageLog[]
    },
  })
  if (
    !user ||
    !status ||
    !getModuleAccessFromStatus(status, 'pricing').enabled
  ) {
    return null
  }
  const refs = referencePrices(references)
  const result = compareUsage(
    logs.data ?? [],
    refs,
    Number(status.quota_per_unit)
  )
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  return (
    <details
      className='group/statement bg-card hover:border-brand-accent/30 overflow-hidden rounded-3xl border text-sm motion-safe:transition-colors'
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary className='focus-visible:ring-ring/60 flex cursor-pointer list-none items-center gap-3 rounded-3xl p-4 outline-none focus-visible:ring-2 focus-visible:ring-inset sm:px-6 sm:py-5 [&::-webkit-details-marker]:hidden'>
        <IconBadge tone='success' size='title' className='rounded-xl'>
          <ChartNoAxesCombined />
        </IconBadge>
        <span className='flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-0.5'>
          <span className='console-page-title text-lg'>
            {t('Monthly savings')}
          </span>
          <span className='text-muted-foreground text-xs sm:text-sm'>
            {t('Latest 100 usage records')}
          </span>
        </span>
        <ChevronDown
          aria-hidden='true'
          className='text-muted-foreground ms-auto size-4 shrink-0 group-open/statement:rotate-180 motion-safe:transition-transform'
        />
      </summary>
      {open && (
        <div className='motion-safe:animate-in motion-safe:fade-in motion-safe:slide-in-from-top-1 space-y-4 border-t p-4 motion-safe:duration-200 sm:px-6'>
          {logs.isFetching && <p>{t('Loading...')}</p>}
          {logs.error && <ErrorState onRetry={() => void logs.refetch()} />}
          {logs.data && (
            <>
              <p>
                {t('Comparable wallet requests')} ·{' '}
                {formatNumber(result.count, locale)} /{' '}
                {formatNumber(logs.data.length, locale)}
              </p>
              {result.count > 0 && (
                <>
                  <dl className='bg-muted/35 grid divide-y rounded-2xl p-4 wrap-anywhere tabular-nums @lg/wallet:grid-cols-3 @lg/wallet:divide-x @lg/wallet:divide-y-0'>
                    <div className='flex flex-wrap items-center justify-between gap-2 py-2 @lg/wallet:grid @lg/wallet:pe-4'>
                      <dt className='text-muted-foreground'>
                        {t('Official reference')}
                      </dt>
                      <dd className='console-page-title text-xl'>
                        {money(result.reference)}
                      </dd>
                    </div>
                    <div className='flex flex-wrap items-center justify-between gap-2 py-2 @lg/wallet:grid @lg/wallet:px-4'>
                      <dt className='text-muted-foreground'>
                        {t('Total Usage')}
                      </dt>
                      <dd className='console-page-title text-xl'>
                        {money(result.actual)}
                      </dd>
                    </div>
                    <div className='flex flex-wrap items-center justify-between gap-2 py-2 @lg/wallet:grid @lg/wallet:ps-4'>
                      <dt className='text-muted-foreground'>
                        {result.reference >= result.actual
                          ? t('Savings')
                          : t('Additional charge')}
                      </dt>
                      <dd className='text-brand-accent-ink console-page-title text-xl'>
                        {money(Math.abs(result.reference - result.actual))}
                      </dd>
                    </div>
                  </dl>
                  <div className='flex flex-wrap gap-3'>
                    {[...result.sources].map((name) => {
                      const ref = refs.get(name)
                      return (
                        ref && (
                          <a
                            className='hover:text-brand-accent-ink underline underline-offset-4 motion-safe:transition-colors'
                            key={name}
                            href={ref.source}
                            target='_blank'
                            rel='noopener noreferrer'
                          >
                            {name} · {ref.offPeak && t('Off-peak')} {ref.date}
                          </a>
                        )
                      )
                    })}
                  </div>
                </>
              )}
            </>
          )}
        </div>
      )}
    </details>
  )
}
export function ReferralBenefits() {
  const { status } = useStatus()
  const { t } = useTranslation()
  const inviter = Number(status?.inviter_bonus),
    invitee = Number(status?.invitee_bonus)
  if (!(inviter > 0 || invitee > 0)) return null
  return (
    <div className='flex flex-wrap gap-3 text-sm'>
      {inviter > 0 && (
        <span>
          {t('Per successful invite')} · {formatQuota(inviter)}
        </span>
      )}
      {invitee > 0 && (
        <span>
          {t('Invitee reward')} · {formatQuota(invitee)}
        </span>
      )}
    </div>
  )
}
