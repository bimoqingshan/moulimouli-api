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
import { ArrowUpRight, Play } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Badge } from '@/components/ui/badge'
import { buttonVariants } from '@/components/ui/button'
import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card'
import { promptForSignIn } from '@/features/auth/lib/auth-modal-link'
import { getPerfMetrics } from '@/features/performance-metrics/api'
import { formatLatency } from '@/features/performance-metrics/lib/format'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import type { CatalogChange } from '@/features/pricing/api'
import { ModelPerfBadge } from '@/features/pricing/components/model-perf-badge'
import { ModelPriceCell } from '@/features/pricing/components/model-price-cell'
import { discoveryModels } from '@/features/pricing/lib/discovery'
import type { ModelCategory } from '@/features/pricing/lib/model-category'
import type { PricingModel } from '@/features/pricing/types'
import { getLobeIcon } from '@/lib/lobe-icon'
import { resolveModelProvider } from '@/lib/model-provider'
import { requireServerSuccess } from '@/lib/server-error-message'
import { cn } from '@/lib/utils'

const FEATURED_COUNT = 5
const featuredReasons = ['hot', 'value', 'new', 'drops', 'fast'] as const
type FeaturedReason = (typeof featuredReasons)[number]

type FeaturedModelsProps = {
  models: PricingModel[]
  category: ModelCategory
  priceRate: number
  usdExchangeRate: number
  perfByModel: ReadonlyMap<string, PerfModelSummary>
  changes?: CatalogChange[]
  account: string
  canTry: boolean
}

export function FeaturedModels(props: FeaturedModelsProps) {
  const { t } = useTranslation()
  const cards = useMemo(() => {
    const metrics = [...props.perfByModel.values()]
    const selected = new Map<
      string,
      { model: PricingModel; reason?: FeaturedReason }
    >()
    for (const reason of featuredReasons) {
      if (reason === 'value' && props.category !== 'Text') continue
      if ((reason === 'new' || reason === 'drops') && !props.changes?.length) {
        continue
      }
      const ranked = discoveryModels(
        props.models,
        reason,
        metrics,
        props.changes ?? [],
        []
      )
      // A comparative price or latency label needs at least two comparable models.
      if ((reason === 'value' || reason === 'fast') && ranked.length < 2) {
        continue
      }
      const model = ranked[0]
      if (!model || selected.has(model.model_name)) continue
      selected.set(model.model_name, { model, reason })
      if (selected.size === FEATURED_COUNT) break
    }
    // Fill unranked slots with different providers before repeating one.
    const seen = new Set(
      [...selected.values()].map(
        ({ model }) =>
          model.vendor_id ?? resolveModelProvider(model.model_name)?.name
      )
    )
    for (const model of props.models) {
      if (selected.size === FEATURED_COUNT) break
      const vendor =
        model.vendor_id ?? resolveModelProvider(model.model_name)?.name
      if (!vendor || seen.has(vendor)) continue
      seen.add(vendor)
      selected.set(model.model_name, { model })
    }
    for (const model of props.models) {
      if (selected.size === FEATURED_COUNT) break
      if (!selected.has(model.model_name)) {
        selected.set(model.model_name, { model })
      }
    }
    return [...selected.values()]
  }, [props.category, props.changes, props.models, props.perfByModel])

  const hotText =
    props.category === 'Text' && cards[0]?.reason === 'hot'
      ? cards[0].model.model_name
      : undefined
  const recent = useQuery({
    queryKey: ['featured-ttft', props.account, hotText],
    enabled: !!hotText,
    staleTime: 60000,
    retry: false,
    meta: { errorToast: false },
    queryFn: async () =>
      requireServerSuccess(await getPerfMetrics(hotText ?? '', 24)).data,
  })
  // A single route average cannot represent a model with multiple measured routes.
  const measured = recent.data?.groups.filter(
    (item) => Number.isFinite(item.avg_ttft_ms) && item.avg_ttft_ms > 0
  )
  const ttft = measured?.length === 1 ? measured[0].avg_ttft_ms : undefined
  const labels = {
    hot: t('Popular · 24h'),
    value: t('Lowest chat cost'),
    new: t('New models'),
    drops: t('Price drops · 7d'),
    fast: t('Low latency'),
  }

  return (
    <ul
      className={cn(
        'grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-3 lg:gap-5',
        cards.length === 4 && 'xl:grid-cols-4',
        cards.length === FEATURED_COUNT && 'xl:grid-cols-5 xl:gap-3'
      )}
    >
      {cards.map(({ model, reason }) => {
        const name = model.model_name
        const provider = resolveModelProvider(name)
        const icon = model.icon || model.vendor_icon || provider?.icon
        const vendor = model.vendor_name || provider?.name || t(props.category)
        const perf = props.perfByModel.get(name)
        return (
          <li key={name} className='@container/featured min-w-0'>
            <Card
              role='article'
              aria-label={name}
              className='hover:border-brand-accent/45 focus-within:border-brand-accent/45 h-full gap-5 rounded-3xl pt-5 shadow-xs hover:shadow-md hover:shadow-black/5 motion-safe:transition-[border-color,box-shadow] motion-reduce:transition-none @max-2xs/featured:gap-4 @max-2xs/featured:pt-3'
            >
              <CardHeader className='flex items-center gap-3 px-5 @max-2xs/featured:grid @max-2xs/featured:grid-cols-[auto_minmax(0,1fr)_auto] @max-2xs/featured:grid-rows-[minmax(2.625rem,auto)_auto] @max-2xs/featured:gap-2 @max-2xs/featured:px-3'>
                <div
                  aria-hidden='true'
                  className='bg-background border-border/80 flex size-11 shrink-0 items-center justify-center overflow-hidden rounded-xl border shadow-xs @max-2xs/featured:size-9'
                >
                  {icon ? (
                    getLobeIcon(icon, 26)
                  ) : (
                    <span className='text-base font-semibold'>
                      {name.charAt(0).toUpperCase()}
                    </span>
                  )}
                </div>
                <div className='min-w-0 flex-1 @max-2xs/featured:contents'>
                  <h3
                    title={name}
                    className='line-clamp-2 text-base leading-snug font-semibold tracking-tight [overflow-wrap:anywhere] @max-2xs/featured:col-span-full @max-2xs/featured:row-start-2 @max-2xs/featured:min-h-[2lh] @max-2xs/featured:text-sm'
                  >
                    {name}
                  </h3>
                  <div className='text-muted-foreground mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs @max-2xs/featured:mt-0 @max-2xs/featured:flex-col @max-2xs/featured:items-start'>
                    <span title={vendor} className='max-w-full truncate'>
                      {vendor}
                    </span>
                    {reason && (
                      <Badge
                        variant='secondary'
                        className='bg-brand-accent/10 text-brand-accent-ink h-auto max-w-full rounded-md px-1.5 whitespace-normal'
                      >
                        {labels[reason]}
                      </Badge>
                    )}
                  </div>
                </div>
                <CopyButton
                  value={name}
                  tooltip={t('Copy model name')}
                  className='text-muted-foreground size-9'
                />
              </CardHeader>
              <CardContent className='flex flex-1 flex-col gap-4 px-5 @max-2xs/featured:px-3'>
                <div
                  role='group'
                  aria-label={t('Pricing')}
                  className='bg-muted/55 rounded-xl px-3 py-3.5 font-semibold @max-2xs/featured:p-2.5 @max-2xs/featured:[&_.grid>span]:flex-col'
                >
                  <ModelPriceCell
                    model={model}
                    options={{
                      tokenUnit: 'M',
                      priceRate: props.priceRate,
                      usdExchangeRate: props.usdExchangeRate,
                    }}
                    showExpression={false}
                  />
                </div>
                {perf && (
                  <ModelPerfBadge
                    perf={perf}
                    className='[&_dl]:w-full [&_dl]:flex-wrap [&_dl]:justify-between [&_dl]:gap-3 [&_dt]:flex-wrap'
                  />
                )}
                {reason === 'value' && (
                  <p className='text-muted-foreground text-xs leading-relaxed'>
                    {t('Per chat: 1,000 input + 500 output tokens')}
                  </p>
                )}
                {ttft != null && hotText === name && (
                  <p className='text-muted-foreground text-xs [overflow-wrap:anywhere]'>
                    {t('Average TTFT')} {formatLatency(ttft)}
                  </p>
                )}
              </CardContent>
              <CardFooter className='flex-wrap justify-between gap-2 bg-transparent px-5 py-3 @max-2xs/featured:p-3'>
                <Link
                  to='/pricing'
                  search={{ model: name }}
                  className={cn(
                    buttonVariants({ variant: 'link' }),
                    'h-9 px-0'
                  )}
                >
                  {t('View Pricing')}
                  <ArrowUpRight
                    aria-hidden='true'
                    className='motion-safe:transition-transform motion-safe:group-hover/button:translate-x-0.5 motion-safe:group-hover/button:-translate-y-0.5'
                  />
                </Link>
                {props.canTry && (
                  <Link
                    to='/playground'
                    preload={false}
                    onClick={promptForSignIn}
                    search={{ model: name }}
                    className={cn(
                      buttonVariants({ variant: 'outline' }),
                      'h-9 rounded-lg px-3'
                    )}
                  >
                    <Play aria-hidden='true' className='size-3.5' />
                    {t('Try now')}
                  </Link>
                )}
              </CardFooter>
            </Card>
          </li>
        )
      })}
    </ul>
  )
}
