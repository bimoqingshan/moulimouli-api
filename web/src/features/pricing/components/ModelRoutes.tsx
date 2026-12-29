import { Link } from '@tanstack/react-router'
import {
  Activity,
  ChevronDown,
  ArrowUpRight,
  TrendingDown,
  Route,
  Info,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import type {
  RouteMetricsIndex,
  RouteMetricsState,
} from '@/features/performance-metrics/lib/route-metrics'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatCompactNumber, formatNumber } from '@/lib/format'
import { getLobeIcon } from '@/lib/lobe-icon'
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
import { resolveModelProvider } from '@/lib/model-provider'
import { cn } from '@/lib/utils'

import { FILTER_ALL } from '../constants'
import { parseTags } from '../lib/filters'
import { modelResolutions, getModelCategory } from '../lib/model-category'
import {
  routeFamilies,
  groupRoutes,
  matchingFamilies,
} from '../lib/route-families'
import type { PricingModel } from '../types'
import { ModelPerfStrip } from './model-perf-strip'
import { ModelPriceCell, type ModelPriceCellOptions } from './model-price-cell'
import { RouteCounts, RouteGroupList } from './route-group-list'

function routeSavings(model: PricingModel, groups: string[]) {
  if (
    groups.length < 2 ||
    model.price_unset ||
    model.billing_expr ||
    model.billing_plugin_variants?.length ||
    model.billing_usage_schema ||
    model.billing_mode === 'tiered_expr'
  ) {
    return null
  }
  const price = model.quota_type === 1 ? model.model_price : model.model_ratio
  if (price == null || !Number.isFinite(price) || price <= 0) return null
  const ratios = model.group_ratio
  const low = ratios?.[groups[0]]
  const lastGroup = groups.at(-1)
  const high = lastGroup === undefined ? undefined : ratios?.[lastGroup]
  if (
    low == null ||
    high == null ||
    !Number.isFinite(low) ||
    !Number.isFinite(high) ||
    low < 0 ||
    high <= low
  ) {
    return null
  }
  const percent = (1 - low / high) * 100
  return percent >= 0.01 ? percent : null
}

export function ModelRoutes(props: {
  showRouting?: boolean
  favorites?: string[]
  onFavorite?: (model: string) => void
  models: PricingModel[]
  catalog?: PricingModel[]
  options: ModelPriceCellOptions
  onDetails: (name: string) => void
  perfByModel?: ReadonlyMap<string, PerfModelSummary>
  metrics?: RouteMetricsIndex
  metricState?: RouteMetricsState
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [expanded, setExpanded] = useState(() => new Set<string>())

  const catalog = props.catalog ?? props.models
  const families = useMemo(() => routeFamilies(catalog), [catalog])
  const matched = matchingFamilies(props.models, families)
  const rows = Array.from(matched, ([model, match]) => {
    const visibleGroups = model.enable_groups
      .filter(
        (group) =>
          group !== 'auto' &&
          (!props.options.selectedGroup ||
            props.options.selectedGroup === FILTER_ALL ||
            group === props.options.selectedGroup)
      )
      .sort(
        (a, b) =>
          (model.group_ratio?.[a] ?? Infinity) -
          (model.group_ratio?.[b] ?? Infinity)
      )
    const groups = groupRoutes(model, visibleGroups)
    const routeCount = groups.reduce(
      (sum, group) => sum + group.lines.length,
      0
    )
    const savings =
      model.members.length === 1 ? routeSavings(model, visibleGroups) : null
    return { model, matchedId: match.model_name, groups, routeCount, savings }
  })
  const keys = rows.map((row) => row.model.model_name)
  const sampled = keys.filter(
    (name) => !!props.perfByModel?.get(name)?.request_count
  ).length
  const all = keys.length > 0 && keys.every((name) => expanded.has(name))
  return (
    <div className='space-y-3'>
      <div className='flex flex-wrap items-center justify-between gap-2 text-sm'>
        <span className='text-muted-foreground'>
          {formatNumber(rows.length, locale)} {t('Model families')} ·{' '}
          <RouteCounts
            routes={rows.reduce((sum, row) => sum + row.routeCount, 0)}
          />
          {sampled > 0 && props.metricState === 'ready' && (
            <span className='ms-2 inline-flex items-center gap-1.5 text-xs'>
              <Activity className='size-3.5' aria-hidden='true' />
              {sampled === 1
                ? t('1 model with samples')
                : t('{{amount}} models with samples', {
                    amount: formatNumber(sampled, locale),
                  })}
            </span>
          )}
        </span>
        <Button
          variant='ghost'
          size='sm'
          onClick={() => setExpanded(new Set(all ? [] : keys))}
        >
          {all ? t('Collapse all') : t('Expand all')}
        </Button>
      </div>
      {rows.map(({ model, matchedId, groups, routeCount, savings }) => {
        const name = model.model_name
        const open = expanded.has(name)
        const icon =
          model.icon || model.vendor_icon || resolveModelProvider(name)?.icon
        const category = getModelCategory(model)
        const details = [
          model.vendor_name,
          t(category),
          modelResolutions(name).join(' / '),
          model.context_length && model.context_length > 0
            ? [
                t('Context'),
                formatCompactNumber(model.context_length, locale),
              ].join(' ')
            : '',
        ].filter(Boolean)
        const tags = parseTags(model.tags)
        const endpoints = (model.supported_endpoint_types ?? []).filter(
          (endpoint) => {
            switch (category) {
              case 'Image':
                return endpoint === 'image-generation'
              case 'Video':
                return endpoint === 'openai-video'
              case 'Music':
                return endpoint === 'openai-music'
              case 'Audio':
                return endpoint === 'openai-audio'
              default:
                return true
            }
          }
        )
        const metadata: [string, string[]][] = [
          [t('Endpoints'), endpoints],
          [t('Tags'), tags],
        ]
        const maxOutput = model.max_output_tokens ?? 0
        const showMetadata =
          !!model.description ||
          tags.length > 0 ||
          endpoints.length > 0 ||
          maxOutput > 0
        const exampleGroup =
          groups.find((g) => g.lines.some((m) => m.model_name === name)) ??
          groups[0]
        const example = exampleGroup?.lines[0]
        const counts = <RouteCounts routes={routeCount} />
        return (
          <article
            key={name}
            aria-label={name}
            className={cn(
              'bg-card @container hover:border-foreground/25 overflow-hidden rounded-2xl border transition-colors [contain-intrinsic-size:auto_136px] [content-visibility:auto]',
              open && 'border-foreground/25 shadow-sm'
            )}
          >
            <Button
              variant='ghost'
              aria-expanded={open}
              className='grid h-auto w-full min-w-0 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-3 rounded-none p-4 text-left whitespace-normal focus-visible:ring-inset aria-expanded:bg-transparent @min-[44rem]:grid-cols-[auto_minmax(0,1fr)_minmax(0,15rem)_auto] @min-[44rem]:p-5'
              onClick={() => {
                const next = new Set(expanded)
                if (open) next.delete(name)
                else next.add(name)
                setExpanded(next)
              }}
            >
              <span className='bg-background grid size-10 shrink-0 place-items-center rounded-xl border'>
                {(icon && getLobeIcon(icon, 24)) || name.slice(0, 1)}
              </span>
              <span className='min-w-0 space-y-1'>
                <span className='block text-[15px] leading-snug font-semibold wrap-anywhere @min-[44rem]:text-base'>
                  {name}
                </span>
                <span className='text-muted-foreground block text-xs font-normal wrap-anywhere'>
                  {details.join(' · ')}
                </span>
                {savings !== null && (
                  <span className='inline-flex items-center gap-1 text-xs text-emerald-700 dark:text-emerald-400'>
                    <TrendingDown aria-hidden='true' className='size-3.5' />
                    {t('Up to {{percent}}% below the highest route price', {
                      percent: formatNumber(savings, locale),
                    })}
                  </span>
                )}
              </span>
              <span className='order-last col-span-full min-w-0 border-t pt-2.5 @min-[44rem]:order-none @min-[44rem]:col-auto @min-[44rem]:border-t-0 @min-[44rem]:border-l @min-[44rem]:pt-0 @min-[44rem]:pl-4'>
                {example &&
                example.group_ratio?.[exampleGroup.group] !== undefined ? (
                  <>
                    <span className='text-muted-foreground mb-1 block truncate text-xs font-normal'>
                      {routeCount > 1 ? t('Example price') : t('Price')}
                    </span>
                    <ModelPriceCell
                      model={example}
                      options={{
                        ...props.options,
                        selectedGroup: exampleGroup.group,
                      }}
                      showExpression={false}
                    />
                  </>
                ) : (
                  t('No available routes')
                )}
              </span>
              <span className='inline-flex min-w-0 items-center gap-1.5'>
                <span className='bg-muted text-foreground/80 hidden rounded-lg px-2.5 py-1.5 text-xs font-medium tabular-nums @min-[28rem]:inline'>
                  {counts}
                </span>
                <ChevronDown
                  aria-hidden='true'
                  className={cn(
                    'size-4 transition-transform',
                    open && 'rotate-180'
                  )}
                />
              </span>
            </Button>
            <div className='border-border/60 flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-2 border-t px-4 py-2.5 @min-[44rem]:px-5'>
              <ModelPerfStrip
                perf={props.perfByModel?.get(name)}
                state={props.metricState}
                windowStart={props.metrics?.start}
              />
              <div className='ms-auto flex max-w-full flex-wrap items-center justify-end gap-1.5'>
                <span className='text-muted-foreground me-auto text-xs @min-[28rem]:hidden'>
                  {counts}
                </span>
                <CopyButton
                  value={name}
                  className='text-muted-foreground size-8'
                  tooltip={t('Copy root model ID')}
                />
                <Button
                  variant='ghost'
                  size='sm'
                  className='h-8 px-2 text-xs'
                  aria-haspopup='dialog'
                  onClick={() => props.onDetails(matchedId)}
                >
                  {t('View details')}
                </Button>
                {props.showRouting !== false && (
                  <Link
                    to='/smart-routing'
                    search={{ model: name }}
                    className={cn(
                      buttonVariants({
                        variant: open ? 'default' : 'outline',
                        size: 'sm',
                      }),
                      'h-8 rounded-lg text-xs'
                    )}
                  >
                    {t('Smart Routing')}
                    <ArrowUpRight aria-hidden='true' />
                  </Link>
                )}
              </div>
            </div>
            {open && (
              <>
                {routeCount > 1 && (
                  <div className='border-border/70 bg-muted/20 flex items-start gap-2.5 border-t px-4 py-3 text-xs leading-relaxed sm:px-5'>
                    <Route
                      className='text-muted-foreground mt-0.5 size-4 shrink-0'
                      aria-hidden='true'
                    />
                    <p className='text-muted-foreground'>
                      <strong className='text-foreground me-1.5 font-semibold'>
                        {t('Automatic selection')}
                      </strong>
                      {t(
                        'Use the root model ID with an Auto key. Your strategy selects a compatible route and its price applies.'
                      )}
                    </p>
                  </div>
                )}
                <RouteGroupList
                  root={name}
                  groups={groups}
                  options={props.options}
                  metrics={props.metrics}
                  metricState={props.metricState}
                  lowestRatio={
                    savings !== null
                      ? model.group_ratio?.[groups[0].group]
                      : undefined
                  }
                  favorites={props.favorites}
                  onFavorite={props.onFavorite}
                  onDetails={props.onDetails}
                />
                {showMetadata && (
                  <Collapsible className='border-t'>
                    <CollapsibleTrigger className='text-muted-foreground hover:text-foreground group flex w-full items-center gap-2 px-4 py-3 text-start text-xs font-medium sm:px-5'>
                      <Info className='size-3.5' aria-hidden='true' />
                      {t('Model information')}
                      <ChevronDown
                        className='ms-auto size-3.5 transition-transform group-aria-expanded:rotate-180'
                        aria-hidden='true'
                      />
                    </CollapsibleTrigger>
                    <CollapsibleContent className='text-muted-foreground space-y-2 px-4 pb-4 text-xs leading-relaxed wrap-anywhere sm:px-5'>
                      {model.description && <p>{model.description}</p>}
                      {maxOutput > 0 && (
                        <p>
                          <span className='text-foreground me-2 font-medium'>
                            {t('Max output')}
                          </span>
                          {formatCompactNumber(maxOutput, locale)}
                        </p>
                      )}
                      {metadata.map(
                        ([title, items]) =>
                          items.length > 0 && (
                            <div
                              className='flex flex-wrap items-center gap-x-3 gap-y-1'
                              key={title}
                            >
                              <span className='text-foreground font-medium'>
                                {title}
                              </span>
                              {items.map((item) => (
                                <span key={item}>{item}</span>
                              ))}
                            </div>
                          )
                      )}
                    </CollapsibleContent>
                  </Collapsible>
                )}
              </>
            )}
          </article>
        )
      })}
    </div>
  )
}
