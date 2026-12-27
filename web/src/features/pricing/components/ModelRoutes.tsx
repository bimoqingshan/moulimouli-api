import { Link } from '@tanstack/react-router'
import { Star, ChevronDown, ArrowUpRight, TrendingDown } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { CopyButton } from '@/components/copy-button'
import { StatusBadge } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { GroupRatioBadge } from '@/features/keys/components/auto-group-visuals'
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
import { memberGroupLabel } from '@/lib/member-group'
import { isSidebarModuleEnabled } from '@/lib/nav-modules'
import { cn } from '@/lib/utils'

import { FILTER_ALL } from '../constants'
import { parseTags } from '../lib/filters'
import { modelResolutions, getModelCategory } from '../lib/model-category'
import type { PricingModel } from '../types'
import { ModelBillingModeBadge } from './model-billing-mode-badge'
import { ModelPerfStrip } from './model-perf-strip'
import { ModelPriceCell, type ModelPriceCellOptions } from './model-price-cell'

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
  favorites?: string[]
  onFavorite?: (model: string) => void
  models: PricingModel[]
  options: ModelPriceCellOptions
  onDetails: (name: string) => void
  perfByModel?: ReadonlyMap<string, PerfModelSummary>
}) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [expanded, setExpanded] = useState(() => new Set<string>())

  const rows = props.models.map((model) => {
    const groups = model.enable_groups
      .filter(
        (group) =>
          group !== 'auto' &&
          (props.options.selectedGroup === FILTER_ALL ||
            !props.options.selectedGroup ||
            group === props.options.selectedGroup)
      )
      .sort(
        (a, b) =>
          (model.group_ratio?.[a] ?? Infinity) -
          (model.group_ratio?.[b] ?? Infinity)
      )
    return { model, groups, savings: routeSavings(model, groups) }
  })
  const keys = rows.map((row) => row.model.model_name)
  const all = keys.length > 0 && keys.every((name) => expanded.has(name))
  return (
    <div className='space-y-3'>
      <div className='flex items-center justify-between gap-2 text-sm'>
        <span className='text-muted-foreground'>
          {formatNumber(rows.length)} {t('models')} · {t('Routes')} ·{' '}
          {formatNumber(rows.reduce((sum, row) => sum + row.groups.length, 0))}
        </span>
        <Button
          variant='ghost'
          size='sm'
          onClick={() => setExpanded(new Set(all ? [] : keys))}
        >
          {all ? t('Collapse all') : t('Expand all')}
        </Button>
      </div>
      {rows.map(({ model, groups, savings }) => {
        const name = model.model_name
        const resolutions = modelResolutions(name)
        const tags = parseTags(model.tags)
        const endpoints = model.supported_endpoint_types ?? []
        const hasContextLength =
          model.context_length != null &&
          Number.isFinite(model.context_length) &&
          model.context_length > 0
        const hasMaxOutput =
          model.max_output_tokens != null &&
          Number.isFinite(model.max_output_tokens) &&
          model.max_output_tokens > 0
        const hasMetadata = Boolean(
          model.description ||
          hasContextLength ||
          hasMaxOutput ||
          endpoints.length > 0 ||
          tags.length > 0
        )
        const subtitleParts = [
          t(getModelCategory(model)),
          resolutions.join(' / '),
          hasContextLength
            ? `${t('Context')} ${formatCompactNumber(model.context_length, locale)}`
            : '',
        ].filter(Boolean)
        const open = expanded.has(name)
        const icon = model.icon || model.vendor_icon
        return (
          <article
            key={name}
            className={cn(
              'bg-card hover:border-primary/50 overflow-hidden rounded-xl border transition-colors',
              savings !== null &&
                'from-primary/5 bg-linear-to-r to-transparent',
              open && 'border-ring/60'
            )}
          >
            <Button
              variant='ghost'
              aria-expanded={open}
              className='h-auto w-full flex-wrap justify-start gap-3 rounded-none p-4 text-left whitespace-normal sm:p-5 md:flex-nowrap'
              onClick={() => {
                const next = new Set(expanded)
                if (open) next.delete(name)
                else next.add(name)
                setExpanded(next)
              }}
            >
              <span className='bg-muted grid size-10 shrink-0 place-items-center rounded-lg border'>
                {(icon && getLobeIcon(icon, 25)) || name.slice(0, 1)}
              </span>
              <span className='min-w-0 flex-1'>
                <span className='flex flex-wrap items-center gap-2 text-base font-semibold wrap-anywhere'>
                  {name}
                  {savings !== null && (
                    <span className='inline-flex items-center gap-1 rounded-md bg-emerald-500/10 px-2 py-1 text-xs font-semibold text-emerald-800 dark:text-emerald-300'>
                      <TrendingDown aria-hidden='true' />
                      {t('Up to {{percent}}% below the highest route price', {
                        percent: formatNumber(savings, locale),
                      })}
                    </span>
                  )}
                  <span className='text-muted-foreground text-xs font-normal'>
                    {model.vendor_name}
                  </span>
                </span>
                <span className='text-muted-foreground mt-1 block truncate text-xs font-normal'>
                  {subtitleParts.join(' · ')}
                </span>
                {model.description && (
                  <span className='text-muted-foreground/80 mt-0.5 line-clamp-1 block text-xs font-normal'>
                    {model.description}
                  </span>
                )}
              </span>
              <span className='order-last w-full min-w-0 text-left md:order-none md:w-64'>
                {groups.length &&
                model.group_ratio?.[groups[0]] !== undefined ? (
                  <>
                    <span className='text-muted-foreground block truncate text-xs'>
                      {memberGroupLabel(groups[0], t)}
                    </span>
                    <ModelPriceCell
                      model={model}
                      options={{ ...props.options, selectedGroup: groups[0] }}
                      showExpression={false}
                    />
                  </>
                ) : (
                  t('No available routes')
                )}
              </span>
              <ModelBillingModeBadge
                model={model}
                className='hidden sm:inline-flex'
              />
              <span className='bg-muted rounded-md px-2 py-1 text-xs'>
                {t('Routes')} · {formatNumber(groups.length)}
              </span>
              <ChevronDown className={cn('shrink-0', open && 'rotate-180')} />
            </Button>
            <ModelPerfStrip perf={props.perfByModel?.get(name)} />
            {open && (
              <div className='divide-y border-t'>
                {hasMetadata && (
                  <div className='bg-muted/20 space-y-2.5 px-4 py-3 text-xs sm:px-5'>
                    {model.description && (
                      <p className='text-muted-foreground leading-relaxed'>
                        {model.description}
                      </p>
                    )}
                    {(hasContextLength ||
                      hasMaxOutput ||
                      endpoints.length > 0 ||
                      tags.length > 0) && (
                      <div className='flex flex-wrap items-center gap-x-4 gap-y-2'>
                        {hasContextLength && (
                          <span className='inline-flex items-baseline gap-1.5'>
                            <span className='text-muted-foreground'>
                              {t('Context')}
                            </span>
                            <span className='text-foreground font-mono font-medium tabular-nums'>
                              {formatCompactNumber(
                                model.context_length,
                                locale
                              )}
                            </span>
                          </span>
                        )}
                        {hasMaxOutput && (
                          <span className='inline-flex items-baseline gap-1.5'>
                            <span className='text-muted-foreground'>
                              {t('Max output')}
                            </span>
                            <span className='text-foreground font-mono font-medium tabular-nums'>
                              {formatCompactNumber(
                                model.max_output_tokens,
                                locale
                              )}
                            </span>
                          </span>
                        )}
                        {endpoints.length > 0 && (
                          <span className='inline-flex flex-wrap items-center gap-1.5'>
                            <span className='text-muted-foreground'>
                              {t('Endpoints')}
                            </span>
                            {endpoints.map((ep) => (
                              <StatusBadge
                                key={ep}
                                label={ep}
                                autoColor={ep}
                                size='sm'
                                copyable={false}
                              />
                            ))}
                          </span>
                        )}
                        {tags.length > 0 && (
                          <span className='inline-flex flex-wrap items-center gap-1.5'>
                            <span className='text-muted-foreground'>
                              {t('Tags')}
                            </span>
                            {tags.map((tag) => (
                              <StatusBadge
                                key={tag}
                                label={tag}
                                autoColor={tag}
                                size='sm'
                                copyable={false}
                              />
                            ))}
                          </span>
                        )}
                      </div>
                    )}
                  </div>
                )}
                <div className='bg-muted/40 text-muted-foreground hidden grid-cols-[1fr_1fr_auto] gap-4 px-5 py-2 text-xs md:grid'>
                  <span>
                    {t('Group')} · {t('Model ID')}
                  </span>
                  <span>{t('Price')}</span>
                  <span>{t('Actions')}</span>
                </div>
                {!groups.length ? (
                  <p className='p-4 text-sm'>
                    {name} · {t('No available routes')}
                  </p>
                ) : (
                  groups.map((group) => (
                    <div
                      key={JSON.stringify([name, group])}
                      className='grid items-center gap-3 p-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] md:px-5'
                    >
                      <div className='min-w-0'>
                        <div className='flex flex-wrap items-center gap-2 text-sm font-medium wrap-anywhere'>
                          {memberGroupLabel(group, t)}
                          <GroupRatioBadge ratio={model.group_ratio?.[group]} />
                          {savings !== null &&
                            model.group_ratio?.[group] ===
                              model.group_ratio?.[groups[0]] && (
                              <span className='text-xs font-semibold text-emerald-800 dark:text-emerald-300'>
                                {t('Lowest route price')}
                              </span>
                            )}
                        </div>
                        <div className='text-muted-foreground flex items-center gap-1 font-mono text-xs'>
                          <span className='truncate'>{name}</span>
                          <CopyButton value={name} />
                        </div>
                      </div>
                      <div className='min-w-0 text-sm'>
                        {model.group_ratio?.[group] !== undefined ? (
                          <ModelPriceCell
                            model={model}
                            options={{ ...props.options, selectedGroup: group }}
                          />
                        ) : (
                          t('No data')
                        )}
                      </div>
                      <div className='flex flex-wrap gap-2'>
                        {props.onFavorite && (
                          <Button
                            size='sm'
                            variant='outline'
                            aria-label={`${t('Favorites')} · ${name}`}
                            aria-pressed={
                              props.favorites?.includes(name) ?? false
                            }
                            onClick={() => props.onFavorite?.(name)}
                          >
                            <Star
                              className={
                                props.favorites?.includes(name)
                                  ? 'fill-amber-400 text-amber-600'
                                  : ''
                              }
                            />
                          </Button>
                        )}
                        {getModelCategory(model) === 'Text' &&
                          isSidebarModuleEnabled('chat', 'playground') && (
                            <Button
                              size='sm'
                              variant='outline'
                              render={
                                <Link
                                  to='/playground'
                                  search={{ model: name }}
                                />
                              }
                            >
                              {t('Try now')}
                            </Button>
                          )}
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => props.onDetails(name)}
                        >
                          {t('Details')}
                        </Button>
                        <Button
                          size='sm'
                          render={
                            <Link
                              to='/smart-routing'
                              search={{ model: name }}
                            />
                          }
                        >
                          {t('Smart Routing')}
                          <ArrowUpRight />
                        </Button>
                      </div>
                    </div>
                  ))
                )}
              </div>
            )}
          </article>
        )
      })}
    </div>
  )
}
