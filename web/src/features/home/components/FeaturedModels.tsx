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
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { getPerfMetrics } from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatUptimePct,
} from '@/features/performance-metrics/lib/format'
import type { PerfSummaryAllData } from '@/features/performance-metrics/types'
import { getCatalogUpdates } from '@/features/pricing/api'
import { ModelPriceCell } from '@/features/pricing/components/model-price-cell'
import { discoveryModels } from '@/features/pricing/lib/discovery'
import { getModelCategory } from '@/features/pricing/lib/model-category'
import type { PricingModel } from '@/features/pricing/types'
import { useStatus } from '@/hooks/use-status'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber, formatQuota } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { resolveModelProvider } from '@/lib/model-provider'
import {
  getModuleAccessFromStatus,
  isSidebarModuleEnabled,
} from '@/lib/nav-modules'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthModalStore } from '@/stores/auth-modal-store'
import { useAuthStore } from '@/stores/auth-store'

export function FeaturedModels(props: {
  models: PricingModel[]
  performance?: PerfSummaryAllData['data']
  vendors: number
  priceRate?: number
  usdExchangeRate?: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { status } = useStatus()
  const user = useAuthStore((s) => s.auth.user)
  const access = getModuleAccessFromStatus(status, 'pricing')
  const enabled =
    access.enabled && (!access.requireAuth || !!user) && props.models.length > 0

  const changes = useQuery({
    queryKey: ['catalog-updates', `${user?.id}:${user?.group ?? ''}`],
    enabled: enabled && !!user,
    queryFn: async () => requireServerSuccess(await getCatalogUpdates()).data,
    staleTime: 30000,
  })
  const metrics = props.performance?.models ?? []
  const hot = discoveryModels(props.models, 'hot', metrics, [], [])
  const text = hot.find((m) => getModelCategory(m) === 'Text')?.model_name
  const recent = useQuery({
    queryKey: ['featured-ttft', text],
    enabled: enabled && !!text,
    staleTime: 60000,
    queryFn: async () =>
      requireServerSuccess(await getPerfMetrics(text ?? '', 24)).data,
  })
  if (!enabled) return null

  const group = recent.data?.groups?.find((g) => g.avg_ttft_ms > 0)
  const summary = props.performance?.summary
  const seen = new Set<string>()
  const cards = [
    { label: t('Popular · 24h'), items: hot },
    {
      label: t('Lowest chat cost'),
      items: discoveryModels(props.models, 'value', [], [], []),
    },
    {
      label: t('New models'),
      items: discoveryModels(
        props.models,
        'new',
        [],
        changes.data?.changes ?? [],
        []
      ),
    },
    {
      label: t('Price drops · 7d'),
      items: discoveryModels(
        props.models,
        'drops',
        [],
        changes.data?.changes ?? [],
        []
      ),
    },
    {
      label: t('Low latency'),
      items: discoveryModels(props.models, 'fast', metrics, [], []),
    },
  ]
    .flatMap(({ label, items }) => {
      const model = items.find((m) => !seen.has(m.model_name))
      if (!model) return []
      seen.add(model.model_name)
      return [{ model, label }]
    })
    .slice(0, 3)

  const priceOptions =
    props.priceRate && props.usdExchangeRate
      ? {
          tokenUnit: 'M' as const,
          priceRate: props.priceRate,
          usdExchangeRate: props.usdExchangeRate,
        }
      : undefined

  return (
    <div className='mb-5 space-y-4 border-b pb-5'>
      <div className='text-muted-foreground flex flex-wrap items-center justify-between gap-x-5 gap-y-2 text-xs tabular-nums'>
        <div className='flex flex-wrap items-center gap-x-5 gap-y-1.5'>
          <span className='inline-flex items-center gap-1.5'>
            <span>{t('Online models')}</span>
            <strong className='text-foreground font-semibold'>
              {formatNumber(props.models.length, locale)}
            </strong>
          </span>
          <span className='bg-border hidden h-3 w-px sm:inline-block' />
          <span className='inline-flex items-center gap-1.5'>
            <span>{t('Providers')}</span>
            <strong className='text-foreground font-semibold'>
              {formatNumber(props.vendors, locale)}
            </strong>
          </span>
          <span className='bg-border hidden h-3 w-px sm:inline-block' />
          <span className='inline-flex items-center gap-1.5'>
            <span>{t('24h success rate')}</span>
            <strong className='text-foreground font-semibold'>
              {summary ? formatUptimePct(summary.success_rate) : '—'}
            </strong>
          </span>
          <span className='bg-border hidden h-3 w-px sm:inline-block' />
          <span className='inline-flex items-center gap-1.5'>
            <span>{t('Latency')}</span>
            <strong className='text-foreground font-semibold'>
              {summary ? formatLatency(summary.avg_latency_ms) : '—'}
            </strong>
          </span>
          {group && (
            <>
              <span className='bg-border hidden h-3 w-px sm:inline-block' />
              <span>
                {text} · {group.group} · TTFT (24h){' '}
                {formatLatency(group.avg_ttft_ms)}
              </span>
            </>
          )}
        </div>
        {!user &&
          status?.register_enabled &&
          Number(status.signup_bonus) > 0 && (
            <Button
              type='button'
              size='sm'
              onClick={() =>
                useAuthModalStore.getState().openAuthModal('sign-up')
              }
            >
              {t('Sign up')} · +{formatQuota(Number(status.signup_bonus))}
            </Button>
          )}
      </div>

      {cards.length > 0 && (
        <div className='grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3'>
          {cards.map(({ label, model }) => {
            const inferred = resolveModelProvider(model.model_name)
            const iconKey = model.icon || model.vendor_icon || inferred?.icon
            const vendorLabel = model.vendor_name || inferred?.name
            return (
              <article
                key={model.model_name}
                className='bg-card border-border/75 hover:border-[var(--brand-accent)]/40 flex min-w-0 flex-col gap-3 rounded-2xl border p-5 transition-colors'
              >
                <div className='flex items-start justify-between gap-2'>
                  <div className='flex min-w-0 items-center gap-3'>
                    <div className='bg-muted border-border/60 flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-xl border'>
                      {iconKey ? (
                        getLobeIcon(iconKey, 20)
                      ) : (
                        <span className='text-xs font-semibold'>
                          {model.model_name.slice(0, 1).toUpperCase()}
                        </span>
                      )}
                    </div>
                    <div className='min-w-0'>
                      <h3 className='truncate text-sm font-semibold'>
                        {model.model_name}
                      </h3>
                      {vendorLabel && (
                        <p className='text-muted-foreground truncate font-mono text-[11px]'>
                          {vendorLabel}
                        </p>
                      )}
                    </div>
                  </div>
                  <Badge
                    variant='secondary'
                    className='bg-[var(--brand-accent)]/15 text-[var(--brand-accent-ink)] shrink-0 rounded-md text-[10px]'
                  >
                    {label}
                  </Badge>
                </div>

                <div className='text-xs'>
                  <ModelPriceCell
                    model={model}
                    options={priceOptions}
                    showExpression={false}
                  />
                </div>

                <div className='mt-auto flex flex-wrap items-center justify-between gap-2 pt-1'>
                  {label === t('Lowest chat cost') ? (
                    <p className='text-muted-foreground text-[11px]'>
                      {t('Per chat: 1,000 input + 500 output tokens')}
                    </p>
                  ) : (
                    <span />
                  )}
                  <div className='flex items-center gap-1.5'>
                    <Button
                      size='sm'
                      variant='outline'
                      className='h-7 rounded-full px-3 text-xs'
                      render={
                        <Link
                          to='/pricing'
                          search={{ search: model.model_name }}
                        />
                      }
                    >
                      {t('View Pricing')}
                    </Button>
                    {getModelCategory(model) === 'Text' &&
                      isSidebarModuleEnabled('chat', 'playground', status) && (
                        <Button
                          size='sm'
                          className='h-7 rounded-full px-3 text-xs'
                          render={
                            <Link
                              to='/playground'
                              search={{ model: model.model_name }}
                            />
                          }
                        >
                          {t('Try now')}
                        </Button>
                      )}
                  </div>
                </div>
              </article>
            )
          })}
        </div>
      )}
    </div>
  )
}
