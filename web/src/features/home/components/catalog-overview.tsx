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
import { ArrowRight } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { getPerfMetricsSummary } from '@/features/performance-metrics/api'
import {
  formatLatency,
  formatThroughput,
  getSuccessRateDotClass,
} from '@/features/performance-metrics/lib/format'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import { ModelPriceCell } from '@/features/pricing/components/model-price-cell'
import { usePricingData } from '@/features/pricing/hooks/use-pricing-data'
import type { PricingModel } from '@/features/pricing/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
import { requireServerSuccess } from '@/lib/server-error-message'

const FEATURED_VENDOR_COUNT = 8
const TOP_MODEL_COUNT = 5
const STATUS_SAMPLE_LIMIT = 24
const RECENT_MODEL_BATCH_SIZE = 50

type ModelCategory =
  | 'Text'
  | 'Image'
  | 'Video'
  | 'Audio'
  | 'Music'
  | 'Embeddings'

const CATEGORY_ORDER: ModelCategory[] = [
  'Text',
  'Image',
  'Video',
  'Audio',
  'Music',
  'Embeddings',
]

function getModelCategory(model: PricingModel): ModelCategory {
  const endpoints = model.supported_endpoint_types ?? []
  const modelName = model.model_name.toLowerCase()
  const usageSchema = JSON.stringify(
    model.billing_usage_schema ?? {}
  ).toLowerCase()
  if (
    endpoints.includes('openai-video') ||
    modelName.includes('video') ||
    usageSchema.includes('video')
  ) {
    return 'Video'
  }
  if (endpoints.includes('image-generation')) return 'Image'
  if (modelName.includes('music') || modelName.includes('suno')) return 'Music'
  if (model.audio_ratio != null || model.audio_completion_ratio != null) {
    return 'Audio'
  }
  if (endpoints.includes('embeddings')) return 'Embeddings'
  return 'Text'
}

export function CatalogOverview() {
  const { i18n, t } = useTranslation()
  const [activeCategory, setActiveCategory] = useState<ModelCategory>('Text')
  const intlLocale = toIntlLocale(i18n.language)
  const { models, vendors, isLoading, priceRate, usdExchangeRate } =
    usePricingData()
  const recentModels = useMemo(
    () => models.slice(0, 50).map((model) => model.model_name),
    [models]
  )
  const performanceQuery = useQuery({
    queryKey: ['home-perf-metrics-summary', 24, recentModels],
    queryFn: async () => {
      const responses = await Promise.all(
        Array.from(
          { length: Math.ceil(recentModels.length / RECENT_MODEL_BATCH_SIZE) },
          (_, index) => {
            const batch = recentModels.slice(
              index * RECENT_MODEL_BATCH_SIZE,
              (index + 1) * RECENT_MODEL_BATCH_SIZE
            )
            return getPerfMetricsSummary(24, batch).then(requireServerSuccess)
          }
        )
      )
      const modelsByName = new Map<string, PerfModelSummary>()
      for (const response of responses) {
        for (const model of response.data.models ?? []) {
          modelsByName.set(model.model_name, model)
        }
      }
      for (const response of responses) {
        for (const [modelName, series] of Object.entries(
          response.data.recent_success_series ?? {}
        )) {
          const model = modelsByName.get(modelName)
          if (model) {
            model.recent_success_series = series
          }
        }
      }
      return { models: [...modelsByName.values()] }
    },
    enabled: recentModels.length > 0,
    staleTime: 60 * 1000,
    retry: false,
  })
  const performanceModels = performanceQuery.data?.models ?? []
  const performanceByModel = useMemo(
    () => new Map(performanceModels.map((model) => [model.model_name, model])),
    [performanceModels]
  )
  const categorizedModels = useMemo(() => {
    const metrics = performanceByModel
    const groups = new Map<
      ModelCategory,
      Array<{ model: PricingModel; metric?: PerfModelSummary }>
    >()
    for (const category of CATEGORY_ORDER) groups.set(category, [])
    for (const model of models) {
      const metric = metrics.get(model.model_name)
      const category = getModelCategory(model)
      groups.get(category)?.push({ model, metric })
    }
    return CATEGORY_ORDER.map((category) => ({
      category,
      models: [...(groups.get(category) ?? [])].sort((a, b) => {
        const requestDifference =
          (b.metric?.request_count ?? 0) - (a.metric?.request_count ?? 0)
        if (requestDifference !== 0) return requestDifference
        return (b.metric?.success_rate ?? -1) - (a.metric?.success_rate ?? -1)
      }),
      requestCount: (groups.get(category) ?? []).reduce(
        (total, item) => total + (item.metric?.request_count ?? 0),
        0
      ),
      successRate: (() => {
        const items = groups.get(category) ?? []
        const requests = items.reduce(
          (total, item) => total + (item.metric?.request_count ?? 0),
          0
        )
        return requests > 0
          ? items.reduce(
              (total, item) =>
                total +
                (item.metric?.success_rate ?? 0) *
                  (item.metric?.request_count ?? 0),
              0
            ) / requests
          : Number.NaN
      })(),
    }))
      .filter((group) => group.models.length > 0)
      .sort((a, b) => {
        if (a.requestCount !== b.requestCount) {
          return b.requestCount - a.requestCount
        }
        return (b.successRate || -1) - (a.successRate || -1)
      })
  }, [models, performanceByModel])

  return (
    <section id='model-overview' className='relative overflow-hidden'>
      <div
        aria-hidden='true'
        className='home-catalog-glow pointer-events-none absolute inset-0'
      />
      <div className='relative mx-auto w-full max-w-6xl px-4 py-14 sm:px-6 md:py-20 lg:px-8'>
        <div className='mb-8 flex flex-col justify-between gap-5 sm:flex-row sm:items-end'>
          <div>
            <p className='text-primary mb-3 text-xs font-semibold tracking-[0.18em] uppercase'>
              {t('Connected providers')}
            </p>
            <h2 className='text-2xl font-semibold tracking-tight sm:text-3xl'>
              {t('Models from the providers you use')}
            </h2>
            <p className='text-muted-foreground mt-3 max-w-2xl text-sm leading-relaxed'>
              {t(
                'Browse the enabled catalog and see recent performance for models with request data.'
              )}
            </p>
          </div>
          <Button
            variant='outline'
            className='w-fit shrink-0 rounded-full'
            render={<Link to='/pricing' />}
          >
            {t('View all models')}
            <ArrowRight className='ml-1 size-4' />
          </Button>
        </div>
        <div className='pixel-glass relative overflow-hidden rounded-2xl border p-5 shadow-xl sm:p-7'>
          <div className='mb-5 flex items-center justify-between border-b pb-4'>
            <div>
              <p className='text-xs font-semibold tracking-wide'>
                {t('Model availability')}
              </p>
              <p className='text-muted-foreground mt-1 text-xs'>
                {t('Recent request success · last 24 hours')}
              </p>
            </div>
            <span className='bg-muted rounded-full px-2.5 py-1 font-mono text-[10px] tracking-wider uppercase'>
              24h
            </span>
          </div>
          <Tabs
            value={
              categorizedModels.some(
                (group) => group.category === activeCategory
              )
                ? activeCategory
                : (categorizedModels[0]?.category ?? 'Text')
            }
            onValueChange={(value) => setActiveCategory(value as ModelCategory)}
            className='gap-5'
          >
            <TabsList className='grid h-auto w-full grid-cols-3 sm:grid-cols-6'>
              {categorizedModels.map(({ category }) => (
                <TabsTrigger key={category} value={category}>
                  {t(category)}
                </TabsTrigger>
              ))}
            </TabsList>
            {categorizedModels.map(
              ({
                category,
                models: categoryModels,
                requestCount,
                successRate,
              }) => (
                <TabsContent key={category} value={category}>
                  <div className='mb-2 flex items-center justify-between'>
                    <h3 className='text-sm font-semibold'>{t(category)}</h3>
                    <span className='text-muted-foreground flex items-center gap-3 text-xs'>
                      <span>
                        {t('Requests')}:{' '}
                        {formatNumber(requestCount, intlLocale)}
                      </span>
                      <span>
                        {t('Success rate')}:{' '}
                        {Number.isFinite(successRate)
                          ? `${formatNumber(successRate, intlLocale)}%`
                          : '—'}
                      </span>
                    </span>
                  </div>
                  <div className='divide-y'>
                    {categoryModels
                      .slice(0, TOP_MODEL_COUNT)
                      .map(({ model, metric }) => {
                        const modelSuccessRate = metric?.success_rate
                        const hasMetric =
                          modelSuccessRate != null &&
                          Number.isFinite(modelSuccessRate) &&
                          modelSuccessRate >= 0 &&
                          modelSuccessRate <= 100
                        const iconKey = model.icon || model.vendor_icon
                        return (
                          <div
                            key={model.model_name}
                            className='grid grid-cols-[minmax(0,1fr)_minmax(0,auto)_minmax(0,1fr)] items-center gap-3 py-3.5 first:pt-0 last:pb-0'
                          >
                            <div className='flex min-w-0 items-center gap-3'>
                              <div className='bg-muted/70 flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-xl'>
                                {iconKey ? (
                                  getLobeIcon(iconKey, 20)
                                ) : (
                                  <span className='text-sm font-semibold'>
                                    {model.model_name.slice(0, 1)}
                                  </span>
                                )}
                              </div>
                              <div className='min-w-0'>
                                <p className='truncate text-sm font-medium'>
                                  {model.model_name}
                                </p>
                                <p className='text-muted-foreground mt-0.5 truncate text-xs'>
                                  {model.vendor_name || t('Connected provider')}
                                </p>
                              </div>
                            </div>
                            <div className='flex min-w-0 items-center justify-center'>
                              <div className='w-full max-w-64'>
                                <ModelPriceCell
                                  model={model}
                                  options={{
                                    tokenUnit: 'M',
                                    priceRate,
                                    usdExchangeRate,
                                  }}
                                  showExpression={false}
                                />
                              </div>
                            </div>
                            <div className='flex items-center justify-end'>
                              <dl
                                aria-label={t(
                                  'Performance metrics for the last 24 hours'
                                )}
                                className='flex items-start gap-3 text-xs tabular-nums'
                              >
                                <div className='w-16 text-center'>
                                  <dt className='text-muted-foreground flex items-center justify-center gap-1 text-[11px] leading-4'>
                                    {t('Status')}
                                  </dt>
                                  <div className='mt-1 font-mono text-[11px]'>
                                    {hasMetric
                                      ? `${formatNumber(modelSuccessRate, intlLocale)}%`
                                      : '—'}
                                  </div>
                                  <dd className='mt-1 flex h-3 items-center justify-center gap-px'>
                                    {metric?.recent_success_series?.length ? (
                                      metric.recent_success_series
                                        .filter(
                                          (point) =>
                                            Number.isFinite(point.ts) &&
                                            Number.isFinite(
                                              point.success_rate
                                            ) &&
                                            point.success_rate >= 0 &&
                                            point.success_rate <= 100
                                        )
                                        .slice(-STATUS_SAMPLE_LIMIT)
                                        .map((point) => (
                                          <span
                                            key={point.ts}
                                            aria-hidden='true'
                                            className={`h-full w-[3px] shrink-0 rounded-xs ${getSuccessRateDotClass(point.success_rate)}`}
                                          />
                                        ))
                                    ) : (
                                      <span className='text-muted-foreground'>
                                        —
                                      </span>
                                    )}
                                  </dd>
                                </div>
                                <div className='text-center'>
                                  <dt className='text-muted-foreground text-[11px] leading-4'>
                                    {t('Latency short')}
                                  </dt>
                                  <dd className='mt-1 font-mono whitespace-nowrap'>
                                    {metric
                                      ? formatLatency(metric.avg_latency_ms)
                                      : '—'}
                                  </dd>
                                </div>
                                <div className='text-center'>
                                  <dt className='text-muted-foreground text-[11px] leading-4'>
                                    {t('Throughput short')}
                                  </dt>
                                  <dd className='mt-1 font-mono whitespace-nowrap'>
                                    {metric
                                      ? formatThroughput(
                                          metric.avg_tps
                                        ).replace(' t/s', 't/s')
                                      : '—t/s'}
                                  </dd>
                                </div>
                              </dl>
                            </div>
                          </div>
                        )
                      })}
                  </div>
                </TabsContent>
              )
            )}
            {!isLoading && categorizedModels.length === 0 && (
              <p className='text-muted-foreground py-8 text-center text-sm'>
                {t('No models found')}
              </p>
            )}
          </Tabs>
          <div className='text-muted-foreground mt-5 flex items-center justify-between border-t pt-4 text-[11px]'>
            <span>{t('Based on recent requests')}</span>
            <span>{t('No data shown as —')}</span>
          </div>
        </div>
        <div id='catalog' className='mt-10 border-t pt-8'>
          <p className='text-muted-foreground mb-4 text-xs font-medium tracking-[0.18em] uppercase'>
            {t('Connected providers')}
          </p>
          <div className='grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-8'>
            {vendors.slice(0, FEATURED_VENDOR_COUNT).map((vendor) => {
              const icon = vendor.icon ? getLobeIcon(vendor.icon, 24) : null
              return (
                <div
                  key={vendor.id}
                  className='bg-card/60 flex min-w-0 items-center gap-2.5 rounded-xl border px-3 py-3'
                >
                  <div className='flex size-7 shrink-0 items-center justify-center'>
                    {icon || (
                      <span className='text-muted-foreground text-xs font-semibold'>
                        {vendor.name.slice(0, 1)}
                      </span>
                    )}
                  </div>
                  <span className='truncate text-xs font-medium'>
                    {vendor.name}
                  </span>
                </div>
              )
            })}
            {!isLoading && vendors.length === 0 && (
              <p className='text-muted-foreground col-span-full py-8 text-center text-sm'>
                {t('No providers found')}
              </p>
            )}
          </div>
          <p className='text-muted-foreground mt-4 text-xs'>
            {isLoading
              ? t('Loading...')
              : t('{{count}} providers connected', { count: vendors.length })}
          </p>
        </div>
      </div>
    </section>
  )
}
