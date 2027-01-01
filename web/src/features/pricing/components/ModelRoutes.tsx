import { Link } from '@tanstack/react-router'
import {
  Activity,
  ChevronsUpDown,
  ChevronsDownUp,
  ChevronDown,
  ArrowUpRight,
  TrendingDown,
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
import { promptForSignIn } from '@/features/auth/lib/auth-modal-link'
import type {
  RouteMetricsIndex,
  RouteMetricsState,
} from '@/features/performance-metrics/lib/route-metrics'
import type { PerfModelSummary } from '@/features/performance-metrics/types'
import { toIntlLocale } from '@/i18n/languages'
import { formatCompactNumber, formatNumber } from '@/lib/format'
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
import { cn } from '@/lib/utils'

import { FILTER_ALL } from '../constants'
import { parseTags } from '../lib/filters'
import { modelResolutions, getModelCategory } from '../lib/model-category'
import {
  routeFamilies,
  groupRoutes,
  matchingFamilies,
} from '../lib/route-families'
import type { ChannelRoute, PricingModel } from '../types'
import { ModelDetailsIcon } from './model-details-icon'
import { ModelPerfStrip } from './model-perf-strip'
import { ModelPriceCell, type ModelPriceCellOptions } from './model-price-cell'
import { RouteCounts, RouteGroupList } from './route-group-list'

function routeSavings(model: PricingModel, groups: string[]) {
  if (
    groups.length < 2 ||
    model.price_unset ||
    model.billing_expr ||
    model.channel_routes?.some(
      (route) => route.billing_expr || route.plugin_key
    ) ||
    model.route_billing_expr ||
    model.route_plugins ||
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
  onDetails: (name: string, channel?: ChannelRoute) => void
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
      model.members.length === 1
        ? routeSavings(
            model,
            groups.map((route) => route.group)
          )
        : null
    return { model, matchedId: match.model_name, groups, routeCount, savings }
  })
  const keys = rows.map((row) => row.model.model_name)
  const sampled = keys.filter(
    (name) => !!props.perfByModel?.get(name)?.request_count
  ).length
  const all = keys.length > 0 && keys.every((name) => expanded.has(name))
  return (
    <div className='min-w-0 space-y-2.5 sm:space-y-3'>
      <div className='flex min-w-0 items-center justify-between gap-2 text-sm'>
        <span className='text-muted-foreground min-w-0 text-xs leading-5 tabular-nums sm:text-[13px]'>
          <strong className='text-foreground font-semibold'>
            {formatNumber(rows.length, locale)}
          </strong>{' '}
          {t('Model families')} ·{' '}
          <RouteCounts
            routes={rows.reduce((sum, row) => sum + row.routeCount, 0)}
          />
          {sampled > 0 && props.metricState === 'ready' && (
            <span className='ms-2 inline-flex items-center gap-1 text-xs'>
              <Activity
                className='text-brand-accent-ink size-3.5'
                aria-hidden='true'
              />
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
          className='text-muted-foreground hover:text-brand-accent-ink h-9 gap-1 rounded-xl px-1.5 text-xs sm:h-8 sm:px-2.5'
          onClick={() => setExpanded(new Set(all ? [] : keys))}
        >
          {all ? (
            <ChevronsDownUp aria-hidden='true' />
          ) : (
            <ChevronsUpDown aria-hidden='true' />
          )}
          {all ? t('Collapse all') : t('Expand all')}
        </Button>
      </div>
      {rows.map(({ model, matchedId, groups, routeCount, savings }) => {
        const name = model.model_name
        const open = expanded.has(name)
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
              case '3D':
                return endpoint === 'openai-3d'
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
              'bg-card @container hover:border-brand-accent/35 focus-within:border-brand-accent/50 overflow-hidden rounded-2xl border shadow-xs [contain-intrinsic-size:auto_125px] [content-visibility:auto] hover:shadow-[0_6px_20px_-10px_rgb(64_42_22/0.16)] motion-safe:transition-[border-color,box-shadow] motion-safe:duration-200',
              open &&
                'border-brand-accent/45 shadow-md shadow-black/5 hover:border-brand-accent/45'
            )}
          >
            <Button
              variant='ghost'
              aria-expanded={open}
              className='group/model hover:bg-card dark:hover:bg-card aria-expanded:bg-card aria-expanded:text-foreground focus-visible:ring-brand-accent/60 grid h-auto w-full min-w-0 grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2.5 rounded-none px-3.5 py-3 text-start whitespace-normal focus-visible:ring-inset @min-[41rem]:grid-cols-[auto_minmax(0,1fr)_minmax(15rem,36%)_auto] @min-[41rem]:gap-x-4 @min-[41rem]:px-4 @min-[41rem]:py-3.5'
              onClick={() => {
                const next = new Set(expanded)
                if (open) next.delete(name)
                else next.add(name)
                setExpanded(next)
              }}
            >
              <ModelDetailsIcon model={model} />
              <span className='min-w-0 space-y-1'>
                <span className='text-foreground block text-base leading-snug font-semibold tracking-[-0.018em] wrap-anywhere @min-[41rem]:text-[17px]'>
                  {name}
                </span>
                <span className='text-muted-foreground block text-[13px] leading-5 font-normal wrap-anywhere'>
                  {details.join(' · ')}
                  <span className='@min-[28rem]:hidden'>
                    {' · '}
                    {counts}
                  </span>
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
              <span className='order-last col-span-full min-w-0 border-t pt-2.5 @min-[41rem]:order-none @min-[41rem]:col-auto @min-[41rem]:border-s @min-[41rem]:border-t-0 @min-[41rem]:ps-4 @min-[41rem]:pt-0'>
                {example &&
                example.group_ratio?.[exampleGroup.group] !== undefined ? (
                  <>
                    <span
                      className={
                        routeCount > 1
                          ? 'text-muted-foreground mb-1 block text-xs font-medium wrap-anywhere'
                          : 'sr-only'
                      }
                    >
                      {routeCount > 1 ? t('Example price') : t('Price')}
                    </span>
                    <ModelPriceCell
                      compact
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
                <span className='text-muted-foreground group-aria-expanded/model:text-brand-accent-ink hidden max-w-28 text-xs leading-tight font-medium wrap-anywhere tabular-nums @min-[28rem]:inline'>
                  {counts}
                </span>
                <span className='bg-muted/60 text-muted-foreground group-hover/model:bg-brand-accent-wash group-hover/model:text-brand-accent-ink group-aria-expanded/model:bg-brand-accent-wash group-aria-expanded/model:text-brand-accent-ink grid size-8 shrink-0 place-items-center rounded-full motion-safe:transition-colors'>
                  <ChevronDown
                    aria-hidden='true'
                    className={cn(
                      'size-4 motion-safe:transition-transform motion-safe:duration-200',
                      open && 'rotate-180'
                    )}
                  />
                </span>
              </span>
            </Button>
            <div className='border-border/70 flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t px-3.5 py-2 @min-[41rem]:px-4 @min-[41rem]:py-1.5'>
              <ModelPerfStrip
                className='[&>svg+span]:shrink-0'
                perf={props.perfByModel?.get(name)}
                state={props.metricState}
                windowStart={props.metrics?.start}
              />
              <div className='ms-auto flex w-full max-w-full flex-wrap items-center justify-end gap-1.5 @max-[21rem]:gap-1 @min-[28rem]:w-auto'>
                <CopyButton
                  value={name}
                  className='text-muted-foreground hover:text-brand-accent-ink size-10 rounded-xl @max-[28rem]:me-auto @min-[41rem]:size-9'
                  tooltip={t('Copy root model ID')}
                />
                <Button
                  variant='ghost'
                  size='sm'
                  className='hover:text-brand-accent-ink h-10 rounded-xl px-2.5 text-[13px] @max-[21rem]:px-1.5 @max-[21rem]:text-xs @min-[41rem]:h-9'
                  aria-haspopup='dialog'
                  onClick={() => props.onDetails(matchedId)}
                >
                  {t('View details')}
                </Button>
                {props.showRouting !== false && (
                  <Link
                    to='/smart-routing'
                    preload={false}
                    onClick={promptForSignIn}
                    search={{ model: name }}
                    className={cn(
                      buttonVariants({
                        variant: open ? 'default' : 'outline',
                        size: 'sm',
                      }),
                      'group/routing h-10 max-w-full rounded-xl px-3 text-[13px] whitespace-normal @max-[21rem]:px-1.5 @max-[21rem]:text-xs @min-[41rem]:h-9',
                      open && 'gateway-action'
                    )}
                  >
                    {t('Smart Routing')}
                    <ArrowUpRight
                      aria-hidden='true'
                      className='motion-safe:transition-transform motion-safe:group-hover/routing:translate-x-0.5 motion-safe:group-hover/routing:-translate-y-0.5'
                    />
                  </Link>
                )}
              </div>
            </div>
            {open && (
              <>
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
                    <CollapsibleTrigger className='text-muted-foreground hover:text-brand-accent-ink focus-visible:ring-brand-accent/50 group flex min-h-11 w-full items-center gap-2 px-4 py-3 text-start text-[13px] font-medium focus-visible:ring-2 focus-visible:ring-inset sm:px-5'>
                      <Info className='size-3.5' aria-hidden='true' />
                      {t('Model information')}
                      <ChevronDown
                        className='ms-auto size-3.5 group-aria-expanded:rotate-180 motion-safe:transition-transform'
                        aria-hidden='true'
                      />
                    </CollapsibleTrigger>
                    <CollapsibleContent className='text-muted-foreground space-y-2.5 px-4 pb-4 text-[13px] leading-relaxed wrap-anywhere sm:px-5'>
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
                                <span
                                  key={item}
                                  className='bg-muted/60 max-w-full rounded-md px-2 py-1 text-xs wrap-anywhere'
                                >
                                  {item}
                                </span>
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
