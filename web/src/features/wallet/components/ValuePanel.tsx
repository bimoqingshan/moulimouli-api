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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { ComboboxInput } from '@/components/ui/combobox-input'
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
import { memberGroupLabel } from '@/lib/member-group'
import { getModuleAccessFromStatus } from '@/lib/nav-modules'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

export function PurchasingPower({ amount }: { amount: number }) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { status } = useStatus()
  const user = useAuthStore((s) => s.auth.user)
  const [name, setName] = useState('')
  const [group, setGroup] = useState('')
  const enabled =
    !!user &&
    !!status &&
    amount > 0 &&
    getModuleAccessFromStatus(status, 'pricing').enabled
  const { models } = usePricingData(enabled)
  const model = models.find((m) => m.model_name === name)
  const quote = model && unitPrice(model, group)
  const perUnit = Number(status?.quota_per_unit)
  const exchangeRate = Number(status?.usd_exchange_rate)
  const budget =
    status?.quota_display_type === 'TOKENS'
      ? Math.floor(amount / perUnit)
      : status?.quota_display_type === 'CNY'
        ? amount / (exchangeRate > 0 ? exchangeRate : 1)
        : amount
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
    <section className='bg-primary/5 space-y-3 rounded-xl border p-4'>
      <strong className='text-sm'>
        {t('Estimated purchasing power')} · {money(budget)}
      </strong>
      <ComboboxInput
        aria-label={t('Model')}
        options={models.map((m) => ({
          label: m.model_name,
          value: m.model_name,
        }))}
        placeholder={t('Select model')}
        value={name}
        allowCustomValue={false}
        onValueChange={(value) => {
          setName(value)
          setGroup('')
        }}
      />
      {model && (
        <ComboboxInput
          aria-label={t('Group')}
          options={model.enable_groups
            .filter((g) => g !== 'auto' && model.group_ratio?.[g] != null)
            .map((g) => ({ label: memberGroupLabel(g, t), value: g }))}
          value={group || quote?.group || ''}
          allowCustomValue={false}
          onValueChange={setGroup}
        />
      )}
      {model && (
        <div aria-live='polite' className='space-y-1 text-sm'>
          {quote && units != null ? (
            <>
              <strong className='text-lg tabular-nums'>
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
      className='bg-card rounded-xl border p-4 text-sm'
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary className='cursor-pointer font-semibold'>
        {t('Monthly savings')} · {t('Latest 100 usage records')}
      </summary>
      {open && (
        <div className='mt-3 space-y-3'>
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
                  <div className='flex flex-wrap gap-4 tabular-nums'>
                    <span>
                      {t('Official reference')} {money(result.reference)}
                    </span>
                    <span>
                      {t('Total Usage')} {money(result.actual)}
                    </span>
                    <strong>
                      {result.reference >= result.actual
                        ? t('Savings')
                        : t('Additional charge')}{' '}
                      {money(Math.abs(result.reference - result.actual))}
                    </strong>
                  </div>
                  <div className='flex flex-wrap gap-3'>
                    {[...result.sources].map((name) => {
                      const ref = refs.get(name)
                      return (
                        ref && (
                          <a
                            className='underline'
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
