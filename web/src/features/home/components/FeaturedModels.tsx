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
import {
  getModuleAccessFromStatus,
  isSidebarModuleEnabled,
} from '@/lib/nav-modules'
import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

export function FeaturedModels({
  models,
  performance,
  vendors,
}: {
  models: PricingModel[]
  performance?: PerfSummaryAllData['data']
  vendors: number
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const { status } = useStatus()
  const user = useAuthStore((s) => s.auth.user)
  const access = getModuleAccessFromStatus(status, 'pricing')
  const enabled =
    access.enabled && (!access.requireAuth || !!user) && models.length > 0
  const changes = useQuery({
    queryKey: ['catalog-updates', `${user?.id}:${user?.group ?? ''}`],
    enabled: enabled && !!user,
    queryFn: async () => requireServerSuccess(await getCatalogUpdates()).data,
    staleTime: 30000,
  })
  const metrics = performance?.models ?? []
  const hot = discoveryModels(models, 'hot', metrics, [], [])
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
  const summary = performance?.summary
  const seen = new Set<string>()
  const cards = [
    { label: t('Popular · 24h'), items: hot },
    {
      label: t('Lowest chat cost'),
      items: discoveryModels(models, 'value', [], [], []),
    },
    {
      label: t('New models'),
      items: discoveryModels(
        models,
        'new',
        [],
        changes.data?.changes ?? [],
        []
      ),
    },
    {
      label: t('Price drops · 7d'),
      items: discoveryModels(
        models,
        'drops',
        [],
        changes.data?.changes ?? [],
        []
      ),
    },
    {
      label: t('Low latency'),
      items: discoveryModels(models, 'fast', metrics, [], []),
    },
  ]
    .flatMap(({ label, items }) => {
      const model = items.find((m) => !seen.has(m.model_name))
      if (!model) return []
      seen.add(model.model_name)
      return [{ model, label }]
    })
    .slice(0, 3)
  return (
    <div className='mb-6 space-y-4'>
      <div className='bg-card flex flex-wrap items-center gap-x-6 gap-y-2 rounded-2xl border px-5 py-4 text-sm tabular-nums'>
        <span>
          {t('Online models')} · {formatNumber(models.length, locale)}
        </span>
        <span>
          {t('Providers')} · {formatNumber(vendors, locale)}
        </span>
        <span>
          {t('24h success rate')} ·{' '}
          {summary ? formatUptimePct(summary.success_rate) : '—'}
        </span>
        <span>
          {t('Latency')} ·{' '}
          {summary ? formatLatency(summary.avg_latency_ms) : '—'}
        </span>
        {group && (
          <span>
            {text} · {group.group} · TTFT (24h){' '}
            {formatLatency(group.avg_ttft_ms)}
          </span>
        )}
        {!user &&
          status?.register_enabled &&
          Number(status.signup_bonus) > 0 && (
            <Button size='sm' render={<Link to='/sign-up' />}>
              {t('Sign up')} · +{formatQuota(Number(status.signup_bonus))}
            </Button>
          )}
      </div>
      {cards.length > 0 && (
        <div className='grid gap-3 sm:grid-cols-[repeat(auto-fit,minmax(220px,1fr))]'>
          {cards.map(({ label, model }) => (
            <article
              key={model.model_name}
              className='from-primary/10 to-card flex min-w-0 flex-col gap-3 rounded-2xl border bg-linear-to-br p-5'
            >
              <span className='text-muted-foreground text-xs font-medium'>
                {label}
              </span>
              <h3 className='font-semibold wrap-anywhere'>
                {model.model_name}
              </h3>
              <ModelPriceCell model={model} showExpression={false} />
              {label === t('Lowest chat cost') && (
                <p className='text-muted-foreground text-xs'>
                  {t('Per chat: 1,000 input + 500 output tokens')}
                </p>
              )}
              <div className='mt-auto flex flex-wrap gap-2'>
                <Button
                  size='sm'
                  variant='outline'
                  render={
                    <Link to='/pricing' search={{ search: model.model_name }} />
                  }
                >
                  {t('View Pricing')}
                </Button>
                {getModelCategory(model) === 'Text' &&
                  isSidebarModuleEnabled('chat', 'playground', status) && (
                    <Button
                      size='sm'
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
            </article>
          ))}
        </div>
      )}
    </div>
  )
}
